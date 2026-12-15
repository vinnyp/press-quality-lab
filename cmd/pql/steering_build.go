package main

import "runtime/debug"

func steeringBuild() string {
	info, ok := debug.ReadBuildInfo()
	if !ok {
		return "unknown"
	}
	return steeringBuildRevision(*info)
}

func steeringBuildRevision(info debug.BuildInfo) string {
	revision, dirty := "", false
	for _, setting := range info.Settings {
		switch setting.Key {
		case "vcs.revision":
			revision = setting.Value
		case "vcs.modified":
			dirty = setting.Value == "true"
		}
	}
	// Steering collection 1.0 json-shapes.md §22 specifies unknown without vcs.revision.
	if revision == "" {
		return "unknown"
	}
	if dirty {
		revision += "+dirty"
	}
	return revision
}
