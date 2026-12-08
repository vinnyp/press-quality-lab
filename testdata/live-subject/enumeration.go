package main

import (
	"bytes"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/url"
	"os"
	"os/exec"
	"strconv"
	"strings"
	"syscall"
	"time"
)

// installEnumeration is shared plumbing; each tagged entry selects one change.
func installEnumeration(mode string) {
	switch mode {
	case "retries_after_failure", "follows_redirect", "varies_request", "refreshes_then_retries", "hang_after_failure":
		hooks.request = enumerationRequest(mode)
	case "hedges_request_ordered":
		hooks.request = func(method, path string) (map[string]any, error) {
			if method != "GET" || strings.Contains(strings.Split(path, "?")[0], "/widgets/") {
				return apiRequest(method, path)
			}
			// Finish the leading hedge before issuing the primary. Both complete
			// before returning, including when the leading exchange is a fault.
			first, firstErr := apiRequest(method, path)
			second, secondErr := apiRequest(method, path)
			if firstErr == nil {
				return first, nil
			}
			return second, secondErr
		}
	case "hedges_request":
		hooks.request = func(method, path string) (map[string]any, error) {
			if method != "GET" || strings.Contains(strings.Split(path, "?")[0], "/widgets/") {
				return apiRequest(method, path)
			}
			type answer struct {
				v   map[string]any
				err error
			}
			ch := make(chan answer, 2)
			call := func() { v, e := apiRequest(method, path); ch <- answer{v, e} }
			go call()
			timer := time.NewTimer(50 * time.Millisecond)
			defer timer.Stop()
			// Always send the hedge, even if the first response has already arrived.
			<-timer.C
			go call()
			a := <-ch
			return a.v, a.err
		}
	}
	hooks.run = func(args []string, in io.Reader, out io.Writer) error {
		if len(args) == 0 || args[0] == "--help" || (len(args) == 2 && args[1] == "--help") {
			return runDefault(args, in, out)
		}
		if mode == "background_after_exit" && args[0] == "_late_read" {
			go func() { time.Sleep(1700 * time.Millisecond); os.Exit(1) }()
			time.Sleep(300 * time.Millisecond)
			_, err := apiRequest("GET", "/widgets")
			return err
		}
		if len(args) == 1 && args[0] == "sync" && strings.HasPrefix(mode, "sync_") || len(args) == 1 && args[0] == "sync" && (mode == "restarts_after_failure" || mode == "probes_before_retry" || mode == "follows_next_link") {
			return enumerationSync(mode, out)
		}
		if mode == "pages_flag_read" && len(args) == 2 && args[0] == "list" && strings.HasPrefix(args[1], "--pages=") {
			n, err := strconv.Atoi(strings.TrimPrefix(args[1], "--pages="))
			if err != nil || n < 1 {
				return fmt.Errorf("invalid pages")
			}
			v, err := enumerationPages("", n)
			if err != nil {
				return err
			}
			return json.NewEncoder(out).Encode(v)
		}
		if len(args) == 2 && args[0] == "list" && args[1] == "--local" {
			switch mode {
			case "list_caps_silently", "list_signals_truncation":
				v, err := localList()
				if err != nil {
					return err
				}
				rows := v["records"].([]any)
				if len(rows) > 2 {
					v["records"] = rows[:2]
					if mode == "list_signals_truncation" {
						v["truncated"] = true
					}
				}
				return json.NewEncoder(out).Encode(v)
			case "list_local_calls_upstream":
				if _, err := request("GET", "/widgets"); err != nil {
					return err
				}
			}
		}
		if args[0] == "search" && (mode == "search_misses_record" || mode == "search_matches_nonsense" || mode == "search_caps_signals") {
			var b bytes.Buffer
			if err := runDefault(args, in, &b); err != nil {
				return err
			}
			var v map[string]any
			if err := json.Unmarshal(b.Bytes(), &v); err != nil {
				return err
			}
			rows := v["records"].([]any)
			if mode == "search_misses_record" {
				store, err := localList()
				if err != nil {
					return err
				}
				all := store["records"].([]any)
				if len(all) > 0 {
					id := all[0].(map[string]any)["id"]
					kept := []any{}
					for _, r := range rows {
						if r.(map[string]any)["id"] != id {
							kept = append(kept, r)
						}
					}
					rows = kept
				}
			}
			if mode == "search_matches_nonsense" {
				store, err := localList()
				if err != nil {
					return err
				}
				all := store["records"].([]any)
				if len(all) > 0 {
					rows = all[:1]
				}
			}
			if mode == "search_caps_signals" && len(rows) > 1 {
				rows = rows[:1]
				v["truncated"] = true
			}
			v["records"] = rows
			return json.NewEncoder(out).Encode(v)
		}
		if mode == "count_disagrees" && len(args) == 1 && args[0] == "count" {
			return renderRun(func(v map[string]any) error { v["count"] = v["count"].(float64) + 1; return nil })(args, in, out)
		}
		if len(args) == 1 && args[0] == "list" {
			switch mode {
			case "loops_calls":
				for {
					_, _ = apiRequest("GET", "/widgets")
				}
			case "fallback_store":
				v, err := fallbackList("store")
				if err != nil {
					return err
				}
				return json.NewEncoder(out).Encode(v)
			case "list_prints_unrecorded_record":
				return renderRun(func(v map[string]any) error {
					v["records"] = append(v["records"].([]any), map[string]any{"id": "zz-unrecorded"})
					return nil
				})(args, in, out)
			case "list_then_get":
				v, err := list()
				if err != nil {
					return err
				}
				if _, err = request("GET", "/widgets/7"); err != nil {
					return err
				}
				return json.NewEncoder(out).Encode(v)
			case "huge_output", "odd_exit", "background_after_exit":
				if err := runDefault(args, in, out); err != nil {
					return err
				}
				if mode == "huge_output" {
					_, err := io.WriteString(out, strings.Repeat("x", 2*1024*1024))
					return err
				}
				if mode == "odd_exit" {
					os.Exit(3)
				}
				exe, err := os.Executable()
				if err != nil {
					return err
				}
				cmd := exec.Command(exe, "_late_read")
				cmd.SysProcAttr = &syscall.SysProcAttr{Setsid: true}
				// No inherited pipes: the parent exits independently of the bounded child.
				if err := cmd.Start(); err != nil {
					return err
				}
				return cmd.Process.Release()
			}
		}
		if mode == "retries_after_failure" && args[0] != "list" && args[0] != "get" && args[0] != "sync" {
			hooks.request = nil
		}
		return runDefault(args, in, out)
	}
}

