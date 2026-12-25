package plan

import "testing"

func TestBareExclusionDoesNotInventSyncMembers(t *testing.T) {
	for _, filled := range []bool{false, true} {
		in := liveFixture(t, "case-184")
		l := obj(in.Subject["live"])
		in.Subject["runbooks"], l["runbooks"] = Array{}, Array{}
		bare := copyObject(obj(arr(in.Subject["commands"])[0]))
		bare["words"] = Array{}
		in.Subject["commands"] = append(arr(in.Subject["commands"]), bare)
		decl := copyObject(obj(arr(l["commands"])[0]))
		decl["words"], decl["must_not_run"] = Array{}, "requires input"
		l["commands"] = append(arr(l["commands"]), decl)
		tool := obj(arr(obj(l["mcp"])["tools"])[0])
		l["runbooks"] = Array{reviewBook("tool-only", reviewStep("call", Object{"tool": tool["name"], "arguments": Object{}}, reviewCheck("execution")))}
		liveCommand(in.Subject, Array{"get"})["prints_source"] = true
		liveCommand(in.Subject, Array{"get"})["network_down"] = "store"
		if !filled {
			l["sync"] = Object{"placeholder": "sync declaration"}
		}
		p := mustLive(t, in)
		run, store := false, false
		for _, ch := range p.Checks {
			run = run || ch.Preimage["family"] == "sync" && ch.Preimage["probe"] == "run"
			store = store || ch.Preimage["family"] == "source_label" && ch.Preimage["probe"] == "store"
		}
		if len(p.Runbooks) != 1 || len(p.Exclusions[0].Runbooks) != 0 {
			t.Fatal("bare exclusion removed tool-only book")
		}
		if !run || !store {
			t.Fatalf("filled=%v sync=%v store=%v", filled, run, store)
		}
	}
}

func TestOnceSyncKeepsOnlyItsOwnHome(t *testing.T) {
	for _, owner := range []string{"probe", "injected", "runbook", "sync"} {
		t.Run(owner, func(t *testing.T) {
			in := liveFixture(t, "case-184")
			l := obj(in.Subject["live"])
			in.Subject["runbooks"], l["runbooks"] = Array{}, Array{}
			c := liveCommand(in.Subject, Array{"sync"})
			c["remote_effect"], c["remote_safe"] = "writes", "once"
			reader := liveCommand(in.Subject, Array{"get"})
			reader["prints_source"], reader["network_down"] = true, "store"
			if owner == "injected" {
				cmd := DeclaredCommand(in.Subject, Array{"sync"})
				cmd["byte_bound"], cmd["exit_codes"], c["local_writes"] = nil, nil, true
			}
			if owner == "sync" {
				c["remote_safe"] = true
			}
			if owner == "runbook" {
				book := reviewBook("writer", reviewStep("write", Object{"words": Array{"sync"}}, reviewCheck("execution")))
				book["modes"] = Array{"live", "replay"}
				l["runbooks"] = Array{book}
			}
			p := mustLive(t, in)
			found := false
			for _, ch := range p.Checks {
				if ch.Preimage["family"] == "sync" || ch.Preimage["family"] == "source_label" && ch.Preimage["probe"] == "store" {
					found = true
					if owner != "sync" {
						t.Fatalf("%s retained %v", owner, ch.Preimage)
					}
					if ch.Preimage["probe"] == "run" && (len(ch.Keys) != 1 || ch.Keys[0]["family"] != "sync") {
						t.Fatal("shared sync home", ch.Keys)
					}
				}
			}
			if owner == "sync" && !found {
				t.Fatal("own sync omitted")
			}
			if owner != "sync" {
				omitted := false
				for _, o := range p.Omitted {
					omitted = omitted || o.Family == "sync" && o.Cause == "run_once"
				}
				if !omitted {
					t.Fatal("sync omission missing")
				}
			}
		})
	}
}

func TestOnceCutPrecedesBookExclusion(t *testing.T) {
	for _, excludedPrefix := range []bool{false, true} {
		in := liveFixture(t, "case-184")
		l := obj(in.Subject["live"])
		in.Subject["runbooks"] = Array{}
		liveCommand(in.Subject, Array{"sync"})["remote_safe"] = "once"
		liveCommand(in.Subject, Array{"sync"})["remote_effect"] = "writes"
		liveCommand(in.Subject, Array{"get"})["must_not_run"] = "requires input"
		first := reviewBook("first", reviewStep("write", Object{"words": Array{"sync"}}, reviewCheck("execution")))
		prefix := reviewStep("prefix", Object{"words": Array{"list"}}, reviewCheck("response-correctness"))
		if excludedPrefix {
			prefix["call"] = Object{"words": Array{"get"}}
		}
		last := reviewCheck("error-message-quality")
		second := reviewBook("second", prefix, reviewStep("repeat", Object{"words": Array{"sync"}}, last), reviewStep("excluded", Object{"words": Array{"get"}}, last))
		first["modes"], second["modes"] = Array{"live", "replay"}, Array{"live", "replay"}
		l["runbooks"] = Array{first, second}
		p := mustLive(t, in)
		if len(p.Runbooks) != 2-boolInt(excludedPrefix) {
			t.Fatalf("prefix excluded=%v books=%v", excludedPrefix, p.Runbooks)
		}
		for _, ch := range p.Checks {
			if ch.Preimage["family"] == "exclusion" && ch.Preimage["dimension"] == "error-message-quality" {
				t.Fatal("gap from cut step")
			}
		}
		if !excludedPrefix && len(p.Exclusions[0].Runbooks) != 0 {
			t.Fatal("cut exclusion removed book")
		}
	}
}
func boolInt(v bool) int {
	if v {
		return 1
	}
	return 0
}

func TestOnceSharingNeverRekeysSyncRun(t *testing.T) {
	in := liveFixture(t, "case-184")
	l := obj(in.Subject["live"])
	c := liveCommand(in.Subject, Array{"sync"})
	c["remote_effect"], c["remote_safe"] = "writes", "once"
	stream := ProbeKey("byte_bound", nil, Array{"sync"}, 1)
	own := ProbeKey("sync", "run", Array{"sync"}, 1)
	b := liveBuilder{in: in, live: l, p: Plan{Checks: []Check{
		{Preimage: Object{"family": "byte_bound", "invocation": Object{"words": Array{"sync"}}}, Keys: []Object{stream}},
		{Preimage: Object{"family": "sync", "probe": "run"}, Keys: []Object{own}},
	}}}
	b.shareOnce()
	if !same(b.p.Checks[1].Keys[0], own) {
		t.Fatal("sync run acquired another probe's key")
	}
}
