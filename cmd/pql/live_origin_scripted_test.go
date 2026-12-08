//go:build scripted

package main

import (
	"bufio"
	"bytes"
	"context"
	"fmt"
	"io"
	"net"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/vinnyp/press-quality-lab/internal/relaywire"
)

func TestScriptedOriginMapForwarding(t *testing.T) {
	engine := frontBinary(t, "scripted", true)
	seen := make(chan string, 1)
	upstream, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer func() {
		if err := upstream.Close(); err != nil {
			t.Error(err)
		}
	}()
	served := make(chan error, 1)
	go func() {
		for i := 0; i < 2; i++ {
			conn, err := upstream.Accept()
			if err != nil {
				served <- err
				return
			}
			if err := conn.SetDeadline(time.Now().Add(5 * time.Second)); err != nil {
				served <- err
				closeOriginConn(t, conn)
				return
			}
			r := bufio.NewReader(conn)
			line, err := r.ReadString('\n')
			if err != nil {
				served <- err
				closeOriginConn(t, conn)
				return
			}
			host := ""
			for {
				header, err := r.ReadString('\n')
				if err != nil {
					served <- err
					closeOriginConn(t, conn)
					return
				}
				if header == "\r\n" {
					break
				}
				if strings.HasPrefix(header, "Host: ") {
					host = strings.TrimSpace(strings.TrimPrefix(header, "Host: "))
				}
			}
			body := "pql-fake-api-identity-1"
			if i == 1 {
				seen <- host + " " + strings.Fields(line)[1]
				body = `{"items":[1]}`
			}
			_, err = fmt.Fprintf(conn, "HTTP/1.1 200 OK\r\nContent-Length: %d\r\nConnection: close\r\n\r\n%s", len(body), body)
			closeErr := conn.Close()
			if err != nil {
				served <- err
				return
			}
			if closeErr != nil {
				served <- closeErr
				return
			}
		}
		served <- nil
	}()
	config := relaywire.Config{Mode: "live", Origin: "http://127.0.0.1:1", BasePath: "/api", Prefix: strings.Repeat("a", 32), Bounds: relaywire.Bounds{ExchangeBytes: 8 << 20, ExchangeNanoseconds: int64(5 * time.Second), MaxHeaderBytes: 65536}}
	if err := configureLiveSeams(commandOptions{Mode: "live", Seams: []string{"origin-map=http://127.0.0.1:1=" + upstream.Addr().String()}}, &config); err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, filepath.Join(filepath.Dir(engine), "pql-relay"))
	cmd.Env = []string{}
	in, err := cmd.StdinPipe()
	if err != nil {
		t.Fatal(err)
	}
	out, err := cmd.StdoutPipe()
	if err != nil {
		t.Fatal(err)
	}
	var diagnostic bytes.Buffer
	cmd.Stderr = &diagnostic
	if err := cmd.Start(); err != nil {
		t.Fatal(err)
	}
	waited := false
	defer func() {
		if !waited {
			cancel()
			if err := cmd.Wait(); err != nil && ctx.Err() == nil {
				t.Error(err)
			}
		}
	}()
	writer := relaywire.NewWriter(in, 8<<20)
	reader := relaywire.NewReader(out, 8<<20)
	if err := writer.Write(&config); err != nil {
		t.Fatal(err)
	}
	frame, err := reader.Read()
	if err != nil {
		t.Fatal(err)
	}
	ready, ok := frame.(*relaywire.Ready)
	if !ok {
		t.Fatalf("%T", frame)
	}
	// The identity result also acknowledges that the preceding Open was applied.
	segment := strings.Repeat("b", 16)
	if err := writer.Write(&relaywire.Open{Invocation: "read", Segment: segment, NotNeeded: true}); err != nil {
		t.Fatal(err)
	}
	if err := writer.Write(&relaywire.EngineRequest{ID: "identity", Request: []byte(`{"identity":true}`)}); err != nil {
		t.Fatal(err)
	}
	for {
		f, err := reader.Read()
		if err != nil {
			t.Fatal(err)
		}
		if result, ok := f.(*relaywire.EngineResult); ok {
			if !result.Handled {
				t.Fatal(result.Cause)
			}
			break
		}
	}
	conn, err := net.DialTimeout("tcp", fmt.Sprintf("127.0.0.1:%d", ready.Port), 5*time.Second)
	if err != nil {
		t.Fatal(err)
	}
	if err := conn.SetDeadline(time.Now().Add(5 * time.Second)); err != nil {
		t.Fatal(err)
	}
	if _, err := fmt.Fprintf(conn, "GET /%s/%s/items HTTP/1.1\r\nHost: 127.0.0.1:%d\r\nConnection: close\r\n\r\n", config.Prefix, segment, ready.Port); err != nil {
		t.Fatal(err)
	}
	response, err := io.ReadAll(conn)
	if closeErr := conn.Close(); closeErr != nil {
		t.Fatal(closeErr)
	}
	if err != nil || !bytes.HasPrefix(response, []byte("HTTP/1.1 200 OK\r\n")) || !bytes.HasSuffix(response, []byte(`{"items":[1]}`)) {
		t.Fatalf("response %s: %v", response, err)
	}
	if got := <-seen; got != "127.0.0.1:1 /api/items" {
		t.Fatalf("forwarded request %q", got)
	}
	if err := <-served; err != nil {
		t.Fatal(err)
	}
	if err := writer.Write(&relaywire.Close{Invocation: "read", Segment: segment}); err != nil {
		t.Fatal(err)
	}
	observed := false
	for {
		f, err := reader.Read()
		if err != nil {
			t.Fatal(err)
		}
		if x, ok := f.(*relaywire.Exchange); ok {
			observed = true
			if x.Class != "answered" || !bytes.Contains(x.Request, []byte(`"target":"items"`)) || bytes.Contains(x.Request, []byte(upstream.Addr().String())) {
				t.Fatalf("recorded exchange %+v", x)
			}
		}
		if _, ok := f.(*relaywire.Closed); ok {
			break
		}
	}
	if !observed || config.Origin != "http://127.0.0.1:1" {
		t.Fatal("declared origin or recorded exchange changed", config)
	}
	if err := writer.Write(&relaywire.Stop{}); err != nil {
		t.Fatal(err)
	}
	if err := in.Close(); err != nil {
		t.Fatal(err)
	}
	for {
		f, err := reader.Read()
		if err != nil {
			t.Fatal(err)
		}
		if _, ok := f.(*relaywire.Final); ok {
			break
		}
	}
	err = cmd.Wait()
	waited = true
	if err != nil {
		t.Fatalf("relay: %v %s", err, diagnostic.String())
	}
}

func closeOriginConn(t *testing.T, conn net.Conn) {
	t.Helper()
	if err := conn.Close(); err != nil {
		t.Error(err)
	}
}
