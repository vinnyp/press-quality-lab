package collect

import (
	"strings"
	"unicode/utf8"

	"github.com/vinnyp/press-quality-lab/internal/decide"
	"github.com/vinnyp/press-quality-lab/internal/observe"
	"github.com/vinnyp/press-quality-lab/internal/plan"
	"github.com/vinnyp/press-quality-lab/internal/rulebook"
	"github.com/vinnyp/press-quality-lab/internal/subject"
)

func walk(ch plan.Check, c observe.Controls, source observe.Source, scopes []rulebook.Scope) (*decide.Discovery, []plan.Object, error) {
	d := &decide.Discovery{Help: subject.HelpStatements{}}
	keys := []plan.Object{plan.DiscoveryKey(plan.Array{})}
	if ch.Mode.IsLive() {
		keys = []plan.Object{plan.ProbeKey("discovery", nil, plan.Array{"--help"}, 1)}
		// QO7 still walks help when only declared_count is unfilled.
		if decide.LiveDependency(ch) {
			return d, keys, nil
		}
	}
	binary := discoveryObject(ch.Subject["binary"])
	if !ch.Mode.IsLive() && !c.PrivateCopyUnchanged || binary["placeholder"] != nil {
		return d, keys, nil
	}
	d.Ran = true
	keys = nil

	// E-34 counts request words, independently of the host's argv backstop.
	type declaration struct {
		next    map[string]*declaration
		indexes []int
	}
	root := &declaration{}
	type node struct {
		parent   int
		refs     int
		name     string
		declared *declaration
		bytes    int
	}
	nodes := []node{{parent: -1, refs: 1, declared: root, bytes: len("--help") + 1}}
	free := []int{}
	// Pending entries and children own references. Recycle abandoned branches,
	// including their names, instead of accumulating every truncated frontier.
	release := func(index int) {
		for index >= 0 {
			nodes[index].refs--
			if nodes[index].refs != 0 {
				return
			}
			parent := nodes[index].parent
			nodes[index] = node{parent: -1}
			free = append(free, index)
			index = parent
		}
	}
	addNode := func(parent int, name string) int {
		var declared *declaration
		if nodes[parent].declared != nil {
			declared = nodes[parent].declared.next[name]
		}
		n := node{parent: parent, refs: 1, name: name, declared: declared, bytes: nodes[parent].bytes + len(name) + 1}
		nodes[parent].refs++
		if len(free) > 0 {
			index := free[len(free)-1]
			free = free[:len(free)-1]
			nodes[index] = n
			return index
		}
		nodes = append(nodes, n)
		return len(nodes) - 1
	}
	pending := []int{0}
	declared := discoveryArray(ch.Subject["commands"])
	d.DeclaredFound = make([]bool, len(declared))
	for i, v := range declared {
		words := discoveryArray(discoveryObject(v)["words"])
		if len(words) == 0 {
			d.DeclaredFound[i] = true
			continue
		}
		prefix := root
		for _, word := range words {
			name, ok := word.(string)
			if !ok {
				panic("QD2: declared word is not a string")
			}
			if prefix.next == nil {
				prefix.next = map[string]*declaration{}
			}
			if prefix.next[name] == nil {
				prefix.next[name] = &declaration{}
			}
			prefix = prefix.next[name]
		}
		prefix.indexes = append(prefix.indexes, i)
	}
	namesBytes, undeclaredBytes := 0, 0
	trimmed := false

	for len(pending) > 0 {
		current := pending[0]
		pending = pending[1:]
		words := plan.Array{}
		for i := current; nodes[i].parent >= 0; i = nodes[i].parent {
			words = append(words, nodes[i].name)
		}
		for i, j := 0, len(words)-1; i < j; i, j = i+1, j-1 {
			words[i], words[j] = words[j], words[i]
		}

		if len(words) > 64 {
			d.DepthBound = true
			break
		}
		if len(keys) == 4096 {
			d.RequestBound = true
			break
		}
		key := plan.DiscoveryKey(words)
		if ch.Mode.IsLive() {
			key = plan.ProbeKey("discovery", nil, append(append(plan.Array{}, words...), "--help"), 1)
		}
		// Discovery is exempt; call MayServe for uniformity with every other serve.
		if err := decide.MayServe(ch, key, scopes); err != nil {
			return nil, nil, err
		}
		run, err := source.Observe(map[string]any(key), observe.Spec{BudgetSeconds: 10, CheckID: ch.ID, Preimage: map[string]any(ch.Preimage)})
		if err != nil {
			return nil, nil, err
		}
		keys = append(keys, key)
		if !ch.Mode.IsLive() && (len(words) == 0 || nodes[current].declared != nil && len(nodes[current].declared.indexes) > 0) {
			d.Help[subject.HelpStatementKey(words)] = observe.StatementHelp(run)
		}
		retained := run
		// PR11's Darwin capture must hash while streaming if the record needs a help's sha256.
		retained.BytesDropped = !retained.CopyChanged
		retained.Stdout = nil
		retained.Stderr = nil
		retained.Details.Stdout.KeptBase64 = nil
		retained.Details.Stderr.KeptBase64 = nil
		retained.Details.Stdout.Head = ""
		retained.Details.Stderr.Head = ""
		d.Invocations = append(d.Invocations, observe.Invocation{Key: map[string]any(key), Run: retained})
		a, err := observe.OfflineAttribute(run)
		if ch.Mode.IsLive() {
			a, err = observe.Exited, nil
			if run.CopyChanged || run.HomeUnavailable {
				a = observe.CouldNotStart
			} else if run.Live == nil {
				return nil, nil, &plan.Fault{Rule: "QL8", Cause: "live discovery lacks final facts"}
			}
			if run.CopyChanged || run.HomeUnavailable || run.Live.CouldNotStart {
				a = observe.CouldNotStart
			} else if observe.LiveEngineEnded(run.End, run.Live.Timing) || run.End.Signal != 0 || run.End.SignalName != "" {
				a = observe.Crashed
			}
		}
		if err != nil {
			return nil, nil, err
		}
		if a == observe.Unconfined || a == observe.CouldNotStart {
			release(current)
			continue
		}
		children, heading := observe.HelpCommands(run)
		if a != observe.Exited || run.End.Code != 0 || run.StdoutSeen+run.StderrSeen == 0 || observe.HelpCut(run) {
			d.Unreadable = true
		}
		if len(words) == 0 && !heading {
			commands := discoveryArray(ch.Subject["commands"])
			for _, v := range commands {
				cmd := discoveryObject(v)
				w := discoveryArray(cmd["words"])
				if len(w) > 0 {
					d.Unreadable = true
				}
			}
		}

		next := make([]int, 0, min(len(children), 4096-len(keys)))
		for _, name := range children {
			size := nodes[current].bytes + len(name) + 1
			var child plan.Array
			if len(d.Names) < 512 && namesBytes+size <= 64<<10 {
				child = append(append(plan.Array{}, words...), name)
			}
			d.FoundCount++
			var indexes []int
			if prefix := nodes[current].declared; prefix != nil {
				if child := prefix.next[name]; child != nil {
					indexes = child.indexes
				}
			}
			ok := len(indexes) > 0
			if !ok {
				d.Undeclared = true
				d.UndeclaredCount++
				if !d.UndeclaredCut && len(d.UndeclaredNames) < 4096 && undeclaredBytes+size <= 1<<20 {
					d.UndeclaredNames = append(d.UndeclaredNames, append(append(plan.Array{}, words...), name))
					undeclaredBytes += size
				} else {
					d.UndeclaredCut = true
				}
			}
			for _, i := range indexes {
				d.DeclaredFound[i] = true
			}
			if strings.ContainsRune(name, 0) || !utf8.ValidString(name) || size > observe.HelpArgumentBytes {
				d.Unreadable = true
				continue
			}
			// The scorecard preview has both an entry and a byte bound.
			if len(d.Names) < 512 && namesBytes+size <= 64<<10 {
				d.Names = append(d.Names, child)
				namesBytes += size
			} else {
				d.FoundCut = true
			}
			if len(next) < 4096-len(keys) {
				if len(next)+len(pending) == 4096-len(keys) {
					trimmed = true
					release(pending[len(pending)-1])
					pending = pending[:len(pending)-1]
				}
				next = append(next, addNode(current, name))
			} else {
				trimmed = true
			}
		}
		pending = append(next, pending...)
		release(current)

	}
	d.RequestBound = !d.DepthBound && (d.RequestBound || trimmed || len(pending) > 0)
	for _, found := range d.DeclaredFound {
		d.Missing = d.Missing || !found
	}
	return d, keys, nil
}

func discoveryObject(v any) plan.Object {
	if o, ok := v.(plan.Object); ok {
		return o
	}
	return nil
}
func discoveryArray(v any) plan.Array {
	if a, ok := v.(plan.Array); ok {
		return a
	}
	return nil
}
