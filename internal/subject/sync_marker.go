package subject

// EffectiveSyncMarker resolves QL52's marker, falling back to the sync
// command's QL14 declaration. Validation rejects conflicting declarations.
func EffectiveSyncMarker(live, sync File) File {
	if marker := obj(sync["end_marker"]); marker != nil {
		return marker
	}
	return obj(liveCommand(live, arr(sync["command"]))["end_marker"])
}
