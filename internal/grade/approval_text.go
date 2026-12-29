package grade

import (
	"fmt"
	"strings"

	"github.com/vinnyp/press-quality-lab/internal/record"
	"github.com/vinnyp/press-quality-lab/internal/strictjson"
)

// ApprovalLine masks values before encoding, then escapes the finished terminal
// line. Pass structured values directly, rather than pre-encoded JSON text.
func ApprovalLine(masker *record.Masker, format string, values ...any) string {
	if masker == nil {
		masker = record.NewMasker(nil, nil)
	}
	args := make([]any, len(values))
	for i, v := range values {
		if words, ok := v.([]string); ok {
			a := strictjson.Array{}
			for _, w := range words {
				a = append(a, w)
			}
			v = a
		}
		masked := record.MaskReport(strictjson.Object{"value": v}, masker)["value"]
		switch masked.(type) {
		case strictjson.Object, strictjson.Array:
			args[i] = strings.TrimSuffix(string(strictjson.Write(masked)), "\n")
		default:
			args[i] = masked
		}
	}
	return Escape(fmt.Sprintf(format, args...))
}
