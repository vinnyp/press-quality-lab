package main

import (
	"github.com/vinnyp/press-quality-lab/internal/grade"
	"github.com/vinnyp/press-quality-lab/internal/observe"
	"github.com/vinnyp/press-quality-lab/internal/standing"
	"runtime/debug"
)

func binaryCommit() string {
	info, ok := debug.ReadBuildInfo()
	if !ok {
		return "unknown"
	}
	return standing.BinaryCommit(*info)
}

func prepareStanding() (func(grade.Host, observe.Controls) grade.Standing, error) {
	list, err := standing.Parse(selectedNamedList())
	if err != nil {
		return nil, err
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
