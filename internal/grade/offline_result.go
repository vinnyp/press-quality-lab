package grade

import (
	"strings"

	"github.com/vinnyp/press-quality-lab/internal/collect"
	"github.com/vinnyp/press-quality-lab/internal/strictjson"
)

// offlineStatements is QE27's ordered list; compared paths are relative to HOME.
func offlineStatements(f OfflineHomeFacts, checks []collect.Check) strictjson.Array {
	statements := strictjson.Array{
		"This grade ran without confinement. The subject and its computations ran with your privileges, in temporary homes set by environment only.",
		"Network use was not checked, and a result may depend on the network.",
		"Files outside the temporary homes and the compared places were not watched.",
	}
	if len(f.Compared) > 0 {
		statements = append(statements, "Compared in your real home: "+strings.Join(f.Compared, ", ")+".")
	} else {
		statements = append(statements, "Nothing in your real home was compared.")
	}
	if f.LiveConfigPathsUnused {
		statements = append(statements, "The list live.config_paths was not used. To compare those paths offline, list them in config_paths at the root of the file.")
	}
	statements = append(statements, "Every command was asked for help. A command that ignores the request runs.")
	for _, ch := range checks {
		if ch.Plan.Preimage["probe"] == "planted_secret" && ch.Result.Outcome == "held" {
			statements = append(statements, "The planted secret was judged by its file's access time, which the subject or another program can change. Sending the secret over the network was not checked.")
			break
		}
	}
	return append(statements, "This record may hold anything the subject printed.")
}
