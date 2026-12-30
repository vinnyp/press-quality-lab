package throwaway

import (
	"os"
	"sort"
)

// CompareRefusalHomes retains witnessed changes and applies QH25 coverage
// requirements to creations and removals.
func CompareRefusalHomes(before, after HomeSnapshot) ([]HomeDelta, bool) {
	unreadable := before.Unreadable || after.Unreadable || before.Incomplete || after.Incomplete
	old := map[string]HomeEntry{}
	current := map[string]HomeEntry{}
	for _, e := range before.Entries {
		old[e.Path] = e
		unreadable = unreadable || e.Unreadable
	}
	for _, e := range after.Entries {
		current[e.Path] = e
		unreadable = unreadable || e.Unreadable
	}
	beforeUnreadable := before.Unreadable || before.Incomplete
	for _, e := range before.Entries {
		beforeUnreadable = beforeUnreadable || e.Unreadable
	}
	removalVisible := homeRemovalReader(after)
	var changes []HomeDelta
	for _, e := range after.Entries {
		b, exists := old[e.Path]
		if !exists && beforeUnreadable {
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
		if _, exists := current[e.Path]; !exists && !before.Incomplete && !after.Incomplete {
			if removalVisible(e.Path) {
				changes = append(changes, HomeDelta{e.Path, e.Kind, "removed", ""})
			} else {
				unreadable = true
			}
		}
	}
	sort.Slice(changes, func(i, j int) bool { return changes[i].Path < changes[j].Path })
	return changes, unreadable
}

// IsDirectory reports whether a home is still a directory and not a link to one.
func IsDirectory(home string) (bool, error) {
	info, err := os.Lstat(home)
	if err != nil {
		return false, err
	}
	return info.IsDir(), nil
}
