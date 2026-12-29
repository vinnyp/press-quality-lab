package plan

import "github.com/vinnyp/press-quality-lab/internal/subject"

// CallWords returns the subject's full arguments, including offline settings.
func CallWords(key Object) Array {
	words := append(Array{}, arr(key["words"])...)
	return append(words, arr(key["offline_args"])...)
}

// CallMark is outside the identity preimage. LeftOut is fixed before discovery.
type CallMark struct {
	LeftOut  bool
	Unstated bool
	Reasons  []subject.CallStatement
}

func markCalls(s subject.File, calls []Object, help subject.HelpStatements, fileOnly bool) CallMark {
	mark := CallMark{}
	remote := false
	for _, key := range calls {
		if key["computation"] != nil {
			continue
		}
		r := subject.StatementByFile(s, CallWords(key))
		if !fileOnly {
			r = subject.StatementForCall(s, CallWords(key), help)
		}
		if r.Statement != subject.Local {
			mark.Reasons = append(mark.Reasons, r)
		}
		remote = remote || r.Statement == subject.Remote
		mark.Unstated = mark.Unstated || r.Statement == subject.Unstated
	}
	mark.LeftOut = remote && !mark.Unstated
	return mark
}

// MarkOfflineCalls fixes file-only marks; ApplyHelpStatements refines them later.
func MarkOfflineCalls(p *Plan) { markOffline(p, nil, true) }

// ApplyHelpStatements never changes a file-only exclusion.
func ApplyHelpStatements(p *Plan, help subject.HelpStatements) { markOffline(p, help, false) }

func markOffline(p *Plan, help subject.HelpStatements, fileOnly bool) {
	fixed := make([]bool, len(p.Checks))
	for i, ch := range p.Checks {
		fixed[i] = ch.Remote.LeftOut
	}
	for i := range p.Checks {
		ch := &p.Checks[i]
		if ch.Mode.IsLive() || ch.Preimage["probe"] == "discovery" || ch.Remote.LeftOut {
			continue
		}
		ch.Remote = markCalls(ch.Subject, ch.Keys, help, fileOnly)
	}
	for bi := range p.Runbooks {
		book := &p.Runbooks[bi]
		var s subject.File
		live := false
		for _, step := range book.Steps {
			for _, i := range step.Required {
				s = p.Checks[i].Subject
				live = p.Checks[i].Mode.IsLive()
				break
			}
			if s != nil {
				break
			}
		}
		if live || s == nil {
			continue
		}
		marks := make([]CallMark, len(book.Steps))
		stop := len(book.Steps)
		for i, step := range book.Steps {
			marks[i] = markCalls(s, []Object{step.Key}, help, fileOnly)
			if stop == len(book.Steps) && (marks[i].LeftOut || marks[i].Unstated) {
				stop = i
			}
		}
		suffix := CallMark{}
		for _, mark := range marks[stop:] {
			suffix.Unstated = suffix.Unstated || mark.Unstated
			suffix.LeftOut = suffix.LeftOut || mark.LeftOut
			suffix.Reasons = append(suffix.Reasons, mark.Reasons...)
		}
		suffix.LeftOut = suffix.LeftOut && !suffix.Unstated
		for i := range book.Steps {
			step := &book.Steps[i]
			mark := marks[i]
			if i >= stop {
				mark = suffix
			}
			if fileOnly || !step.Remote.LeftOut {
				step.Remote = mark
			}
			for _, index := range step.Required {
				if fileOnly || !fixed[index] {
					p.Checks[index].Remote = step.Remote
				}
			}
		}
	}
}

// LeftOutFault prevents the current judge from receiving an unsupported not_run.
// The mark remains on the planned check for the later judge migration.
func LeftOutFault(p Plan) error {
	for _, ch := range p.Checks {
		if !ch.Mode.IsLive() && ch.Remote.LeftOut {
			return &Fault{Rule: "QO8", Cause: "offline check " + ch.ID + " left out as remote; judge support is not yet available"}
		}
	}
	return nil
}
