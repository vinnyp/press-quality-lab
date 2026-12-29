//go:build scripted

package scripted

import (
	"github.com/vinnyp/press-quality-lab/internal/standing"
	"github.com/vinnyp/press-quality-lab/internal/strictjson"
	"testing"
)

func TestScriptedUnsupportedHostGate(t *testing.T) {
	for _, r := range []struct{ name, kind, arch, want string }{{"Architecture", "macos", "x86_64", "self_test_architecture"}, {"System", "other", "arm64", "not_macos"}} {
		t.Run(r.name, func(t *testing.T) {
			h := host11(t)
			obj(h["system"])["kind"] = r.kind
			obj(h["system"])["arch"] = r.arch
			s, err := Read11(strictjson.Write(h), readFile(t, kit+"/examples/behaviour-01.json"), nil)
			if err != nil {
				t.Fatal(err)
			}
			c, err := s.Controls()
			if err != nil {
				t.Fatal(err)
			}
			if c.GatePassed() || c.SelfTestPassed {
				t.Fatalf("unsupported host passed %+v", c)
			}
			cause := standing.GateCause(true, r.kind, &r.arch, c)
			if cause == nil || *cause != r.want {
				t.Fatalf("cause %v", cause)
			}

		})
	}
}
