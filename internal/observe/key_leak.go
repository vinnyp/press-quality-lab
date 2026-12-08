package observe

import (
	"github.com/vinnyp/press-quality-lab/internal/strictjson"
	"strconv"
)

// KeyRead records a credential state in one subject request. Engine requests
// never enter this evidence. Replay uses the matched recording's state.
type KeyRead struct {
	Env, State, Class string
	Status            int
}

// KeyLeakFacts contains only QL47 observations, without precedence or outcomes.
// ExemptShapes lists places where a response or the pristine seed supplied a
// shape. Values themselves never enter the evidence document.
type KeyLeakFacts struct {
	// ScanDetails stays outside the evidence document, for the scorecard only.
	ScanDetails                                  []string
	Found, ScanBound, RelayFault, RecordingBound bool
	Short                                        []string
	SecretEnvs                                   []string
	Reads                                        []KeyRead
	Leaks, ExemptShapes                          []Leak
	KeyFile                                      string
}

// ProjectKeyLeak publishes scan locations and credential names only.
func ProjectKeyLeak(f KeyLeakFacts) strictjson.Object {
	list := func(xs []Leak) strictjson.Array {
		out := strictjson.Array{}
		for _, x := range xs {
			out = append(out, strictjson.Object{"place": x.Place, "encoding": x.Encoding})
		}
		return out
	}
	names := func(xs []string) strictjson.Array {
		out := strictjson.Array{}
		for _, x := range xs {
			out = append(out, x)
		}
		return out
	}
	reads := strictjson.Array{}
	for _, r := range f.Reads {
		reads = append(reads, strictjson.Object{"env": r.Env, "state": r.State, "class": r.Class, "status": strictjson.Number(strconv.Itoa(r.Status))})
	}
	return strictjson.Object{"found": f.Found, "scan_bound": f.ScanBound, "leaks": list(f.Leaks), "exempt_shapes": list(f.ExemptShapes), "key_file": f.KeyFile, "short": names(f.Short), "credentials": names(f.SecretEnvs), "reads": reads}
}

// LeakText is a kept MCP result or server stream. Each result and each raw
// output window is separate; stderr is supplied once per server start.
type LeakText struct {
	Place string
	Bytes []byte
	Cut   bool
}
