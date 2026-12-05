package fakeapi

import (
	"fmt"
	"strings"
	"testing"
)

type schemaProbeTB struct{ testing.TB }

func (schemaProbeTB) Helper()           {}
func (schemaProbeTB) Fatal(args ...any) { panic("fatal " + fmt.Sprint(args...)) }
func (schemaProbeTB) Skip(args ...any)  { panic("skip " + fmt.Sprint(args...)) }

func TestRecordingSchemaUnavailable(t *testing.T) {
	t.Setenv("PATH", t.TempDir())
	for _, required := range []string{"0", "1"} {
		t.Run(required, func(t *testing.T) {
			t.Setenv("PQL_REQUIRE_RECORDING_SCHEMA", required)
			var got any
			func() {
				defer func() { got = recover() }()
				ValidateRecordingSchema(schemaProbeTB{}, "unused", "unused")
			}()
			want := "skip schema validation skipped:"
			if required == "1" {
				want = "fatal schema validation required:"
			}
			message, ok := got.(string)
			if !ok || !strings.HasPrefix(message, want) {
				t.Fatalf("schema availability: %v want %s", got, want)
			}
		})
	}
}
