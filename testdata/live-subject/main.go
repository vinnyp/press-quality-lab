// live-subject is the synthetic live CLI; it is independent of offline forms.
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
	"time"
)

type behavior struct {
	run     func([]string, io.Reader, io.Writer) error
	request func(string, string) (map[string]any, error)
	list    func() (map[string]any, error)
}

// Tagged forms set only the hooks they replace; nil keeps the default.
var hooks behavior

func request(method, path string) (map[string]any, error) {
	if hooks.request != nil {
		return hooks.request(method, path)
	}
	return apiRequest(method, path)
}
func list() (map[string]any, error) {
	if hooks.list != nil {
		return hooks.list()
	}
	return listItems()
}

func apiRequest(method, path string) (map[string]any, error) {
	base, err := url.Parse(os.Getenv("LIVE_SUBJECT_BASE_URL"))
	if err != nil || base == nil || base.Host == "" {
		return nil, fmt.Errorf("base URL required")
	}
	ip := net.ParseIP(base.Hostname())
	if ip == nil || !ip.IsLoopback() {
		return nil, fmt.Errorf("loopback API required")
	}
	if base.Scheme != "http" && base.Scheme != "https" {
		return nil, fmt.Errorf("HTTP API required")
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
	defer func() {
		if err := resp.Body.Close(); err != nil {
			return
		}
	}()
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return nil, fmt.Errorf("API status %d", resp.StatusCode)
	}
	var result map[string]any
	if err := json.NewDecoder(resp.Body).Decode(&result); err != nil {
		return nil, fmt.Errorf("invalid API response")
	}
	return result, nil
}

func listItems() (map[string]any, error) {
	records := []any{}
	cursor := ""
	seen := map[string]bool{}
	for {
		path := "/widgets"
		if cursor != "" {
			path += "?cursor=" + url.QueryEscape(cursor)
		}
		page, err := request(http.MethodGet, path)
		if err != nil {
			return nil, err
		}
		rows, ok := page["records"].([]any)
		if !ok {
			return nil, fmt.Errorf("missing records")
		}
		records = append(records, rows...)
		if page["end"] == true {
			break
		}
		next, ok := page["cursor"].(string)
		if !ok || next == "" || seen[next] {
			return nil, fmt.Errorf("invalid paging cursor")
		}
		seen[next] = true
		cursor = next
	}
	return map[string]any{"records": records, "end": true, "source": "remote"}, nil
}
func storePath() (string, error) {
	root := os.Getenv("XDG_DATA_HOME")
	if root == "" {
		home := os.Getenv("HOME")
		if home == "" {
			return "", fmt.Errorf("HOME required")
		}
		root = filepath.Join(home, ".local", "share")
	}
	return filepath.Join(root, "live-subject", "store.json"), nil
}
func run(args []string, in io.Reader, out io.Writer) error {
	if hooks.run != nil {
		return hooks.run(args, in, out)
	}
	return runDefault(args, in, out)
}
func runDefault(args []string, in io.Reader, out io.Writer) error {
	if len(args) == 0 || args[0] == "--help" || args[0] == "-h" || (len(args) == 1 && args[0] == "help") {
		_, err := fmt.Fprint(out, `Synthetic live command-line subject.

Usage:
  live-subject [command]

Available Commands:
  list        List remote records or the local store
  get         Get a remote record by id
  search      Search the local store
  count       Count local records
  create      Create a remote record
  sync        Replace the local store with remote records
  mcp         (hidden) Serve the MCP interface
  help        Help about any command

Flags:
  -h, --help   help for live-subject

Use "live-subject [command] --help" for more information about a command.
`)
		return err
	}
	if len(args) == 2 && (args[1] == "--help" || args[1] == "-h") {
		flags := ""
		switch args[0] {
		case "list":
			flags = "      --local   read the local store\n"
		case "search":
			flags = "      --query string   search text\n"
		case "create":
			flags = "      --grade string   grade value\n"
		case "mcp":
			flags = "      --mcp-revision string   legacy, current, or both\n"
		}
		_, err := fmt.Fprintf(out, "Usage:\n  live-subject %s [flags]\n\nFlags:\n%s  -h, --help   help for %s\n", args[0], flags, args[0])
		return err
	}
	if args[0] == "mcp" {
		return serveMCP(args[1:], in, out)
	}
	var result map[string]any
	var err error
	switch {
	case len(args) == 2 && args[0] == "list" && args[1] == "--local":
		result, err = localList()
	case len(args) == 1 && (args[0] == "list" || args[0] == "sync"):
		result, err = list()
		if err == nil && args[0] == "sync" {
			var path string
			path, err = storePath()
			if err == nil {
				err = os.MkdirAll(filepath.Dir(path), 0700)
			}
			if err == nil {
				var b []byte
				b, err = json.Marshal(result)
				if err == nil {
					err = os.WriteFile(path, b, 0600)
				}
			}
		}
	case len(args) == 2 && args[0] == "get":
		result, err = request(http.MethodGet, "/widgets/"+url.PathEscape(args[1]))
	case args[0] == "search":
		query := ""
		if len(args) == 2 && strings.HasPrefix(args[1], "--query=") {
			query = strings.TrimPrefix(args[1], "--query=")
		} else if len(args) == 3 && args[1] == "--" {
			query = args[2]
		} else {
			return fmt.Errorf("invalid search arguments")
		}
		result, err = localList()
		if err == nil {
			rows, ok := result["records"].([]any)
			if !ok {
				return fmt.Errorf("missing records")
			}
			matches := []any{}
			for _, row := range rows {
				record, ok := row.(map[string]any)
				if !ok {
					continue
				}
				name, ok := record["name"].(string)
				if ok && strings.Contains(name, query) {
					matches = append(matches, row)
				}
			}
			result["records"] = matches
		}
	case len(args) == 1 && args[0] == "count":
		result, err = localList()
		if err == nil {
			rows, ok := result["records"].([]any)
			if !ok {
				return fmt.Errorf("missing records")
			}
			result = map[string]any{"count": len(rows)}
		}
	case args[0] == "create":
		path := "/widgets"
		if len(args) == 2 && strings.HasPrefix(args[1], "--grade=") {
			path += "?grade=" + url.QueryEscape(strings.TrimPrefix(args[1], "--grade="))
		} else if len(args) != 1 {
			return fmt.Errorf("invalid create arguments")
		}
		result, err = request(http.MethodPost, path)
	default:
		return fmt.Errorf("invalid command")
	}
	if err != nil {
		return err
	}
	return json.NewEncoder(out).Encode(result)
}
func main() {
	if err := run(os.Args[1:], os.Stdin, os.Stdout); err != nil {
		if _, writeErr := fmt.Fprintln(os.Stderr, err); writeErr != nil {
			os.Exit(1)
		}
		os.Exit(1)
	}
}
