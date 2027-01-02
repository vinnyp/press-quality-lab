package subject

import (
	"testing"

	"github.com/vinnyp/press-quality-lab/internal/strictjson"
)

// QL21, QS7: offline settings reject only QH12's names and prefixes.
func TestOfflineEnvironmentUsesOnlyQS7(t *testing.T) {
	for _, name := range []string{"GODEBUG", "GOFLAGS", "http_proxy", "SSL_CERT_FILE", "LD_PRELOAD", "PQL_SYNTHETIC", "XDG_CONFIG_HOME"} {
		t.Run(name, func(t *testing.T) {
			s := version15Fixture(t)
			delete(s, "live")
			checkFixture(t, s, "")
			s["offline"] = strictjson.Array{File{"applies_to": strictjson.Array{strictjson.Array{}}, "args": strictjson.Array{}, "env": File{name: "synthetic"}}}
			if _, refusal := Parse(strictjson.Write(s)); refusal != nil {
				t.Fatalf("offline environment %s refused: %v", name, refusal)
			}
		})
	}
}
