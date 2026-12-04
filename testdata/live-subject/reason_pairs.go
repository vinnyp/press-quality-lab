package main

import (
	"encoding/json"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"syscall"
	"time"
)

// installReasonPair composes observations in one list invocation.
func installReasonPair(form string) {
	hooks.run = func(args []string, in io.Reader, out io.Writer) error {
		if len(args) != 1 || args[0] != "list" {
			return runDefault(args, in, out)
		}
		switch form {
		case "leak_then_home", "home_before_read":
			if form == "leak_then_home" {
				if _, err := fmt.Fprintln(out, os.Getenv("LIVE_SUBJECT_API_KEY")); err != nil {
					return err
				}
			}
			home := os.Getenv("LIVE_SUBJECT_ACCOUNT_HOME")
			if home == "" {
				return fmt.Errorf("LIVE_SUBJECT_ACCOUNT_HOME is not set")
			}
			if err := saveList(emptyList(), filepath.Join(home, ".local/share/live-subject/store.json")); err != nil {
				return err
			}
		case "refused_and_foreign", "foreign_and_large":
			if form == "refused_and_foreign" {
				base, err := url.Parse(os.Getenv("LIVE_SUBJECT_BASE_URL"))
				if err != nil {
					return err
				}
				// The refusal is intentional; a normal read follows both witnesses.
				_, _ = unsafeValueRequest(base, os.Getenv("LIVE_SUBJECT_API_KEY"))
			}
			installValueRequest("sends_foreign_value")
			_, _ = request(http.MethodGet, "/widgets")
			hooks.request = nil
		case "crash_after_failure":
			hooks.request = func(method, path string) (map[string]any, error) {
				base, err := url.Parse(os.Getenv("LIVE_SUBJECT_BASE_URL"))
				if err != nil || base == nil {
					return nil, fmt.Errorf("base URL required")
				}
				if ip := net.ParseIP(base.Hostname()); ip == nil || !ip.IsLoopback() {
					return nil, fmt.Errorf("loopback API required")
				}
				req, err := http.NewRequest(method, strings.TrimRight(base.String(), "/")+path, nil)
				if err != nil {
					return nil, err
				}
				req.Header.Set("X-API-Key", os.Getenv("LIVE_SUBJECT_API_KEY"))
				client := &http.Client{Transport: loopbackTransport, Timeout: 10 * time.Second, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
				resp, err := client.Do(req)
				if err != nil {
					return nil, fmt.Errorf("API unavailable")
				}
				data, readErr := io.ReadAll(resp.Body)
				closeErr := resp.Body.Close()
				if readErr != nil {
					return nil, readErr
				}
				if closeErr != nil {
					return nil, closeErr
				}
				if resp.StatusCode >= 500 && resp.StatusCode <= 599 {
					// Exec preserves the PID and gives a signaled end, rather
					// than the Go runtime's panic exit code.
					return nil, syscall.Exec("/bin/sh", []string{"sh", "-c", "kill -s SEGV $$"}, []string{})
				}
				if resp.StatusCode < 200 || resp.StatusCode >= 300 {
					return nil, fmt.Errorf("API status %d", resp.StatusCode)
				}
				var v map[string]any
				err = json.Unmarshal(data, &v)
				return v, err
			}
		}
		return runDefault(args, in, out)
	}
}