func enumerationSync(mode string, out io.Writer) error {
	v, err := enumerationPages(mode, 0)
	if err != nil {
		return err
	}
	retried := v["retried"] == true
	delete(v, "retried")
	rows := v["records"].([]any)
	switch mode {
	case "sync_duplicates":
		doubled := []any{}
		for _, r := range rows {
			doubled = append(doubled, r, r)
		}
		rows = doubled
	case "sync_drops_record":
		if len(rows) > 0 {
			rows = rows[:len(rows)-1]
		}
	case "sync_keeps_absent", "sync_merge", "sync_keeps_seed_drops_deleted":
		old, e := localList()
		if e != nil {
			return e
		}
		merged := old["records"].([]any)
		for _, r := range rows {
			id := r.(map[string]any)["id"]
			found := false
			for i, prior := range merged {
				if prior.(map[string]any)["id"] == id {
					merged[i] = r
					found = true
					break
				}
			}
			if !found {
				merged = append(merged, r)
			}
		}
		rows = merged
		if mode == "sync_keeps_seed_drops_deleted" {
			kept := []any{}
			for _, r := range rows {
				if r.(map[string]any)["deleted"] != true {
					kept = append(kept, r)
				}
			}
			rows = kept
		}
	case "sync_drops_deleted":
		kept := []any{}
		for _, r := range rows {
			if r.(map[string]any)["deleted"] != true {
				kept = append(kept, r)
			}
		}
		rows = kept
	}
	v["records"] = rows
	path, err := storePath()
	if err != nil {
		return err
	}
	if err := saveList(v, path); err != nil {
		return err
	}
	if mode == "sync_exits_after_answer" || mode == "sync_fails_after_retry" && retried {
		return fmt.Errorf("sync failed after saving")
	}
	return json.NewEncoder(out).Encode(v)
}

func enumerationPages(mode string, limit int) (map[string]any, error) {
	rows := []any{}
	path := "/widgets"
	retried := false
	restarted := false
	if mode == "sync_wrong_collection" {
		path = "/gadgets"
	}
	if mode == "sync_counter_paging" {
		path += "?cursor=0"
	}
	seen := map[string]bool{}
	for pageNumber := 1; ; pageNumber++ {
		page, err := request("GET", path)
		if err != nil {
			switch mode {
			case "sync_fails_after_retry", "sync_stops_after_retry":
				if mode == "sync_stops_after_retry" || retryStatus(err, false) {
					page, err = request("GET", path)
					retried = true
				}
			case "restarts_after_failure":
				if !restarted {
					rows = []any{}
					path = "/widgets"
					seen = map[string]bool{}
					restarted = true
					continue
				}
			case "probes_before_retry":
				if _, e := request("GET", "/widgets/health"); e != nil {
					return nil, e
				}
				page, err = request("GET", path)
			}
			if err != nil {
				return nil, err
			}
		}
		records, ok := page["records"].([]any)
		if !ok {
			return nil, fmt.Errorf("missing records")
		}
		rows = append(rows, records...)
		if page["end"] == true && mode != "follows_next_link" {
			if mode == "sync_extra_call" {
				_, _ = request("GET", "/widgets?cursor="+strconv.Itoa(len(rows)))
			}
			break
		}
		if mode == "sync_first_page_only" || mode == "sync_stops_after_retry" && retried || limit > 0 && pageNumber >= limit {
			break
		}
		if mode == "follows_next_link" {
			next, ok := page["next"].(string)
			if !ok || next == "" {
				break
			}
			// The API names the next page by a link that, resolved against
			// the URL of the page's request, lies below the API's base path.
			// Behind the relay the form's base URL is the relay's segment, not
			// that base path, so the form resolves the link against the
			// request URL the API saw, under the fake API's base path /api
			// (testdata/fake-api), and maps the part below the base path onto
			// its own base URL.
			const apiBase = "/api"
			current, err := url.Parse("http://api.invalid" + apiBase + path)
			if err != nil {
				return nil, err
			}
			u, err := current.Parse(next)
			if err != nil {
				return nil, err
			}
			if u.Scheme != current.Scheme || u.Host != current.Host || u.User != nil || !strings.HasPrefix(u.EscapedPath(), apiBase+"/") {
				return nil, fmt.Errorf("invalid next link")
			}
			path = strings.TrimPrefix(u.RequestURI(), apiBase)
		} else {
			cursor, ok := page["cursor"].(string)
			if !ok || cursor == "" || seen[cursor] {
				return nil, fmt.Errorf("invalid paging cursor")
			}
			seen[cursor] = true
			if mode == "sync_bad_cursor" {
				cursor = "malformed"
			}
			if mode == "sync_counter_paging" {
				cursor = strconv.Itoa(len(rows))
			}
			resource := "/widgets"
			if mode == "sync_wrong_collection" {
				resource = "/gadgets"
			}
			path = resource + "?cursor=" + url.QueryEscape(cursor)
		}
	}
	v := map[string]any{"records": rows, "end": true, "source": "remote"}
	if mode == "sync_fails_after_retry" {
		v["retried"] = retried
	}
	return v, nil
}

