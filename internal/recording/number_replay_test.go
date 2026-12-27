package recording

import (
	"encoding/json"
	"testing"

	"github.com/vinnyp/press-quality-lab/internal/jcs"
	"github.com/vinnyp/press-quality-lab/internal/livemask"
	"github.com/vinnyp/press-quality-lab/internal/strictjson"
)

// QL56: a numeric canary matches its number mask at each site.
func TestReplayNumberCanarySites(t *testing.T) {
	for _, site := range []string{"query", "path", "body", "string", "member", "run", "longer"} {
		t.Run(site, func(t *testing.T) {
			key := matchObject(t, matchKey)
			digest, err := jcs.Digest(key)
			if err != nil {
				t.Fatal(err)
			}
			target, body, inTarget, inBody := "items/2000000000", "", "items/87654321", ""
			switch site {
			case "query":
				target, inTarget = "items?page=2000000000", "items?page=87654321"
			case "body":
				target, inTarget = "items", "items"
				body, inBody = `{"page":2000000000}`, `{"page":8.7654321e7}`
			case "string":
				target, inTarget = "items", "items"
				body, inBody = `{"page":"2000000000"}`, `{"page":"87654321"}`
			case "member":
				target, inTarget = "items", "items"
				body, inBody = `{"2000000000":true}`, `{"87654321":true}`
			case "run":
				target, inTarget = "items/item-2000000000", "items/item-87654321"
			case "longer":
				target, inTarget = "items/pqlmasked00000001x", "items/876543210x"
			}
			row := matchObject(t, `{"request":{"method":"POST","target":"items","body":null},"credentials":[{"env":"SYNTH","state":"supplied"}],"response":{"status":200,"headers":[],"body":"2000000000","body_encoding":"utf8"},"class":"answered","closed":"completed","masks":{"response_body":[{"at":0,"length":10,"value":1}]}}`)
			req, reqOK := row["request"].(strictjson.Object)
			if !reqOK {
				t.Fatalf("expected strictjson.Object, got %T", row["request"])
			}
			req["target"] = target
			req["body"] = body
			r, err := NewReplayer(&ReplaySet{Facts: strictjson.Object{"recording_version": "2"}, Exchanges: map[string][]strictjson.Object{digest: {row}}}, []ReplayCredential{{Env: "SYNTH", Placed: livemask.Credential{Value: "87654321", Secret: true}}})
			if err != nil {
				t.Fatal(err)
			}
			if err := r.Open("run", ReplayInvocation{Key: key}); err != nil {
				t.Fatal(err)
			}
			got := askReplay(t, r, "run", "POST", inTarget, inBody, []replayState{{"SYNTH", "supplied"}})
			if site == "longer" {
				if !got.Unmatched {
					t.Fatal("longer number took number mask")
				}
				return
			}
			if got.Unmatched {
				t.Fatal("number canary did not match")
			}
			var response struct{ Body []byte }
			if err := json.Unmarshal(got.Response, &response); err != nil || string(response.Body) != "2000000000" {
				t.Fatalf("response: %q %v", response.Body, err)
			}
		})
	}
}

// QL55: text like a mask that no list names is the API's own.
func TestReplayLiteralMaskText(t *testing.T) {
	key := matchObject(t, matchKey)
	digest, err := jcs.Digest(key)
	if err != nil {
		t.Fatal(err)
	}
	row := matchObject(t, `{"request":{"method":"GET","target":"items","body":null},"credentials":[],"response":{"status":200,"headers":[],"body":"[2000000000,\"pqlmasked00000001\"]","body_encoding":"utf8"},"class":"answered","closed":"completed","masks":{"target":[],"request_headers":[],"request_body":[],"response_headers":[],"response_body":[],"location":[]}}`)
	r, err := NewReplayer(&ReplaySet{Facts: strictjson.Object{"recording_version": "2"}, Exchanges: map[string][]strictjson.Object{digest: {row}}}, nil)
	if err != nil {
		t.Fatal(err)
	}
	if len(r.numberMasks) != 0 || len(r.numberOrdinals) != 0 {
		t.Fatal("API text taken for a mask")
	}
	if err := r.Open("run", ReplayInvocation{Key: key}); err != nil {
		t.Fatal(err)
	}
	got := askReplay(t, r, "run", "GET", "items", "", nil)
	var response struct{ Body []byte }
	if err := json.Unmarshal(got.Response, &response); err != nil {
		t.Fatal(err)
	}
	if got.Unmatched || string(response.Body) != `[2000000000,"pqlmasked00000001"]` {
		t.Fatalf("response=%s unmatched=%v", response.Body, got.Unmatched)
	}
}

func TestReplayDigitCredentialState(t *testing.T) {
	for _, version := range []string{"1", "2"} {
		for _, state := range []string{"supplied", "canary_bad_key", "derived", "other", "absent"} {
			t.Run("version"+version+"_"+state, func(t *testing.T) {
				credentials := []ReplayCredential{{Env: "SYNTH", Query: "auth", Placed: livemask.Credential{Value: "87654321", Bad: []string{"76543210"}, Secret: true}}}
				r := matcherFixture(t, `{"method":"GET","target":"items?auth=pqlmasked00000001","body":null}`, `[{"env":"SYNTH","state":"`+state+`"}]`, credentials, ReplayInvocation{})
				if version == "2" {
					r.numberOrdinals = map[int]string{1: "2000000000"}
					r.numberMasks = map[string]bool{"2000000000": true}
				}
				if askReplay(t, r, "run", "GET", "items?auth=87654321", "", []replayState{{"SYNTH", state}}).Unmatched {
					t.Fatal("credential state changed")
				}
				other := "other"
				if state == "other" {
					other = "supplied"
				}
				if !askReplay(t, r, "run", "GET", "items?auth=87654321", "", []replayState{{"SYNTH", other}}).Unmatched {
					t.Fatal("different credential state matched")
				}
			})
		}
	}
}
