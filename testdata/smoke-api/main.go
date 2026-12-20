// smoke-api serves the synthetic subject's upstream on loopback for the live
// steering smoke runs, and writes a redacted log of every request it receives.
//
// It keeps one port and one log across as many client runs as the operator
// makes, so a subject file can name its origin once. It runs until it receives
// SIGINT or SIGTERM and then exits 0, or 1 when shutdown or serving failed.
package main

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/url"
	"os"
	"os/signal"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"sync"
	"syscall"
	"time"

	"github.com/vinnyp/press-quality-lab/internal/fakeapi"
)

// Key is the synthetic API key the upstream accepts in the X-API-Key header.
// It is public and has no value outside a loopback run. Export it as
// LIVE_SUBJECT_API_KEY, the variable the subject file declares.
const Key = "pql-synthetic-smoke-api-key"

const redacted = "<redacted>"

// maxBody bounds how much of a request body the log reads.
const maxBody = 1 << 20

// config is the upstream: one resource, widgets, which the synthetic subject's
// get_item and create_item read and write. A create never conflicts, so many
// trials can create items.
func config() fakeapi.Config {
	records := []map[string]any{}
	for _, row := range [][2]string{{"a", "Amber"}, {"b", "Blue"}, {"c", "Coral"}, {"d", "Dune"}, {"e", "Elm"}, {"f", "Fern"}} {
		records = append(records, map[string]any{"id": row[0], "name": row[1], "description": "A synthetic record for the steering smoke run."})
	}
	return fakeapi.Config{
		BasePath:   "/api",
		Credential: fakeapi.Credential{Header: "X-API-Key", Key: Key},
		Resources: []fakeapi.Resource{{
			Name:     "widgets",
			Records:  records,
			PageSize: 3,
			Switches: fakeapi.Switches{Links: true, PerGradeParam: "grade"},
		}},
	}
}

// entry is one log line. It never holds a header value or the credential.
type entry struct {
	Time              string `json:"time"`
	Method            string `json:"method"`
	Path              string `json:"path"`
	Query             string `json:"query"`
	Body              any    `json:"body"`
	CredentialPresent bool   `json:"credential_present"`
}

type logger struct {
	mu   sync.Mutex
	file *os.File
}

func (l *logger) write(e entry) error {
	var line bytes.Buffer
	encoder := json.NewEncoder(&line)
	encoder.SetEscapeHTML(false)
	if err := encoder.Encode(e); err != nil {
		return err
	}
	l.mu.Lock()
	defer l.mu.Unlock()
	_, err := l.file.Write(line.Bytes())
	return err
}

// credentialShaped reports whether text holds the key or any synthetic
// credential form.
func credentialShaped(text string) bool {
	return strings.Contains(text, Key) || strings.Contains(text, "pql-synthetic-")
}

// syntheticForm matches any synthetic credential-shaped string, whatever
// follows the prefix.
var syntheticForm = regexp.MustCompile(`pql-synthetic-[^/&=?#\s]*`)

// scrub replaces every credential form in text: the constant key, the value the
// request presented in X-API-Key (when it has one), and any pql-synthetic- string.
func scrub(text, presented string) string {
	forms := []string{Key, url.PathEscape(Key), url.QueryEscape(Key)}
	if presented != "" {
		forms = append(forms, presented, url.PathEscape(presented), url.QueryEscape(presented))
	}
	for _, form := range forms {
		text = strings.ReplaceAll(text, form, redacted)
	}
	return syntheticForm.ReplaceAllString(text, redacted)
}

func shapedValue(v any) bool {
	switch v := v.(type) {
	case string:
		return credentialShaped(v)
	case []any:
		for _, item := range v {
			if shapedValue(item) {
				return true
			}
		}
	case map[string]any:
		for k, item := range v {
			if credentialShaped(k) || shapedValue(item) {
				return true
			}
		}
	}
	return false
}

