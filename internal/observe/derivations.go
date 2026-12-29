package observe

// PlantedFacts derives the two independently recorded read-proof signals.
func PlantedFacts(before, after FileFacts) Planted {
	return Planted{AtimeMoved: after.Access.After(before.Access), SameFile: before.Device == after.Device && before.Inode == after.Inode}
}

// PlantedBytesUnchanged reads a complete comparison against the planted
// snapshot. Metadata-only changes retain the original content digest.
func PlantedBytesUnchanged(before HomeSnapshot, home HomeChanges, name string) bool {
	if before.Incomplete || before.Unreadable || home.Incomplete || home.Unreadable {
		return false
	}
	digest := ""
	for _, entry := range before.Entries {
		if entry.Path == name && entry.Kind == "file" && !entry.Unreadable {
			digest = entry.Digest
		}
	}
	if digest == "" {
		return false
	}
	for _, change := range home.Changes {
		if change.Path == name && (change.Kind != "file" || change.Change == "removed" || change.Digest == nil || *change.Digest != digest) {
			return false
		}
	}
	return true
}
