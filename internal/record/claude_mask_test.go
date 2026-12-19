package record

import (
	"bytes"
	"github.com/vinnyp/press-quality-lab/internal/livemask"
	"github.com/vinnyp/press-quality-lab/internal/strictjson"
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

func TestClaudeTerminalFullForms(t *testing.T) {
	m := NewMasker(nil, nil)
	subject := livemask.New(nil, nil)
	m.SetLive(subject)
	m.SetClaudeCredential(livemask.NewClaudeCredential(claudeTestValue))
	if m.Live() != subject {
		t.Fatal("subject masker replaced")
	}
	for i, form := range claudeTestForms {
		if m.Mask("field="+form) != "field="+strings.Repeat("*", len(form)) {
			t.Fatalf("complete form %d", i)
		}
		for split := 0; split <= len(form); split++ {
			for range 2 {
				var out bytes.Buffer
				w := m.Writer(&out)
				for _, part := range []string{"field=" + form[:split], form[split:] + "\n"} {
					if _, err := io.WriteString(w, part); err != nil {
						t.Fatal(err)
					}
				}
				if err := w.Flush(); err != nil {
					t.Fatal(err)
				}
				if out.String() != "field="+strings.Repeat("*", len(form))+"\n" {
					t.Fatalf("stream form %d split %d", i, split)
				}
			}
		}
	}
	if n, _ := subject.ValueTotals(); n != 0 {
		t.Fatal("Claude value entered subject masker")
	}
}
func TestClaudeTerminalShapeBoundary(t *testing.T) {
	for _, live := range []bool{false, true} {
		for _, length := range []int{19, 20, 40} {
			for split := 0; split <= 7+length; split++ {
				m := NewMasker(nil, nil)
				if live {
					m.SetLive(livemask.New(nil, nil))
				}
				value := "sk-ant-" + strings.Repeat("a", length)
				want := value
				if length >= 20 {
					want = strings.Repeat("*", len(value))
				}
				if m.Mask(value) != want {
					t.Fatalf("complete shape %d", length)
				}
				var out bytes.Buffer
				w := m.Writer(&out)
				for _, part := range []string{value[:split], value[split:] + "\n"} {
					if _, err := io.WriteString(w, part); err != nil {
						t.Fatal(err)
					}
				}
				if err := w.Flush(); err != nil {
					t.Fatal(err)
				}
				if out.String() != want+"\n" {
					t.Fatalf("stream shape %d split %d live %v", length, split, live)
				}
			}
		}
	}
}

func TestClaudeTerminalNormalizedSplit(t *testing.T) {
	for _, removed := range []string{" ", "\t", "\n", "\r\n", "\f", "\v", "\x1b[31m", "\x1bX"} {
		m := NewMasker(nil, nil)
		m.SetLive(livemask.New(nil, nil))
		m.SetClaudeCredential(livemask.NewClaudeCredential("synthetic_Claude_value"))
		var out bytes.Buffer
		w := m.Writer(&out)
		for _, part := range []string{"field=synthetic_" + removed, "Claude_value\n"} {
			if _, err := io.WriteString(w, part); err != nil {
				t.Fatal(err)
			}
		}
		if err := w.Flush(); err != nil {
			t.Fatal(err)
		}
		if out.String() != "field="+strings.Repeat("*", 22+len(removed))+"\n" {
			t.Fatal("normalized Claude form leaked across writes")
		}
	}
}

// Literal QL23 forms, calculated independently from the UTF-8 inputs.
var claudeEncodingRows = []struct {
	value string
	forms []string
}{
	{"synthetic&<>\\u0041", []string{"synthetic&<>\\u0041", "c3ludGhldGljJjw+XHUwMDQx", "c3ludGhldGljJjw-XHUwMDQx", "73796e746865746963263c3e5c7530303431", "73796E746865746963263C3E5C7530303431", "%73%79%6E%74%68%65%74%69%63%26%3C%3E%5C%75%30%30%34%31", "%73%79%6e%74%68%65%74%69%63%26%3c%3e%5c%75%30%30%34%31", "synthetic%26%3C%3E%5Cu0041", "synthetic%26%3c%3e%5cu0041", "\\u0073\\u0079\\u006E\\u0074\\u0068\\u0065\\u0074\\u0069\\u0063\\u0026\\u003C\\u003E\\u005C\\u0075\\u0030\\u0030\\u0034\\u0031", "\\u0073\\u0079\\u006e\\u0074\\u0068\\u0065\\u0074\\u0069\\u0063\\u0026\\u003c\\u003e\\u005c\\u0075\\u0030\\u0030\\u0034\\u0031", "N5bnRoZXRpYyY8Plx1MDA0M", "zeW50aGV0aWMmPD5cdTAwND"}},
	{"9876543210123456789", []string{"9876543210123456789", "OTg3NjU0MzIxMDEyMzQ1Njc4OQ==", "OTg3NjU0MzIxMDEyMzQ1Njc4OQ", "39383736353433323130313233343536373839", "%39%38%37%36%35%34%33%32%31%30%31%32%33%34%35%36%37%38%39", "\\u0039\\u0038\\u0037\\u0036\\u0035\\u0034\\u0033\\u0032\\u0031\\u0030\\u0031\\u0032\\u0033\\u0034\\u0035\\u0036\\u0037\\u0038\\u0039", "OTg3NjU0MzIxMDEyMzQ1Njc4O", "k4NzY1NDMyMTAxMjM0NTY3OD", "5ODc2NTQzMjEwMTIzNDU2Nzg5"}},
}

func TestClaudeTerminalEncodingValues(t *testing.T) {
	for _, row := range claudeEncodingRows {
		m := NewMasker(nil, nil)
		m.SetClaudeCredential(livemask.NewClaudeCredential(row.value))
		for _, form := range row.forms {
			for split := 0; split <= len(form); split++ {
				var out bytes.Buffer
				w := m.Writer(&out)
				for _, part := range []string{"field=" + form[:split], form[split:] + "\n"} {
					if _, err := io.WriteString(w, part); err != nil {
						t.Fatal(err)
					}
				}
				if err := w.Flush(); err != nil {
					t.Fatal(err)
				}
				if out.String() != "field="+strings.Repeat("*", len(form))+"\n" {
					t.Fatal("encoded terminal value survived")
				}
			}
		}
	}
}

func TestClaudeRecordNumericCredentials(t *testing.T) {
	for _, claude := range []bool{false, true} {
		name := "Subject"
		if claude {
			name = "Claude"
		}
		t.Run(name, func(t *testing.T) {
			m := NewMasker(nil, nil)
			if claude {
				m.SetClaudeCredential(livemask.NewClaudeCredential("9876543210123456789"))
			} else {
				live := livemask.New(nil, nil)
				live.AddValue("9876543210123456789")
				m.SetLive(live)
			}
			doc := Object{"evidence": Array{Object{
				"expected": Object{"value": Array{strictjson.Number("9876543210123456789"), strictjson.Number("42")}},
				"observed": Object{"value": Array{strictjson.Number("9876543210123456789"), strictjson.Number("42")}},
			}}}
			maskText(doc, m)
			for _, field := range []string{"expected", "observed"} {
				values := array(object(object(array(doc["evidence"])[0])[field])["value"])
				if len(values) != 2 {
					t.Fatalf("%s evidence values missing", field)
				}
				if values[0] != "*******************" {
					t.Errorf("%s numeric credential was not a masked string", field)
				}
				if values[1] != strictjson.Number("42") {
					t.Errorf("%s changed an unrelated number", field)
				}
			}
		})
	}
}