// parseBody returns the parsed JSON body, nil for no body or a body that is not
// JSON, and "<redacted>" for a body that holds anything credential-shaped.
func parseBody(raw []byte) any {
	if len(bytes.TrimSpace(raw)) == 0 {
		return nil
	}
	if credentialShaped(string(raw)) {
		return redacted
	}
	var v any
	if err := json.Unmarshal(raw, &v); err != nil {
		return nil
	}
	if shapedValue(v) {
		return redacted
	}
	return v
}

// handler logs a request, then serves it. The line is written first, so a
// client that has seen a reply can rely on the log holding its request.
func handler(next http.Handler, log *logger) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		raw, err := io.ReadAll(io.LimitReader(r.Body, maxBody))
		if err != nil {
			http.Error(w, "unreadable body", http.StatusBadRequest)
			return
		}
		r.Body = io.NopCloser(bytes.NewReader(raw))
		e := entry{
			Time:              time.Now().UTC().Format(time.RFC3339Nano),
			Method:            r.Method,
			Path:              scrub(r.URL.EscapedPath(), r.Header.Get("X-API-Key")),
			Query:             scrub(r.URL.RawQuery, r.Header.Get("X-API-Key")),
			Body:              parseBody(raw),
			CredentialPresent: r.Header.Get("X-API-Key") != "",
		}
		if err := log.write(e); err != nil {
			fmt.Fprintln(os.Stderr, "smoke-api: log write failed:", err)
			http.Error(w, "log write failed", http.StatusInternalServerError)
			return
		}
		next.ServeHTTP(w, r)
	})
}

// writeFileAtomic puts the text where a reader never sees half of it.
func writeFileAtomic(path, text string) error {
	temp, err := os.CreateTemp(filepath.Dir(path), ".smoke-api-*")
	if err != nil {
		return err
	}
	if _, err = temp.WriteString(text); err == nil {
		err = temp.Chmod(0600)
	}
	if err = errors.Join(err, temp.Close()); err != nil {
		return errors.Join(err, os.Remove(temp.Name()))
	}
	if err = os.Rename(temp.Name(), path); err != nil {
		return errors.Join(err, os.Remove(temp.Name()))
	}
	return nil
}

func run() error {
	port := flag.Int("port", 0, "loopback port to listen on; 0 picks a free one")
	logPath := flag.String("log", "", "file the redacted request log is appended to (required)")
	portFile := flag.String("port-file", "", "file the chosen port is written to")
	flag.Parse()
	if *logPath == "" || *port < 0 || *port > 65535 || flag.NArg() != 0 {
		flag.Usage()
		return errors.New("usage: smoke-api --log <path> [--port <n>] [--port-file <path>]")
	}
	api, err := fakeapi.New(config())
	if err != nil {
		return err
	}
	file, err := os.OpenFile(*logPath, os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0600)
	if err != nil {
		return err
	}
	defer file.Close()
	listener, err := net.Listen("tcp4", "127.0.0.1:"+strconv.Itoa(*port))
	if err != nil {
		return err
	}
	chosen := listener.Addr().(*net.TCPAddr).Port
	if *portFile != "" {
		if err = writeFileAtomic(*portFile, strconv.Itoa(chosen)+"\n"); err != nil {
			return errors.Join(err, listener.Close())
		}
	}
	server := &http.Server{Handler: handler(api, &logger{file: file}), ReadHeaderTimeout: 10 * time.Second}
	signals := make(chan os.Signal, 1)
	signal.Notify(signals, syscall.SIGINT, syscall.SIGTERM)
	done := make(chan error, 1)
	go func() { done <- server.Serve(listener) }()
	fmt.Fprintf(os.Stderr, "smoke-api: listening on 127.0.0.1:%d\n", chosen)
	select {
	case err = <-done:
		return err
	case <-signals:
		ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		if err = server.Shutdown(ctx); err != nil {
			_ = server.Close()
		}
		if serveErr := <-done; !errors.Is(serveErr, http.ErrServerClosed) {
			err = errors.Join(err, serveErr)
		}
		return err
	}
}

func main() {
	if err := run(); err != nil {
		fmt.Fprintln(os.Stderr, "smoke-api:", err)
		os.Exit(1)
	}
}
