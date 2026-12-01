package observe

// PlantedFacts derives the two independently recorded read-proof signals.
func PlantedFacts(before, after FileFacts) Planted {
	return Planted{AtimeMoved: after.Access.After(before.Access), SameFile: before.Device == after.Device && before.Inode == after.Inode}
}
