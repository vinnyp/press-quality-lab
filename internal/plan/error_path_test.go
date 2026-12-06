package plan

import "testing"

func TestErrorPathOnceFirstWrite(t *testing.T) {
	in := liveFixture(t, "case-182")
	in.Subject["runbooks"] = Array{}
	live := obj(in.Subject["live"])
	live["runbooks"] = Array{}
	live["sync"] = "none"
	for _, v := range arr(in.Subject["commands"]) {
		c := obj(v)
		if same(c["words"], Array{"create"}) {
			c["class"] = "destructive"
			c["byte_bound"] = nil
			c["exit_codes"] = nil
		}
	}
	for _, v := range arr(live["commands"]) {
		c := obj(v)
		if same(c["words"], Array{"create"}) {
			c["remote_safe"] = "once"
		}
	}
	// Destructive scope admits the writer without the safe-command probes.
	in.Scopes = append(in.Scopes, "destructive")
	p := mustLive(t, in)
	arms := map[string]bool{}
	for _, ch := range p.Checks {
		if ch.Preimage["family"] == "error_path" && same(obj(ch.Preimage["invocation"])["words"], Array{"create"}) {
			arms[text(ch.Preimage["probe"])] = true
		}
	}
	if !arms["injected_429"] || arms["injected_5xx"] {
		t.Fatalf("arms %v", arms)
	}
}

func TestErrorPathSourcePlacement(t *testing.T) {
	in := liveFixture(t, "case-182")
	live := obj(in.Subject["live"])
	live["source_field"] = Object{"placeholder": "Supply source"}
	count := 0
	p := mustLive(t, in)
	for _, ch := range p.Checks {
		if ch.Preimage["family"] != "error_path" {
			continue
		}
		c := liveCommand(in.Subject, arr(obj(ch.Preimage["invocation"])["words"]))
		if c["prints_source"] == true {
			count++
			if len(ch.Keys) != 0 {
				t.Fatalf("placeholder arm has keys %v", ch.Keys)
			}
		}
	}
	if count == 0 {
		t.Fatal("no source dependent arms")
	}
	doc, _ := statedFixture(t, p)
	for _, v := range arr(doc["invocations"]) {
		entry := obj(v)
		words := arr(obj(entry["target"])["words"])
		if words == nil {
			continue
		}
		c := liveCommand(in.Subject, words)
		if c["prints_source"] == true && (intValue(entry["bad_key_calls"]) != 0 || intValue(entry["forwarded_retries"]) != 0) {
			t.Fatalf("placeholder arms priced %v", entry)
		}
	}

}

func TestErrorPathBasicPlaceholderPrice(t *testing.T) {
	in := liveFixture(t, "case-182")
	live := obj(in.Subject["live"])
	live["source_field"] = Object{"placeholder": "Supply source"}
	secret := obj(arr(live["credentials"])[0])
	secret["location"] = Object{"header": "Authorization", "scheme": "Basic"}
	live["credentials"] = append(arr(live["credentials"]), Object{"env": "SYNTH_USER", "secret": false, "part_of": secret["env"], "location": Object{"header": "Authorization", "scheme": "Basic"}, "form": nil})
	doc, _ := statedFixture(t, mustLive(t, in))
	total := 0
	for _, v := range arr(doc["invocations"]) {
		entry := obj(v)
		total += intValue(entry["bad_key_calls"])
		if same(obj(entry["target"])["words"], Array{"get"}) && intValue(entry["bad_key_calls"]) != 1 {
			t.Fatalf("first placed Basic arm not priced %v", entry)
		}
	}
	if total != 1 {
		t.Fatalf("Basic bad call total %d", total)
	}
}
