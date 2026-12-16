package main

import (
	"runtime/debug"
	"testing"
)

func TestSteeringBuildRevision(t *testing.T) {
	const revision = "0123456789abcdef0123456789abcdef01234567"
	for _, row := range []struct{ name, modified, want string }{
		{"clean", "false", revision},
		{"dirty", "true", revision + "+dirty"},
	} {
		t.Run(row.name, func(t *testing.T) {
			info := debug.BuildInfo{Settings: []debug.BuildSetting{{Key: "vcs.revision", Value: revision}, {Key: "vcs.modified", Value: row.modified}}}
			if got := steeringBuildRevision(info); got != row.want {
				t.Fatalf("pql_build = %q; want %q", got, row.want)
			}
		})
	}
}
