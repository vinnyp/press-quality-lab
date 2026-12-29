package standing

import (
	"fmt"
	"os"
	"path/filepath"
	"reflect"
	"runtime/debug"
	"strings"
	"testing"

	"github.com/vinnyp/press-quality-lab/internal/kitpath"
)

func corpusBytes(t *testing.T) []byte {
	t.Helper()
	b, e := os.ReadFile(filepath.Join(kitpath.Resolve(".", kitpath.Certified), "named/corpus-list.jsonl"))
	if e != nil {
		t.Fatal(e)
	}
	return b
}

// QR1, QR2, QR3, QR15: this test checks the clause's behavior.
func TestMatch(t *testing.T) {
	l, e := Parse(corpusBytes(t))
	if e != nil {
		t.Fatal(e)
	}
	for _, r := range []struct {
		v string
		n int
	}{{"X-test.1", 2}, {"x-test.1", 0}, {"X-test.1.1", 0}, {"X-test.1.0", 0}, {"V-test.1", 0}, {"Z-test.subject", 0}, {"Z-test.computation", 0}, {"W-test.1", 0}, {"Y-test.1", 0}, {"", 0}} {
		t.Run(strings.NewReplacer("-", "_", ".", "_").Replace("Version_"+r.v), func(t *testing.T) {
			v := r.v
			var p *string
			if v != "" {
				p = &v
			}
			got, ps := l.Match("macos", p)
			want := "flagged"
			if r.n > 0 {
				want = "named"
			}
			if got != want || len(ps) != r.n || ps == nil {
				t.Fatalf("%s %v", got, ps)
			}
			if r.n > 0 {
				wantRefs := []PromotionRef{
					{EvidenceSHA256: "53f6f4a0c54f1b589865f156f954b53c1f4b32a780fa52dee943d6a91feec5e4", TestedCommit: "9821cda855403d3b5d895acf62e25bd39260f9a6", Build: "TEST1", Arch: "arm64"},
					{EvidenceSHA256: "3ffd0b9d5c4f26f5c911a1e86dc013a1f00a84dfa86bbb51da6c859958e18427", TestedCommit: "edaf6fa6f4192ef27c1fd79494ff445fda831266", Build: "TEST1", Arch: "arm64"},
				}
				if !reflect.DeepEqual(ps, wantRefs) {
					t.Fatalf("got %v want %v", ps, wantRefs)
				}
			}
		})
	}
	v := "X-test.1"
	if s, _ := l.Match("other", &v); s != "flagged" {
		t.Fatal(s)
	}
}

