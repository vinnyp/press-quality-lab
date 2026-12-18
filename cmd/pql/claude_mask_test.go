package main

import (
	"bytes"
	"errors"
	"github.com/vinnyp/press-quality-lab/internal/livemask"
	"github.com/vinnyp/press-quality-lab/internal/record"
	"io"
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

func TestClaudeErrorAndStreams(t *testing.T) {
	original := runGrade
	t.Cleanup(func() { runGrade = original })
	for i, form := range claudeTestForms {
		runGrade = func(o commandOptions) error {
			o.Masker.SetLive(livemask.New(nil, nil))
			o.Masker.SetClaudeCredential(livemask.NewClaudeCredential(claudeTestValue))
			for _, w := range []io.Writer{o.Output, o.Diagnostic} {
				if _, err := io.WriteString(w, "field="+form+"\n"); err != nil {
					return err
				}
			}
			return errors.New("fault=" + form)
		}
		var out, diagnostic bytes.Buffer
		code := run([]string{"grade", "synthetic.json"}, strings.NewReader(""), &out, &diagnostic)
		stars := strings.Repeat("*", len(form))
		if code != 70 || out.String() != "field="+stars+"\n" || diagnostic.String() != "field="+stars+"\npql: fault="+stars+"\n" {
			t.Fatalf("error and stream form %d", i)
		}
		m := record.NewMasker(nil, nil)
		m.SetClaudeCredential(livemask.NewClaudeCredential(claudeTestValue))
		diagnostic.Reset()
		steeringTrialDiagnostic(&diagnostic, m, func(s string) bool { return strings.Contains(s, form) }, errors.New("fault="+form))
		if diagnostic.String() != "pql: steering trial: fault="+stars+"\n" {
			t.Fatalf("trial diagnostic form %d", i)
		}
	}
}
func TestClaudeEngineFaultShapeBoundary(t *testing.T) {
	original := runGrade
	t.Cleanup(func() { runGrade = original })
	for _, length := range []int{19, 20} {
		value := "sk-ant-" + strings.Repeat("a", length)
		runGrade = func(commandOptions) error { return errors.New("fault=" + value) }
		var out, diagnostic bytes.Buffer
		code := run([]string{"grade", "synthetic.json"}, strings.NewReader(""), &out, &diagnostic)
		want := value
		if length >= 20 {
			want = strings.Repeat("*", len(value))
		}
		if code != 70 || diagnostic.String() != "pql: fault="+want+"\n" {
			t.Fatalf("engine shape %d", length)
		}
	}
}

type claudeFaultText struct{ text string }

func (e claudeFaultText) Error() string      { return "engine fault" }
func (e claudeFaultText) MaskedText() string { return e.text }

func TestClaudeEngineErrorBeforeEscape(t *testing.T) {
	original := runGrade
	t.Cleanup(func() { runGrade = original })
	const value = "synthetic\tClaude\ncredential"
	for _, preMasked := range []bool{false, true} {
		runGrade = func(o commandOptions) error {
			o.Masker.SetLive(livemask.New(nil, nil))
			o.Masker.SetClaudeCredential(livemask.NewClaudeCredential(value))
			if preMasked {
				return claudeFaultText{"fault=" + value}
			}
			return errors.New("fault=" + value)
		}
		var out, diagnostic bytes.Buffer
		code := run([]string{"grade", "synthetic.json"}, strings.NewReader(""), &out, &diagnostic)
		if code != 70 || diagnostic.String() != "pql: fault=***************************\n" {
			t.Fatal("engine error escaped before Claude masking")
		}
	}
}