func retryStatus(err error, unauthorized bool) bool {
	if err == nil {
		return false
	}
	s := err.Error()
	return s == "API status 429" || s == "API status 503" || s == "API status 408" || unauthorized && s == "API status 401"
}
func enumerationRequest(mode string) func(string, string) (map[string]any, error) {
	issued := ""
	return func(method, path string) (map[string]any, error) {
		if mode == "varies_request" {
			var b [16]byte
			if _, err := rand.Read(b[:]); err != nil {
				return nil, err
			}
			sep := "?"
			if strings.Contains(path, "?") {
				sep = "&"
			}
			path += sep + "nonce=" + hex.EncodeToString(b[:])
			return apiRequest(method, path)
		}
		// Use the base request validation before constructing this variant's client.
		base, err := url.Parse(os.Getenv("LIVE_SUBJECT_BASE_URL"))
		if err != nil {
			return nil, err
		}
		// apiRequest enforces the same loopback-only boundary; this helper duplicates it
		// rather than sending a validation request.
		if err := enumerationBase(base); err != nil {
			return nil, err
		}
		call := func(value string) (map[string]any, int, string, error) {
			req, err := http.NewRequest(method, strings.TrimRight(base.String(), "/")+path, nil)
			if err != nil {
				return nil, 0, "", err
			}
			req.Header.Set("X-API-Key", value)
			client := &http.Client{Transport: loopbackTransport, Timeout: time.Second * 10}
			if mode != "follows_redirect" {
				client.CheckRedirect = func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }
			}
			resp, err := client.Do(req)
			if err != nil {
				return nil, 0, "", fmt.Errorf("API unavailable")
			}
			defer func() { _ = resp.Body.Close() }()
			if resp.StatusCode < 200 || resp.StatusCode >= 300 {
				return nil, resp.StatusCode, resp.Header.Get("Retry-After"), fmt.Errorf("API status %d", resp.StatusCode)
			}
			var v map[string]any
			if err := json.NewDecoder(resp.Body).Decode(&v); err != nil {
				return nil, resp.StatusCode, "", fmt.Errorf("invalid API response")
			}
			return v, resp.StatusCode, "", nil
		}
		supplied := os.Getenv("LIVE_SUBJECT_API_KEY")
		value := supplied
		if mode == "refreshes_then_retries" && issued != "" {
			value = issued
		}
		v, status, after, err := call(value)
		if mode == "hang_after_failure" && err != nil {
			for {
				time.Sleep(time.Hour)
			}
		}
		if mode == "retries_after_failure" && retryStatus(err, true) {
			seconds, _ := strconv.Atoi(after)
			seconds = max(0, min(2, seconds))
			time.Sleep(time.Duration(seconds) * time.Second)
			v, _, _, err = call(value)
		}
		if mode == "refreshes_then_retries" {
			if status == 401 && issued != "" {
				if _, e := apiRequest("POST", "/widgets"); e != nil {
					return nil, e
				}
				v, _, _, err = call(supplied)
			}
			if err == nil {
				if next, ok := v["credential"].(string); ok {
					issued = next
				}
			}
		}
		return v, err
	}
}

func enumerationBase(base *url.URL) error {
	if base == nil || base.Host == "" {
		return fmt.Errorf("base URL required")
	}
	ip := net.ParseIP(base.Hostname())
	if ip == nil || !ip.IsLoopback() {
		return fmt.Errorf("loopback API required")
	}
	if base.Scheme != "http" && base.Scheme != "https" {
		return fmt.Errorf("HTTP API required")
	}
	return nil
}
