package subject

import (
	"testing"

	"github.com/vinnyp/press-quality-lab/internal/strictjson"
)

// QL21, QS7: offline settings reject only QH12's names and prefixes.
func TestOfflineEnvironmentUsesOnlyQS7(t *testing.T) {
	for _, name := range []string{"GODEBUG", "GOFLAGS", "http_proxy", "HtTp_PrOxY", "https_proxy", "all_proxy", "no_proxy", "SSL_CERT_FILE", "SSL_CERT_DIR", "CURL_CA_BUNDLE", "REQUESTS_CA_BUNDLE", "NODE_EXTRA_CA_CERTS", "LD_PRELOAD", "PQL_SYNTHETIC", "XDG_CONFIG_HOME", "XDG_DATA_HOME", "XDG_CACHE_HOME", "XDG_STATE_HOME"} {
		t.Run(name, func(t *testing.T) {
			for _, mode := range []string{"WithoutLive", "WithLive"} {
				t.Run(mode, func(t *testing.T) {
					s := version15Fixture(t)
					if mode == "WithoutLive" {
						delete(s, "live")
					}
					checkFixture(t, s, "")
					s["offline"] = strictjson.Array{File{"applies_to": strictjson.Array{strictjson.Array{}}, "args": strictjson.Array{}, "env": File{name: "synthetic"}}}
					if _, refusal := Parse(strictjson.Write(s)); refusal != nil {
						t.Fatalf("offline environment %s refused: %v", name, refusal)
					}
				})
			}
		})
	}
}

// QS7, QH12: reserved names and both prefixes reject offline settings in every file.
func TestOfflineEnvironmentRejectsQH12(t *testing.T) {
	for _, name := range []string{"HOME", "TMPDIR", "PATH", "LANG", "LC_ALL", "TZ", "__CF_USER_TEXT_ENCODING", "DYLD_", "DYLD_SYNTHETIC", "__CF_", "__CF_SYNTHETIC"} {
		t.Run(name, func(t *testing.T) {
			for _, mode := range []string{"WithoutLive", "WithLive"} {
				t.Run(mode, func(t *testing.T) {
					s := version15Fixture(t)
					if mode == "WithoutLive" {
						delete(s, "live")
					}
					checkFixture(t, s, "")
					s["offline"] = strictjson.Array{File{"applies_to": strictjson.Array{strictjson.Array{}}, "args": strictjson.Array{}, "env": File{name: "synthetic"}}}
					checkFixture(t, s, "QS7")
				})
			}
		})
	}
}

// QL18, QL21: live declarations retain the live environment restrictions.
func TestLiveEnvironmentStillRejectsReservedNames(t *testing.T) {
	for _, name := range []string{"GODEBUG", "GOFLAGS", "http_proxy", "SSL_CERT_FILE", "LD_PRELOAD", "PQL_SYNTHETIC", "XDG_CONFIG_HOME"} {
		t.Run(name, func(t *testing.T) {
			s := version15Fixture(t)
			checkFixture(t, s, "")
			obj(s["live"])["env"] = File{name: "synthetic"}
			checkFixture(t, s, "QL18")
		})
	}
}
