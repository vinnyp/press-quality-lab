package gateway

import (
	"encoding/json"
	"strings"
	"testing"

	"github.com/vinnyp/press-quality-lab/internal/mcp"
)

func TestListingValidation(t *testing.T) {
	config := fixture(t, &fakeSubject{}, "").config
	for _, row := range []struct{ name, tool, opening, fault string }{
		{"Duplicate", `{"name":"echo"},{"name":"echo"}`, `{}`, "duplicate tool name"},
		{"MissingName", `{}`, `{}`, "invalid tool name"},
		{"NullName", `{"name":null}`, `{}`, "invalid tool name"},
		{"NumberName", `{"name":7}`, `{}`, "invalid tool name"},
		{"EmptyName", `{"name":""}`, `{}`, "invalid tool name"},
		{"InvalidName", `{"name":"bad name"}`, `{}`, "invalid tool name"},
		{"LongName", `{"name":"` + strings.Repeat("a", 129) + `"}`, `{}`, "invalid tool name"},
		{"CredentialName", `{"name":"synthetic_fixture_12345678"}`, `{}`, "credential in tool name"},
		{"CredentialArrayKey", `{"name":"echo","inputSchema":{"allOf":[{"synthetic_fixture_12345678":{}}]}}`, `{}`, "credential in listing key"},
		{"CredentialKey", `{"name":"echo","inputSchema":{"properties":{"synthetic_fixture_12345678":{}}}}`, `{}`, "credential in listing key"},
		{"InstructionsNull", `{"name":"echo"}`, `{"instructions":null}`, "invalid instructions type"},
		{"InstructionsObject", `{"name":"echo"}`, `{"instructions":{}}`, "invalid instructions type"},
		{"DescriptionNull", `{"name":"echo","description":null}`, `{}`, "invalid description type"},
		{"DescriptionNumber", `{"name":"echo","description":7}`, `{}`, "invalid description type"},
		{"SchemaNull", `{"name":"echo","inputSchema":null}`, `{}`, "invalid inputSchema type"},
		{"SchemaArray", `{"name":"echo","inputSchema":[]}`, `{}`, "invalid inputSchema type"},
		{"AnnotationsNull", `{"name":"echo","annotations":null}`, `{}`, "invalid annotations type"},
		{"AnnotationsString", `{"name":"echo","annotations":"x"}`, `{}`, "invalid annotations type"},
	} {
		t.Run(row.name, func(t *testing.T) {
			if _, err := prepareServer(&fakeSubject{tools: []json.RawMessage{json.RawMessage(`{"name":"echo","description":"ok","inputSchema":{},"annotations":{}}`)}}, mcp.Answer{Kind: "result", Result: json.RawMessage(`{"instructions":"ok"}`)}, config); err != nil {
				t.Fatal(err)
			}
			var tools []json.RawMessage
			if err := json.Unmarshal([]byte("["+row.tool+"]"), &tools); err != nil {
				t.Fatal(err)
			}
			s, err := prepareServer(&fakeSubject{tools: tools}, mcp.Answer{Kind: "result", Result: json.RawMessage(row.opening)}, config)
			if err == nil || !strings.Contains(err.Error(), row.fault) || s != nil {
				t.Fatalf("listing returned = %v, error = %v; want %s", s != nil, err, row.fault)
			}
		})
	}
}

func TestListingOrderMatchesFrozenBytes(t *testing.T) {
	s := fixture(t, &fakeSubject{tools: []json.RawMessage{json.RawMessage(`{"name":"\u007a","extra":1e9999}`), json.RawMessage(`{"name":"A"}`)}}, "")
	out := request(t, s, "1", "tools/list", `{}`)
	var result map[string]json.RawMessage
	if err := json.Unmarshal(out["result"], &result); err != nil {
		t.Fatal(err)
	}
	want := `[{"_meta":{"anthropic/maxResultSizeChars":765},"name":"A"},{"_meta":{"anthropic/maxResultSizeChars":765},"name":"z"}]`
	if string(result["tools"]) != want || string(s.CanonicalTools()) != want {
		t.Fatalf("served %s frozen %s want %s", result["tools"], s.CanonicalTools(), want)
	}
}

func TestCallToolNames(t *testing.T) {
	for _, name := range []string{"", "bad name", "é", strings.Repeat("a", 129), "missing", "a_./-09"} {
		t.Run(name, func(t *testing.T) {
			f := &fakeSubject{}
			s := fixture(t, f, "")
			s.config.Forwarded["missing"] = 2
			out := request(t, s, "1", "tools/call", `{"name":`+string(mustJSON(t, name))+`}`)
			valid := name == "missing" || name == "a_./-09"
			if valid {
				if string(out["result"]) != `{"content":[{"text":"refused","type":"text"}],"isError":true}` || len(s.CallJournal()) != 1 || s.CallJournal()[0].Outcome != OutcomeRefusedOutsideForwardedSet {
					t.Fatalf("undeclared call: %s journal %+v", out, s.CallJournal())
				}
			} else if string(out["error"]) != `{"code":-32600,"message":"invalid"}` || len(s.CallJournal()) != 0 {
				t.Fatalf("malformed call: %s journal %+v", out, s.CallJournal())
			}
			if len(f.calls) != 0 {
				t.Fatalf("subject called: %v", f.calls)
			}
		})
	}
}

func mustJSON(t *testing.T, v any) []byte {
	t.Helper()
	raw, err := json.Marshal(v)
	if err != nil {
		t.Fatal(err)
	}
	return raw
}

func TestListingDoesNotMaskKeysOrNames(t *testing.T) {
	config := fixture(t, &fakeSubject{}, "").config
	config.Masker.AddValue("echo")
	config.Masker.AddValue("property")
	s, err := prepareServer(&fakeSubject{tools: []json.RawMessage{json.RawMessage(`{"name":"echo","inputSchema":{"property":"echo"}}`)}}, mcp.Answer{Kind: "result", Result: json.RawMessage(`{}`)}, config)
	if err != nil {
		t.Fatal(err)
	}
	out := request(t, s, "1", "tools/list", `{}`)
	want := `{"tools":[{"_meta":{"anthropic/maxResultSizeChars":765},"inputSchema":{"property":"****"},"name":"echo"}]}`
	if string(out["result"]) != want {
		t.Fatalf("listing = %s want %s", out["result"], want)
	}
}

func TestListingToolNameBoundary(t *testing.T) {
	config := fixture(t, &fakeSubject{}, "").config
	for _, name := range []string{"A_./-09", strings.Repeat("a", 128)} {
		tool := json.RawMessage(`{"name":` + string(mustJSON(t, name)) + `}`)
		s, err := prepareServer(&fakeSubject{tools: []json.RawMessage{tool}}, mcp.Answer{Kind: "result", Result: json.RawMessage(`{}`)}, config)
		if err != nil {
			t.Fatalf("valid tool name %q: %v", name, err)
		}
		out := request(t, s, "1", "tools/call", `{"name":`+string(mustJSON(t, name))+`}`)
		if out["error"] != nil || len(s.CallJournal()) != 1 || s.CallJournal()[0].Outcome != OutcomeRefusedOutsideForwardedSet {
			t.Fatalf("valid undeclared name %q: %s journal %+v", name, out, s.CallJournal())
		}
	}
}
