package throwaway

import (
	"os"
	"sort"
	"strings"
)

// CompareRefusalHomes retains changes whose names or kinds were observed even
// when another directory could not be inspected. Store-unchanged keeps its
// existing comparator.
func CompareRefusalHomes(before, after HomeSnapshot) ([]HomeDelta, bool) {
	old := map[string]HomeEntry{}
	current := map[string]HomeEntry{}
	for _, e := range before.Entries {
		old[e.Path] = e
	}
	for _, e := range after.Entries {
		current[e.Path] = e
	}
	oldAbsent := refusalAbsenceReader(before, old)
	newAbsent := refusalAbsenceReader(after, current)
	var changes []HomeDelta
	for _, e := range after.Entries {
		b, exists := old[e.Path]
		if !exists && !oldAbsent(e.Path) {
			continue
		}
		change := "modified"
		if !exists {
			change = "created"
		}
		if !exists || b.Kind != e.Kind || e.Kind == "file" && !b.Unreadable && !e.Unreadable && b.Digest != e.Digest {
			changes = append(changes, HomeDelta{e.Path, e.Kind, change, e.Digest})
		}
	}
	for _, e := range before.Entries {
		if _, exists := current[e.Path]; !exists && newAbsent(e.Path) {
			changes = append(changes, HomeDelta{e.Path, e.Kind, "removed", ""})
		}
	}
	sort.Slice(changes, func(i, j int) bool { return changes[i].Path < changes[j].Path })
	return changes, before.Unreadable || after.Unreadable || before.Incomplete || after.Incomplete
}

func refusalAbsenceReader(snapshot HomeSnapshot, entries map[string]HomeEntry) func(string) bool {
	if !snapshot.Incomplete {
		return func(string) bool { return true }
	}
	listed := map[string]bool{}
	unknown := map[string]bool{}
	for _, dir := range snapshot.ListedDirectories {
		listed[dir] = true
	}
	for _, p := range snapshot.MissingMetadata {
		unknown[p] = true
	}
	return func(name string) bool {
		parent := ""
		parts := strings.Split(name, "/")
		for i, part := range parts {
			prefix := part
			if parent != "" {
				prefix = parent + "/" + part
			}
			entry, exists := entries[prefix]
			if !exists {
				return listed[parent] && !unknown[prefix]
			}
			if entry.Kind != "directory" && i < len(parts)-1 {
				return true
			}
			parent = prefix
		}
		return false
	}
}

// IsDirectory reports whether a home is still a directory and not a link to one.
func IsDirectory(home string) (bool, error) {
	info, err := os.Lstat(home)
	if err != nil {
		return false, err
	}
	return info.IsDir(), nil
}