// QR6, QR7: this test checks the clause's behavior.
func TestParse(t *testing.T) {
	b := string(corpusBytes(t))
	lines := strings.Split(b, "\n")
	good := lines[0] + "\n" + lines[1] + "\n"
	withdrawal := lines[10]
	validWithdrawal := lines[0] + "\n" + lines[8] + "\n" + lines[11] + "\n"
	many := lines[0] + "\n"
	for i := 0; i < 64; i++ {
		line := strings.Replace(lines[1], "53f6f4a0c54f1b589865f156f954b53c1f4b32a780fa52dee943d6a91feec5e4", fmt.Sprintf("%064x", i), 1)
		many += line + "\n"
	}
	extra := strings.Replace(lines[1], "53f6f4a0c54f1b589865f156f954b53c1f4b32a780fa52dee943d6a91feec5e4", fmt.Sprintf("%064x", 64), 1)
	for _, r := range []struct{ name, in, want string }{
		{"count limit", many, ""}, {"count over", many + extra + "\n", "active promotion count"},
		{"valid", good, ""}, {"valid withdrawal", validWithdrawal, ""}, {"header only", lines[0] + "\n", ""},
		{"header missing", lines[1] + "\n", "header"}, {"header wrong", "{\"format_version\": \"1\"}\n", "header"},
		{"crlf", strings.ReplaceAll(good, "\n", "\r\n"), "line ending"}, {"unterminated", strings.TrimSuffix(good, "\n"), "line ending"},
		{"duplicate key", strings.Replace(good, `"kind":"promotion"`, `"kind":"promotion","kind":"promotion"`, 1), "JSON object"},
		{"missing promotion", lines[0] + "\n" + withdrawal + "\n", "withdrawal"},
		{"duplicate promotion", good + lines[1] + "\n", "duplicate promotion"},
		{"release newline", strings.Replace(good, `"X-test.1"`, `"X-test.1\n"`, 1), "schema"},
		{"reason control", strings.Replace(validWithdrawal, "Synthetic withdrawal", `control\tcharacter`, 1), "schema"},
		{"year zero", strings.Replace(good, "2026-11-29", "0000-11-29", 1), "date"},
		{"date", strings.Replace(good, "2026-11-29", "2026-02-30", 1), "date"},
		{"duplicate withdrawal", validWithdrawal + lines[11] + "\n", "withdrawal"},
		{"later header", good + lines[0] + "\n", "schema kind"},
		{"blank line", good + "\n", "JSON object"},
		{"array", lines[0] + "\n[]\n", "JSON object"},
		{"extra field", strings.Replace(good, `"kind":"promotion"`, `"extra":"x","kind":"promotion"`, 1), "schema fields"},
		{"missing field", strings.Replace(good, `"arch":"arm64",`, "", 1), "schema fields"},
		{"null field", strings.Replace(good, `"arch":"arm64"`, `"arch":null`, 1), "schema arch"},
		{"unsafe number", strings.Replace(good, `"arch":"arm64"`, `"arch":9007199254740992`, 1), "schema arch"},
		{"non character", strings.Replace(good, `"X-test.1"`, `"X-test.1\uffff"`, 1), "schema release"},
		{"surrogate", strings.Replace(good, `"X-test.1"`, `"X-test.1\ud800"`, 1), "JSON object"},
		{"invalid UTF8", strings.Replace(good, "X-test.1", "X-test."+string([]byte{255}), 1), "JSON object"},
		{"reason empty", strings.Replace(validWithdrawal, "Synthetic withdrawal", "", 1), "schema reason"},
		{"reason long", strings.Replace(validWithdrawal, "Synthetic withdrawal", strings.Repeat("a", 201), 1), "schema reason"},
		{"reason limit", strings.Replace(validWithdrawal, "Synthetic withdrawal", strings.Repeat("a", 200), 1), ""},
	} {
		t.Run(r.name, func(t *testing.T) {
			_, e := Parse([]byte(r.in))
			if r.want == "" {
				if e != nil {
					t.Fatal(e)
				}
			} else if e == nil || !strings.Contains(e.Error(), r.want) {
				t.Fatalf("got %v want %s", e, r.want)
			}
		})
	}
	quotedData := strings.Replace(validWithdrawal, "Synthetic withdrawal", `%s %!v(PANIC) $(synthetic)`, 1)
	parsed, err := Parse([]byte(quotedData))
	if err != nil {
		t.Fatal(err)
	}
	entries := parsed.Entries()
	if entries[len(entries)-1].Reason != `%s %!v(PANIC) $(synthetic)` {
		t.Fatal("withdrawal reason changed")
	}
}

// QR4: this test checks the clause's behavior.
func TestBinaryCommit(t *testing.T) {
	for _, r := range []struct {
		settings []debug.BuildSetting
		want     string
	}{{nil, "unknown"}, {[]debug.BuildSetting{{Key: "vcs.revision", Value: "0123456789abcdef0123456789abcdef01234567"}, {Key: "vcs.modified", Value: "false"}}, "0123456789abcdef0123456789abcdef01234567"}, {[]debug.BuildSetting{{Key: "vcs.revision", Value: "0123456789abcdef0123456789abcdef01234567"}, {Key: "vcs.modified", Value: "true"}}, "unknown"}, {[]debug.BuildSetting{{Key: "vcs.revision", Value: "0123456789abcdef0123456789abcdef01234567"}}, "unknown"}} {
		if got := BinaryCommit(debug.BuildInfo{Settings: r.settings}); got != r.want {
			t.Fatalf("%s != %s", got, r.want)
		}
	}
}

// QR8: this test checks the clause's behavior.
func TestWithdrawalNote(t *testing.T) {
	l, e := Parse(corpusBytes(t))
	if e != nil {
		t.Fatal(e)
	}
	withdrawn := "43ca7ba7b19988cd09868e8b3fbf7a48d430bc9ef28bb440ba02906176026ba4"
	active := "53f6f4a0c54f1b589865f156f954b53c1f4b32a780fa52dee943d6a91feec5e4"
	for _, r := range []struct {
		entries map[string]BaselineStanding
		want    []string
	}{
		{map[string]BaselineStanding{"b": {"named", []PromotionRef{{EvidenceSHA256: withdrawn}, {EvidenceSHA256: "missing"}}}, "a": {"named", []PromotionRef{{EvidenceSHA256: "missing"}, {EvidenceSHA256: withdrawn}}}}, []string{"missing", withdrawn}},
		{map[string]BaselineStanding{"a": {"named", []PromotionRef{{EvidenceSHA256: withdrawn}, {EvidenceSHA256: active}}}}, []string{}},
		{map[string]BaselineStanding{"a": {"flagged", []PromotionRef{{EvidenceSHA256: withdrawn}}}}, []string{}},
	} {
		if got := l.WithdrawalNote(r.entries); !reflect.DeepEqual(got, r.want) {
			t.Fatalf("%v != %v", got, r.want)
		}
	}
}
