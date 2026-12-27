//go:build scripted

package corpusrunner

import (
	"bytes"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
)

const maskTagPrefix = "row:QL69."

// maskTagFault says why a case's row:QL69 tags are not shown by its recording
// set. A set holds masks and not the text they replaced, so a string, a word and
// a container all show the same thing: a text mask in quotes.
func maskTagFault(covers []any, set string) error {
	var wanted []string
	for _, tag := range covers {
		if name := stringField(tag); strings.HasPrefix(name, maskTagPrefix) {
			wanted = append(wanted, strings.TrimPrefix(name, maskTagPrefix))
		}
	}
	if len(wanted) == 0 {
		return nil
	}
	files, err := filepath.Glob(filepath.Join(set, "exchanges", "*.jsonl"))
	if err != nil {
		return err
	}
	held := map[string]bool{}
	for _, file := range files {
		raw, err := os.ReadFile(file)
		if err != nil {
			return err
		}
		for _, line := range bytes.Split(bytes.TrimSpace(raw), []byte("\n")) {
			var exchange map[string]any
			if err := json.Unmarshal(line, &exchange); err != nil {
				return err
			}
			for _, side := range []string{"request", "response"} {
				if err := bodyMasks(object(exchange[side]), list(object(exchange["masks"])[side+"_body"]), held); err != nil {
					return err
				}
			}
		}
	}
	for _, name := range wanted {
		kind := name
		if name == "word" || name == "container" {
			kind = "quotes"
		}
		if !held[kind] {
			return fmt.Errorf("%s%s: the recording set holds no such replacement", maskTagPrefix, name)
		}
	}
	return nil
}

func bodyMasks(message map[string]any, spans []any, held map[string]bool) error {
	body := []byte(stringField(message["body"]))
	if message["body_encoding"] == "base64" {
		decoded, err := base64.StdEncoding.DecodeString(string(body))
		if err != nil {
			return err
		}
		body = decoded
	}
	quotedLines := map[int]bool{}
	for _, value := range spans {
		at, okAt := object(value)["at"].(float64)
		length, okLength := object(value)["length"].(float64)
		if !okAt || !okLength || at < 0 || length < 1 || int(at+length) > len(body) {
			return fmt.Errorf("a mask lies outside its body")
		}
		text := body[int(at):int(at+length)]
		switch {
		case regexp.MustCompile(`^2[0-9]{9}$`).Match(text):
			held["number"] = true
		case regexp.MustCompile(`^"pqlmasked[0-9a-f]{8}"$`).Match(text):
			held["quotes"] = true
			quotedLines[bytes.Count(body[:int(at)], []byte("\n"))] = true
		default:
			held["inside"] = true
		}
	}
	if len(quotedLines) > 1 && !json.Valid(body) {
		held["lines"] = true
	}
	return nil
}

// QT6: a row:QL69 tag is refused when the case's set holds no such replacement.
func TestMaskTagControls(t *testing.T) {
	for _, row := range []struct {
		name, tag, body string
		spans           [][2]int
		held            bool
	}{
		{"number", "number", `{"n":2000000000}`, [][2]int{{5, 10}}, true},
		{"number_not_listed", "number", `{"n":2000000000}`, nil, false},
		{"number_only_text", "number", `{"n":"pqlmasked00000001"}`, [][2]int{{5, 19}}, false},
		{"inside", "inside", `{"n":"a pqlmasked00000001"}`, [][2]int{{8, 17}}, true},
		{"inside_only_quotes", "inside", `{"n":"pqlmasked00000001"}`, [][2]int{{5, 19}}, false},
		{"quotes", "quotes", `{"n":"pqlmasked00000001"}`, [][2]int{{5, 19}}, true},
		{"word", "word", `{"n":"pqlmasked00000001"}`, [][2]int{{5, 19}}, true},
		{"container_only_number", "container", `{"n":2000000000}`, [][2]int{{5, 10}}, false},
		{"lines", "lines", "\"pqlmasked00000001\"\n\"pqlmasked00000001\"", [][2]int{{0, 19}, {20, 19}}, true},
		{"lines_only_one", "lines", "\"pqlmasked00000001\"\n{}", [][2]int{{0, 19}}, false},
	} {
		t.Run(row.name, func(t *testing.T) {
			set := t.TempDir()
			if err := os.Mkdir(filepath.Join(set, "exchanges"), 0700); err != nil {
				t.Fatal(err)
			}
			spans := []any{}
			for _, span := range row.spans {
				spans = append(spans, map[string]any{"at": span[0], "length": span[1], "value": nil})
			}
			line, err := json.Marshal(map[string]any{"request": map[string]any{"body": nil, "body_encoding": nil}, "response": map[string]any{"body": row.body, "body_encoding": "utf8"}, "masks": map[string]any{"request_body": []any{}, "response_body": spans}})
			if err != nil {
				t.Fatal(err)
			}
			if err := os.WriteFile(filepath.Join(set, "exchanges", "a.jsonl"), append(line, '\n'), 0600); err != nil {
				t.Fatal(err)
			}
			if err := maskTagFault([]any{"cause:other"}, set); err != nil {
				t.Fatal("untagged case refused", err)
			}
			if err := maskTagFault([]any{maskTagPrefix + row.tag}, set); (err == nil) != row.held {
				t.Fatalf("fault %v, want held %v", err, row.held)
			}
		})
	}
}
