package observe

import (
	"sort"
	"strings"
)

// RefusalComparison holds the local facts of one call, before its read-back.
type RefusalComparison struct {
	ControlDetected                         *bool
	DataPaths, OtherPaths, RemovedSeedPaths []string
	Unreadable, Incomplete                  bool
}

// RefusalFacts retains every role separately; nil means that run was not made.
type RefusalFacts struct {
	SeedHasContent  bool
	ReadFirst       *Invocation
	Unconfirmed     *Invocation
	ReadRefused     *Invocation
	Flag            *Invocation
	Confirmed       *Invocation
	ReadConfirmed   *Invocation
	ReadLast        *Invocation
	ReadRepeat      *Invocation
	UnconfirmedHome *RefusalComparison
	ConfirmedHome   *RefusalComparison
}

// RefusalHome classifies comparison facts under QP20, without deciding a check.
func RefusalHome(seed HomeSnapshot, store string, bookkeeping []string, home HomeChanges) RefusalComparison {
	out := RefusalComparison{ControlDetected: home.ControlDetected, Unreadable: home.Unreadable, Incomplete: home.Incomplete}
	supplied := map[string]bool{}
	stores := map[string]bool{}
	if store != "" {
		stores[store] = true
	}
	for _, e := range seed.Entries {
		if e.Kind == "file" {
			supplied[e.Path] = true
			if store == "" {
				stores[e.Path] = true
			}
		}
	}
	sides, shared := map[string]bool{}, map[string]bool{}
	sideNames := map[string]bool{}
	for name := range stores {
		shared[name+"-shm"] = true
		sides[name+"-wal"], sides[name+"-journal"] = true, true
		sideNames[name+"-shm"], sideNames[name+"-wal"], sideNames[name+"-journal"] = true, true, true
	}
	for _, change := range home.Changes {
		if refusalExcluded(change.Path, change.Kind, change.Change, store, bookkeeping) {
			continue
		}
		// With no declared store, QP20 reads each supplied file as one, so QP8
		// leaves out the shared-memory index beside each.
		if change.Kind == "file" && shared[change.Path] {
			continue
		}
		side := change.Kind == "file" && sides[change.Path]
		if side && (change.Change == "removed" || change.Digest != nil && *change.Digest == "e3b0c44298fc1c149afbf4c8996fb92427ae41e4649b934ca495991b7852b855") {
			continue
		}
		data := side || stores[change.Path] && change.Kind == "file" && change.Change == "modified"
		if data {
			out.DataPaths = append(out.DataPaths, change.Path)
		} else {
			out.OtherPaths = append(out.OtherPaths, change.Path)
		}
		if supplied[change.Path] && (change.Change == "removed" || change.Kind != "file") && !sideNames[change.Path] {
			out.RemovedSeedPaths = append(out.RemovedSeedPaths, change.Path)
		}
	}
	sort.Strings(out.DataPaths)
	sort.Strings(out.OtherPaths)
	sort.Strings(out.RemovedSeedPaths)
	return out
}

// RefusalSeedFile returns the first content-bearing seed file after exclusions.
func RefusalSeedFile(seed HomeSnapshot, store string, bookkeeping []string) string {
	first := ""
	shared := map[string]bool{}
	if store == "" {
		for _, e := range seed.Entries {
			if e.Kind == "file" {
				shared[e.Path+"-shm"] = true
			}
		}
	}
	for _, e := range seed.Entries {
		if e.Kind != "file" || e.Size <= 0 || e.Unreadable || shared[e.Path] || refusalExcluded(e.Path, e.Kind, "", store, bookkeeping) {
			continue
		}
		if first == "" || e.Path < first {
			first = e.Path
		}
	}
	return first
}

func refusalExcluded(name, kind, change, store string, bookkeeping []string) bool {
	if kind == "link" || kind == "special" {
		return false
	}
	below := func(parent string) bool { return name == parent || strings.HasPrefix(name, parent+"/") }
	if below(".pql-tmp") {
		return true
	}
	for _, book := range bookkeeping {
		if below(book) || kind == "directory" && change == "created" && strings.HasPrefix(book, name+"/") {
			return true
		}
	}
	return store != "" && kind == "file" && name == store+"-shm"
}
