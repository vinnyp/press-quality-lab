//go:build netform_pages_integer || netform_changes_integer || netform_drops_unreadable_row || netform_skips_unparseable_page || netform_returns_masked_number

package main

import (
	"encoding/json"
	"fmt"
	"net"
	"net/http"
	"net/url"
	"os"
	"strings"
	"time"
)

func maskingRequest(method, path, body string) (map[string]any, error) {
	base, err := url.Parse(os.Getenv("LIVE_SUBJECT_BASE_URL"))
	if err != nil || base == nil || base.Host == "" {
		return nil, fmt.Errorf("base URL required")
	}
	if ip := net.ParseIP(base.Hostname()); ip == nil || !ip.IsLoopback() {
		return nil, fmt.Errorf("loopback API required")
	}
	if base.Scheme != "http" && base.Scheme != "https" {
		return nil, fmt.Errorf("HTTP API required")
	}
	req, err := http.NewRequest(method, strings.TrimRight(base.String(), "/")+path, strings.NewReader(body))
	if err != nil {
		return nil, err
	}
	req.Header.Set("X-API-Key", os.Getenv("LIVE_SUBJECT_API_KEY"))
	if body != "" {
		req.Header.Set("Content-Type", "application/json")
	}
	client := &http.Client{Transport: loopbackTransport, Timeout: 10 * time.Second, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	resp, err := client.Do(req)
	if err != nil {
		return nil, fmt.Errorf("API unavailable")
	}
	defer func() { _ = resp.Body.Close() }()
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return nil, fmt.Errorf("API status %d", resp.StatusCode)
	}
	decoder := json.NewDecoder(resp.Body)
	decoder.UseNumber()
	var result map[string]any
	if err := decoder.Decode(&result); err != nil {
		return nil, fmt.Errorf("invalid API response")
	}
	return result, nil
}

func installMasking(form string) {
	hooks.list = func() (map[string]any, error) {
		records := []any{}
		cursor := ""
		seen := map[string]bool{}
		for pageNo := 0; pageNo < 16; pageNo++ {
			path := "/widgets"
			if cursor != "" {
				path += "?cursor=" + url.QueryEscape(cursor)
			}
			page, err := maskingRequest(http.MethodGet, path, "")
			if err != nil {
				if form == "skips_unparseable_page" && err.Error() == "invalid API response" {
					return map[string]any{"records": []any{}, "end": true, "source": "remote"}, nil
				}
				return nil, err
			}
			if form == "returns_masked_number" {
				n, ok := page["number"].(json.Number)
				if !ok {
					return nil, fmt.Errorf("missing number")
				}
				for _, call := range []struct{ method, path, body string }{
					{"GET", "/widgets/" + n.String(), ""},
					{"GET", "/widgets?echo=" + url.QueryEscape(n.String()), ""},
					{"POST", "/widgets", `{"number":` + n.String() + `}`},
				} {
					if _, err := maskingRequest(call.method, call.path, call.body); err != nil {
						return nil, err
					}
				}
			}
			rows, ok := page["records"].([]any)
			if !ok {
				return nil, fmt.Errorf("missing records")
			}
			for _, row := range rows {
				if form == "drops_unreadable_row" {
					if _, ok := row.(map[string]any); !ok {
						continue
					}
				}
				records = append(records, row)
			}
			if page["end"] == true || form == "returns_masked_number" {
				return map[string]any{"records": records, "end": true, "source": "remote"}, nil
			}
			n, ok := page["cursor"].(json.Number)
			if !ok {
				return nil, fmt.Errorf("invalid paging cursor")
			}
			if form == "changes_integer" {
				v, err := n.Int64()
				if err != nil {
					return nil, err
				}
				n = json.Number(fmt.Sprint(v + 1))
			}
			cursor = n.String()
			if seen[cursor] {
				return nil, fmt.Errorf("repeated cursor")
			}
			seen[cursor] = true
		}
		return nil, fmt.Errorf("too many pages")
	}
	// Get allows the same programs to fetch the raw-body table fixtures. The
	// decoder consumes a value from a line-delimited body without changing it.
	hooks.request = func(method, path string) (map[string]any, error) { return maskingRequest(method, path, "") }
}
