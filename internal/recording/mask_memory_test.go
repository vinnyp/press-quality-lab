package recording

import (
	"runtime"
	"strconv"
	"strings"
	"testing"

	"github.com/vinnyp/press-quality-lab/internal/strictjson"
)

func TestRecordingMaskBodyReadAllocation(t *testing.T) {
	const count = 2048
	body := "[" + strings.Repeat("2000000000,", count-1) + "2000000000]"
	spans := make(strictjson.Array, 0, count)
	for i := 0; i < count; i++ {
		spans = append(spans, strictjson.Object{"at": strictjson.Number(strconv.Itoa(1 + 11*i)), "length": strictjson.Number("10"), "value": nil})
	}
	row := strictjson.Object{"request": strictjson.Object{"target": "items", "body": nil, "headers": strictjson.Array{}}, "response": strictjson.Object{"body": body, "body_encoding": "utf8", "headers": strictjson.Array{}}, "masks": strictjson.Object{"target": strictjson.Array{}, "request_headers": strictjson.Array{}, "request_body": strictjson.Array{}, "response_headers": strictjson.Array{}, "response_body": spans, "location": strictjson.Array{}}}
	for _, kind := range []string{"validate", "replay"} {
		t.Run(kind, func(t *testing.T) {
			var before, after runtime.MemStats
			runtime.ReadMemStats(&before)
			if kind == "validate" {
				if !validateMasks(row, map[string]string{}) {
					t.Fatal("valid spans rejected")
				}
			} else {
				r := &Replayer{numberMasks: map[string]bool{}, numberOrdinals: map[int]string{}}
				r.readNumberMasks(row)
				if len(r.numberMasks) != 1 || !r.numberMasks["2000000000"] {
					t.Fatal("number masks not read")
				}
			}
			runtime.ReadMemStats(&after)
			if used := after.TotalAlloc - before.TotalAlloc; used > 8<<20 {
				t.Fatalf("body read per span: allocated %d bytes", used)
			}
		})
	}
}
