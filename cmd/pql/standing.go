package main

import (
	"github.com/vinnyp/press-quality-lab/internal/grade"
	"github.com/vinnyp/press-quality-lab/internal/observe"
	"github.com/vinnyp/press-quality-lab/internal/standing"
	"github.com/vinnyp/press-quality-lab/internal/strictjson"
	"runtime/debug"
)

func binaryCommit() string {
	info, ok := debug.ReadBuildInfo()
	if !ok {
		return "unknown"
	}
	return standing.BinaryCommit(*info)
}

func prepareStandingWithList(target *standing.List) (func(grade.Host, observe.Controls) grade.Standing, error) {
	list, err := standing.Parse(selectedNamedList())
	if err != nil {
		return nil, err
	}
	if target != nil {
		*target = list
	}
	return func(h grade.Host, c observe.Controls) grade.Standing {
		status, refs := list.Match(h.Kind, h.OSVersion)
		promotions := make([]grade.PromotionRef, len(refs))
		for i, ref := range refs {
			promotions[i] = grade.PromotionRef(ref)
		}
		return grade.Standing{Standing: status, List: grade.ListIdentity(list.Identity()), BinaryCommit: h.BinaryCommit, Promotions: promotions, Cause: standing.GateCause(true, h.Kind, h.Arch, c)}
	}, nil
}

func baselineWithdrawal(list standing.List, doc strictjson.Object) []string {
	entries := map[string]standing.BaselineStanding{}
	for id, v := range standingObject(doc["standings"]) {
		e := standingObject(v)
		refs := []standing.PromotionRef{}
		for _, p := range standingArray(e["promotions"]) {
			r := standingObject(p)
			refs = append(refs, standing.PromotionRef{EvidenceSHA256: standingString(r["evidence_sha256"]), TestedCommit: standingString(r["tested_commit"]), Build: standingString(r["build"]), Arch: standingString(r["arch"])})
		}
		entries[id] = standing.BaselineStanding{Standing: standingString(e["standing"]), Promotions: refs}
	}
	return list.WithdrawalNote(entries)
}

func standingObject(v any) strictjson.Object {
	o, ok := v.(strictjson.Object)
	if !ok {
		return nil
	}
	return o
}
func standingArray(v any) strictjson.Array {
	a, ok := v.(strictjson.Array)
	if !ok {
		return nil
	}
	return a
}
func standingString(v any) string {
	s, ok := v.(string)
	if !ok {
		return ""
	}
	return s
}
