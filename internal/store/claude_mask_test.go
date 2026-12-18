package store

import (
	"bytes"
	"encoding/json"
	"github.com/vinnyp/press-quality-lab/internal/livemask"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

const claudeTestValue = "synthetic /?+value_1234567890AbC"

// Literal spellings of the full forms in QL23, including all byte offsets.
var claudeTestForms = []string{
	"synthetic /?+value_1234567890AbC",
	"c3ludGhldGljIC8/K3ZhbHVlXzEyMzQ1Njc4OTBBYkM=",
	"c3ludGhldGljIC8/K3ZhbHVlXzEyMzQ1Njc4OTBBYkM",
	"c3ludGhldGljIC8_K3ZhbHVlXzEyMzQ1Njc4OTBBYkM=",
	"c3ludGhldGljIC8_K3ZhbHVlXzEyMzQ1Njc4OTBBYkM",
	"73796e746865746963202f3f2b76616c75655f31323334353637383930416243",
	"73796E746865746963202F3F2B76616C75655F31323334353637383930416243",
	"%73%79%6E%74%68%65%74%69%63%20%2F%3F%2B%76%61%6C%75%65%5F%31%32%33%34%35%36%37%38%39%30%41%62%43",
	"%73%79%6e%74%68%65%74%69%63%20%2f%3f%2b%76%61%6c%75%65%5f%31%32%33%34%35%36%37%38%39%30%41%62%43",
	"synthetic%20%2F%3F%2Bvalue_1234567890AbC",
	"synthetic%20%2f%3f%2bvalue_1234567890AbC",
	"synthetic+%2F%3F%2Bvalue_1234567890AbC",
	"synthetic+%2f%3f%2bvalue_1234567890AbC",
	"\\u0073\\u0079\\u006E\\u0074\\u0068\\u0065\\u0074\\u0069\\u0063\\u0020\\u002F\\u003F\\u002B\\u0076\\u0061\\u006C\\u0075\\u0065\\u005F\\u0031\\u0032\\u0033\\u0034\\u0035\\u0036\\u0037\\u0038\\u0039\\u0030\\u0041\\u0062\\u0043",
	"\\u0073\\u0079\\u006e\\u0074\\u0068\\u0065\\u0074\\u0069\\u0063\\u0020\\u002f\\u003f\\u002b\\u0076\\u0061\\u006c\\u0075\\u0065\\u005f\\u0031\\u0032\\u0033\\u0034\\u0035\\u0036\\u0037\\u0038\\u0039\\u0030\\u0041\\u0062\\u0043",
	"synthetic \\/?+value_1234567890AbC",
	"c3ludGhldGljIC8/K3ZhbHVlXzEyMzQ1Njc4OTBBYk",
	"N5bnRoZXRpYyAvPyt2YWx1ZV8xMjM0NTY3ODkwQWJD",
	"zeW50aGV0aWMgLz8rdmFsdWVfMTIzNDU2Nzg5MEFiQ",
	"c3ludGhldGljIC8_K3ZhbHVlXzEyMzQ1Njc4OTBBYk",
	"N5bnRoZXRpYyAvPyt2YWx1ZV8xMjM0NTY3ODkwQWJD",
	"zeW50aGV0aWMgLz8rdmFsdWVfMTIzNDU2Nzg5MEFiQ",
}

func TestClaudeStoredFullForms(t *testing.T) {
	s := trialStoreForTest(t)
	subject := livemask.New(nil, nil)
	s.masker = subject
	claude := livemask.NewClaudeCredential(claudeTestValue)
	s.SetClaudeCredential(claude)
	if s.masker != subject {
		t.Fatal("subject masker replaced by Claude masker")
	}
	for i, form := range claudeTestForms {
		raw, err := json.Marshal(form)
		if err != nil {
			t.Fatal(err)
		}
		data, err := EncodeTrialFile(s, "transcript", TranscriptLine{Channel: "stdout", Value: raw})
		if err != nil {
			t.Fatal(err)
		}
		want := `{"channel":"stdout","seq":0,"value":"` + strings.Repeat("*", len(form)) + `"}`
		if string(data) != want {
			t.Fatalf("form %d not fully masked", i)
		}
	}
	if n, _ := subject.ValueTotals(); n != 0 {
		t.Fatal("Claude value entered subject masker")
	}
	partial := "value_1234567890AbC"
	raw := claudeTestJSON(t, partial)
	data, err := EncodeTrialFile(s, "transcript", TranscriptLine{Channel: "stdout", Value: raw})
	if err != nil || !bytes.Contains(data, raw) {
		t.Fatal("Claude partial run was masked")
	}
	s.maskValue = func(raw string) (string, []livemask.Span) { return raw, nil }
	raw = claudeTestJSON(t, claudeTestValue)
	if _, err := EncodeTrialFile(s, "transcript", TranscriptLine{Channel: "stdout", Value: raw}); err == nil {
		t.Fatal("Claude confirm scan accepted leak")
	}
}
func TestClaudeStoredShapeBoundary(t *testing.T) {
	for _, length := range []int{19, 20, 40} {
		s := trialStoreForTest(t)
		value := "sk-ant-" + strings.Repeat("a", length)
		raw := claudeTestJSON(t, value)
		data, err := EncodeTrialFile(s, "transcript", TranscriptLine{Channel: "stdout", Value: raw})
		if err != nil {
			t.Fatal(err)
		}
		want := value
		if length >= 20 {
			want = strings.Repeat("*", 7+length)
		}
		if string(data) != `{"channel":"stdout","seq":0,"value":"`+want+`"}` {
			t.Fatalf("shape boundary %d", length)
		}
	}
}

func TestClaudeStoredTranscriptLearning(t *testing.T) {
	s := trialStoreForTest(t)
	s.SetClaudeCredential(livemask.NewClaudeCredential(claudeTestValue))
	s.masker.AddValue("synthetic_late_issued")
	s.masker.AddValue("synthetic_helper_token")
	const subject = "/synthetic/subject.json"
	if err := s.WriteLaunch(subject, LaunchRecord{Launch: 1}); err != nil {
		t.Fatal(err)
	}
	for i, form := range claudeTestForms {
		raw, err := json.Marshal(form + " synthetic_late_issued synthetic_helper_token")
		if err != nil {
			t.Fatal(err)
		}
		if _, err := s.WriteTranscript(subject, 1, []TranscriptLine{{Channel: "stdout", Value: raw}}); err != nil {
			t.Fatal(err)
		}
		data, err := os.ReadFile(filepath.Join(s.launchDir(subject, 1), "transcript.jsonl"))
		if err != nil {
			t.Fatal(err)
		}
		want := `{"channel":"stdout","seq":0,"value":"` + strings.Repeat("*", len(form)) + ` ********************* **********************"}` + "\n"
		if string(data) != want {
			t.Fatalf("stored transcript form %d", i)
		}
	}
}

func TestClaudeShapeConfirmScan(t *testing.T) {
	s := trialStoreForTest(t)
	s.maskValue = func(raw string) (string, []livemask.Span) { return raw, nil }
	_, err := EncodeTrialFile(s, "transcript", TranscriptLine{Channel: "stdout", Value: json.RawMessage(`"sk-ant-abcdefghijklmnopqrst"`)})
	if err == nil {
		t.Fatal("unmasked Claude shape passed confirm scan")
	}
}

func TestClaudeGeneratedMaskScan(t *testing.T) {
	s := trialStoreForTest(t)
	s.SetClaudeCredential(livemask.NewClaudeCredential("*"))
	data, err := EncodeTrialFile(s, "transcript", TranscriptLine{Channel: "stdout", Value: json.RawMessage(`"*"`)})
	if err != nil || string(data) != `{"channel":"stdout","seq":0,"value":"*"}` {
		t.Fatal("generated asterisk was not exempted by its mask span")
	}
}

func claudeTestJSON(t *testing.T, value string) json.RawMessage {
	t.Helper()
	raw, err := json.Marshal(value)
	if err != nil {
		t.Fatal(err)
	}
	return raw
}

// Literal QL23 forms, calculated independently from the UTF-8 inputs.
var claudeEncodingRows = []struct {
	value string
	forms []string
}{
	{"synthetic&<>\\u0041", []string{"synthetic&<>\\u0041", "c3ludGhldGljJjw+XHUwMDQx", "c3ludGhldGljJjw-XHUwMDQx", "73796e746865746963263c3e5c7530303431", "73796E746865746963263C3E5C7530303431", "%73%79%6E%74%68%65%74%69%63%26%3C%3E%5C%75%30%30%34%31", "%73%79%6e%74%68%65%74%69%63%26%3c%3e%5c%75%30%30%34%31", "synthetic%26%3C%3E%5Cu0041", "synthetic%26%3c%3e%5cu0041", "\\u0073\\u0079\\u006E\\u0074\\u0068\\u0065\\u0074\\u0069\\u0063\\u0026\\u003C\\u003E\\u005C\\u0075\\u0030\\u0030\\u0034\\u0031", "\\u0073\\u0079\\u006e\\u0074\\u0068\\u0065\\u0074\\u0069\\u0063\\u0026\\u003c\\u003e\\u005c\\u0075\\u0030\\u0030\\u0034\\u0031", "N5bnRoZXRpYyY8Plx1MDA0M", "zeW50aGV0aWMmPD5cdTAwND"}},
	{"9876543210123456789", []string{"9876543210123456789", "OTg3NjU0MzIxMDEyMzQ1Njc4OQ==", "OTg3NjU0MzIxMDEyMzQ1Njc4OQ", "39383736353433323130313233343536373839", "%39%38%37%36%35%34%33%32%31%30%31%32%33%34%35%36%37%38%39", "\\u0039\\u0038\\u0037\\u0036\\u0035\\u0034\\u0033\\u0032\\u0031\\u0030\\u0031\\u0032\\u0033\\u0034\\u0035\\u0036\\u0037\\u0038\\u0039", "OTg3NjU0MzIxMDEyMzQ1Njc4O", "k4NzY1NDMyMTAxMjM0NTY3OD", "5ODc2NTQzMjEwMTIzNDU2Nzg5"}},
}

func TestClaudeStoredEncodingValues(t *testing.T) {
	for _, row := range claudeEncodingRows {
		s := trialStoreForTest(t)
		s.SetClaudeCredential(livemask.NewClaudeCredential(row.value))
		const subject = "/synthetic/subject.json"
		for _, form := range row.forms {
			raw := claudeTestJSON(t, form)
			if form == "9876543210123456789" {
				raw = json.RawMessage(form)
			}
			if err := s.WriteLaunch(subject, LaunchRecord{Launch: 1, Model: form, Sampling: raw}); err != nil {
				t.Fatal(err)
			}
			if _, err := s.WriteTranscript(subject, 1, []TranscriptLine{{Channel: "stdout", Value: raw}}); err != nil {
				t.Fatal(err)
			}
			for _, name := range []string{"launch.json", "transcript.jsonl"} {
				data, err := os.ReadFile(filepath.Join(s.launchDir(subject, 1), name))
				if err != nil {
					t.Fatal(err)
				}
				var doc map[string]any
				if err := json.Unmarshal(data, &doc); err != nil {
					t.Fatal(err)
				}
				field := "value"
				if name == "launch.json" {
					field = "sampling"
				}
				if doc[field] != strings.Repeat("*", len(form)) {
					t.Fatal("masked JSON value missing")
				}
				if name == "launch.json" && doc["model"] != strings.Repeat("*", len(form)) {
					t.Fatal("masked trial field missing")
				}
				for _, forbidden := range row.forms {
					if bytes.Contains(data, []byte(forbidden)) {
						t.Fatal("encoded stored value survived")
					}
				}
			}
		}
	}
}

func TestClaudeMaskArgumentsConfirmation(t *testing.T) {
	s := trialStoreForTest(t)
	s.SetClaudeCredential(livemask.NewClaudeCredential("synthetic_claude"))
	raw := json.RawMessage(`{"value":"synthetic_claude"}`)
	got, err := s.MaskArguments(raw)
	if err != nil {
		t.Fatal(err)
	}
	if string(got) != `{"value":"****************"}` {
		t.Fatal("arguments did not use Claude masking")
	}
	s.maskValue = func(raw string) (string, []livemask.Span) { return raw, nil }
	if _, err := s.MaskArguments(raw); err == nil {
		t.Fatal("unconfirmed argument masking accepted")
	}
}
