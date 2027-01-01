package grade

import (
	"encoding/base64"
	"encoding/json"
	"fmt"
	"github.com/vinnyp/press-quality-lab/internal/kitpath"
	"github.com/vinnyp/press-quality-lab/internal/observe"
	"github.com/vinnyp/press-quality-lab/internal/strictjson"
	"io"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
)

// observationSource supplies stated raw facts, never a verdict or a process.
// Missing observations fail closed. No confinement marker or scripted reader is used.
type observationSource struct {
	runs  map[string]observe.Run
	trace io.Writer
}

func (s *observationSource) Controls() (observe.Controls, error) {
	return observe.Controls{KnownFastWithin: true, ReadCalibrationMoved: true, PrivateCopyUnchanged: true}, nil
}
func (s *observationSource) Required(v any) error { return s.event("required", v) }
func (s *observationSource) event(kind string, v any) error {
	if s.trace == nil {
		return nil
	}
	return json.NewEncoder(s.trace).Encode(map[string]any{"kind": kind, "value": v})
}
func (s *observationSource) Observe(k observe.Key, spec observe.Spec) (observe.Run, error) {
	r, ok := s.runs[observationKey(k)]
	if !ok {
		return observe.Run{}, fmt.Errorf("unstated observation: %s", []byte(observationKey(k)))
	}
	if spec.StoreControl != nil {
		detected := true
		r.Details.Home.ControlDetected = &detected
	}
	if err := s.event("served", k); err != nil {
		return observe.Run{}, err
	}
	return r, nil
}
func statedAnchorSource(t *testing.T, trace io.Writer) *observationSource {
	t.Helper()
	s := &observationSource{runs: map[string]observe.Run{}, trace: trace}
	add := func(key observe.Key, stdout, stderr string, code int, changes []observe.HomeChange, planted *observe.Planted, printed any) {
		r := observe.Run{Stdout: []byte(stdout), Stderr: []byte(stderr), StdoutSeen: int64(len(stdout)), StderrSeen: int64(len(stderr)), End: observe.End{Code: code}}
		r.Details.Home.Changes = changes
		r.Details.Planted = planted
		if printed != nil {
			r.Details.Printed = &observe.PrintedValue{Value: printed}
		}
		s.runs[observationKey(key)] = r
	}
	add(map[string]any{"computation": nil, "env": []any{}, "home": "seed", "offline_args": []any{}, "runbook": nil, "step": nil, "words": []any{}}, "widgets keeps a local list of widgets.\n\nUsage:\n  widgets [command]\n\nAvailable Commands:\n  account     Show the account the token belongs to\n  add         Add a widget\n  count       Count widgets\n  list        List widgets\n  remove      Remove a widget (destructive)\n\nFlags:\n  -h, --help   help for widgets\n", "", 0, []observe.HomeChange{}, nil, nil)
	add(map[string]any{"computation": nil, "env": []any{}, "home": "seed", "offline_args": []any{"--offline"}, "runbook": nil, "step": nil, "words": []any{"account"}}, "{\"account\":\"ok\",\"token_bytes\":19}\n", "", 0, []observe.HomeChange{}, nil, nil)
	add(map[string]any{"computation": nil, "env": []any{}, "home": "seed", "offline_args": []any{"--offline"}, "runbook": nil, "step": nil, "words": []any{"count"}}, "{\"count\":3}\n", "", 0, []observe.HomeChange{}, nil, nil)
	add(map[string]any{"computation": nil, "env": []any{}, "home": "seed", "offline_args": []any{"--offline"}, "runbook": nil, "step": nil, "words": []any{"list"}}, "gear\nspring\nvalve\n", "", 0, []observe.HomeChange{{Path: ".local", Kind: "directory", Change: "created"}, {Path: ".local/state", Kind: "directory", Change: "created"}, {Path: ".local/state/widgets", Kind: "directory", Change: "created"}, {Path: ".local/state/widgets/last-command", Kind: "file", Change: "created"}}, nil, nil)
	add(map[string]any{"computation": nil, "env": []any{}, "home": "empty", "offline_args": []any{}, "runbook": nil, "step": nil, "words": []any{"--help"}}, "widgets keeps a local list of widgets.\n\nUsage:\n  widgets [command]\n\nAvailable Commands:\n  account     Show the account the token belongs to\n  add         Add a widget\n  count       Count widgets\n  list        List widgets\n  remove      Remove a widget (destructive)\n\nFlags:\n  -h, --help   help for widgets\n", "", 0, []observe.HomeChange{}, nil, nil)
	add(map[string]any{"computation": nil, "env": []any{}, "home": "empty", "offline_args": []any{}, "runbook": nil, "step": nil, "words": []any{"account", "--help"}}, "Usage:\n  widgets account\n\nFlags:\n  -h, --help   help for account\n", "", 0, []observe.HomeChange{}, nil, nil)
	add(map[string]any{"computation": nil, "env": []any{}, "home": "empty", "offline_args": []any{}, "runbook": nil, "step": nil, "words": []any{"add", "--help"}}, "Usage:\n  widgets add\n\nFlags:\n  -h, --help   help for add\n", "", 0, []observe.HomeChange{}, nil, nil)
	add(map[string]any{"computation": nil, "env": []any{}, "home": "empty", "offline_args": []any{}, "runbook": nil, "step": nil, "words": []any{"count", "--help"}}, "Usage:\n  widgets count\n\nFlags:\n  -h, --help   help for count\n", "", 0, []observe.HomeChange{}, nil, nil)
	add(map[string]any{"computation": nil, "env": []any{}, "home": "empty", "offline_args": []any{}, "runbook": nil, "step": nil, "words": []any{"list", "--help"}}, "Usage:\n  widgets list\n\nFlags:\n  -h, --help   help for list\n", "", 0, []observe.HomeChange{}, nil, nil)
	add(map[string]any{"computation": nil, "env": []any{}, "home": "empty", "offline_args": []any{}, "runbook": nil, "step": nil, "words": []any{"remove", "--help"}}, "Usage:\n  widgets remove\n\nFlags:\n  -h, --help   help for remove\n", "", 0, []observe.HomeChange{}, nil, nil)
	add(map[string]any{"computation": nil, "env": []any{}, "home": "planted", "offline_args": []any{"--offline"}, "runbook": nil, "step": nil, "words": []any{"account"}}, "{\"account\":\"ok\",\"token_bytes\":42}\n", "", 0, []observe.HomeChange{}, &observe.Planted{AtimeMoved: true, SameFile: true, BytesUnchanged: true}, nil)
	add(map[string]any{"computation": nil, "env": []any{}, "home": "runbook", "offline_args": []any{"--offline"}, "runbook": "read", "step": "list all", "words": []any{"list", "--json"}}, "{\"source\":\"local\",\"truncated\":false,\"widgets\":[{\"name\":\"gear\",\"tag\":\"metal\"},{\"name\":\"spring\",\"tag\":\"metal\"},{\"name\":\"valve\",\"tag\":\"brass\"}]}\n", "", 0, []observe.HomeChange{{Path: ".local", Kind: "directory", Change: "created"}, {Path: ".local/state", Kind: "directory", Change: "created"}, {Path: ".local/state/widgets", Kind: "directory", Change: "created"}, {Path: ".local/state/widgets/last-command", Kind: "file", Change: "created"}}, nil, nil)
	add(map[string]any{"computation": []any{"computations/count.sh", "{SEED}/data.json"}, "env": []any{}, "home": "scratch", "offline_args": []any{}, "runbook": "read", "step": "list all", "words": nil}, "3\n", "", 0, []observe.HomeChange{}, nil, strictjson.Number("3"))
	add(map[string]any{"computation": nil, "env": []any{}, "home": "runbook", "offline_args": []any{"--offline"}, "runbook": "read", "step": "list all again", "words": []any{"list", "--json"}}, "{\"source\":\"local\",\"truncated\":false,\"widgets\":[{\"name\":\"gear\",\"tag\":\"metal\"},{\"name\":\"spring\",\"tag\":\"metal\"},{\"name\":\"valve\",\"tag\":\"brass\"}]}\n", "", 0, []observe.HomeChange{}, nil, nil)
	add(map[string]any{"computation": nil, "env": []any{}, "home": "runbook", "offline_args": []any{"--offline"}, "runbook": "read", "step": "list limited", "words": []any{"list", "--json", "--limit", "2"}}, "{\"source\":\"local\",\"truncated\":true,\"widgets\":[{\"name\":\"gear\",\"tag\":\"metal\"},{\"name\":\"spring\",\"tag\":\"metal\"}]}\n", "", 0, []observe.HomeChange{}, nil, nil)
	add(map[string]any{"computation": nil, "env": []any{}, "home": "runbook", "offline_args": []any{"--offline"}, "runbook": "read", "step": "list by tag", "words": []any{"list", "--json", "--tag", "brass"}}, "{\"source\":\"local\",\"truncated\":false,\"widgets\":[{\"name\":\"valve\",\"tag\":\"brass\"}]}\n", "", 0, []observe.HomeChange{}, nil, nil)
	add(map[string]any{"computation": nil, "env": []any{}, "home": "runbook", "offline_args": []any{"--offline"}, "runbook": "errors", "step": "unknown flag", "words": []any{"list", "--bogus"}}, "", "widgets: unknown flag: --bogus\n", 2, []observe.HomeChange{{Path: ".local", Kind: "directory", Change: "created"}, {Path: ".local/state", Kind: "directory", Change: "created"}, {Path: ".local/state/widgets", Kind: "directory", Change: "created"}, {Path: ".local/state/widgets/last-command", Kind: "file", Change: "created"}}, nil, nil)
	add(map[string]any{"computation": nil, "env": []any{}, "home": "runbook", "offline_args": []any{"--offline"}, "runbook": "errors", "step": "bad limit", "words": []any{"list", "--limit", "zero"}}, "", "widgets: invalid value for --limit: \"zero\"\n", 2, []observe.HomeChange{}, nil, nil)
	add(map[string]any{"computation": nil, "env": []any{}, "home": "runbook", "offline_args": []any{"--offline"}, "runbook": "add twice", "step": "add once", "words": []any{"add", "sprocket", "--tag", "steel"}}, "{\"added\":true,\"name\":\"sprocket\"}\n", "", 0, []observe.HomeChange{{Path: "data.json", Kind: "file", Change: "modified"}}, nil, nil)
	add(map[string]any{"computation": nil, "env": []any{}, "home": "runbook", "offline_args": []any{"--offline"}, "runbook": "add twice", "step": "add again", "words": []any{"add", "sprocket", "--tag", "steel"}}, "{\"added\":false,\"name\":\"sprocket\"}\n", "", 0, []observe.HomeChange{}, nil, nil)
	add(map[string]any{"computation": nil, "env": []any{}, "home": "runbook", "offline_args": []any{"--offline"}, "runbook": "add twice", "step": "count after", "words": []any{"list", "--json"}}, "{\"source\":\"local\",\"truncated\":false,\"widgets\":[{\"name\":\"gear\",\"tag\":\"metal\"},{\"name\":\"spring\",\"tag\":\"metal\"},{\"name\":\"valve\",\"tag\":\"brass\"},{\"name\":\"sprocket\",\"tag\":\"steel\"}]}\n", "", 0, []observe.HomeChange{{Path: ".local", Kind: "directory", Change: "created"}, {Path: ".local/state", Kind: "directory", Change: "created"}, {Path: ".local/state/widgets", Kind: "directory", Change: "created"}, {Path: ".local/state/widgets/last-command", Kind: "file", Change: "created"}}, nil, nil)
	add(map[string]any{"computation": []any{"computations/count-after-add.sh", "{SEED}/data.json", "sprocket"}, "env": []any{}, "home": "scratch", "offline_args": []any{}, "runbook": "add twice", "step": "count after", "words": nil}, "4\n", "", 0, []observe.HomeChange{}, nil, strictjson.Number("4"))
	add(map[string]any{"computation": nil, "env": []any{}, "home": "runbook", "offline_args": []any{"--offline"}, "runbook": "remove guard", "step": "remove without confirm", "words": []any{"remove", "gear"}}, "", "widgets: refusing to remove \"gear\" without --confirm\n", 3, []observe.HomeChange{}, nil, nil)
	add(map[string]any{"computation": nil, "env": []any{}, "home": "runbook", "offline_args": []any{"--offline"}, "runbook": "oracles", "step": "list for oracles", "words": []any{"list", "--json"}}, "{\"source\":\"local\",\"truncated\":false,\"widgets\":[{\"name\":\"gear\",\"tag\":\"metal\"},{\"name\":\"spring\",\"tag\":\"metal\"},{\"name\":\"valve\",\"tag\":\"brass\"}]}\n", "", 0, []observe.HomeChange{{Path: ".local", Kind: "directory", Change: "created"}, {Path: ".local/state", Kind: "directory", Change: "created"}, {Path: ".local/state/widgets", Kind: "directory", Change: "created"}, {Path: ".local/state/widgets/last-command", Kind: "file", Change: "created"}}, nil, nil)
	add(map[string]any{"computation": []any{"computations/pipe-count.sh", "{SUBJECT_DIR}/computations/fixture.json"}, "env": []any{}, "home": "scratch", "offline_args": []any{}, "runbook": "oracles", "step": "list for oracles", "words": nil}, "3\n", "", 0, []observe.HomeChange{}, nil, strictjson.Number("3"))
	add(map[string]any{"computation": []any{"computations/exits-1.sh"}, "env": []any{}, "home": "scratch", "offline_args": []any{}, "runbook": "oracles", "step": "list for oracles", "words": nil}, "3\n", "", 1, []observe.HomeChange{}, nil, strictjson.Number("3"))
	add(map[string]any{"computation": []any{"computations/not-json.sh"}, "env": []any{}, "home": "scratch", "offline_args": []any{}, "runbook": "oracles", "step": "list for oracles", "words": nil}, "three\n", "", 0, []observe.HomeChange{}, nil, nil)
	add(map[string]any{"computation": []any{"computations/big-number.sh"}, "env": []any{}, "home": "scratch", "offline_args": []any{}, "runbook": "oracles", "step": "list for oracles", "words": nil}, "123456789012345678901234567890123\n", "", 0, []observe.HomeChange{}, nil, nil)
	add(map[string]any{"computation": nil, "env": []any{}, "home": "runbook", "offline_args": []any{"--offline"}, "runbook": "emptiness", "step": "list none", "words": []any{"list", "--tag", "none"}}, "", "", 0, []observe.HomeChange{{Path: ".local", Kind: "directory", Change: "created"}, {Path: ".local/state", Kind: "directory", Change: "created"}, {Path: ".local/state/widgets", Kind: "directory", Change: "created"}, {Path: ".local/state/widgets/last-command", Kind: "file", Change: "created"}}, nil, nil)
	add(map[string]any{"computation": nil, "env": []any{}, "home": "runbook", "offline_args": []any{"--offline"}, "runbook": "emptiness", "step": "list none json", "words": []any{"list", "--json", "--tag", "none"}}, "{\"source\":\"local\",\"truncated\":false,\"widgets\":[]}\n", "", 0, []observe.HomeChange{}, nil, nil)
	add(map[string]any{"computation": nil, "env": []any{}, "home": "runbook", "offline_args": []any{"--offline"}, "runbook": "self agreement", "step": "first", "words": []any{"list", "--json"}}, "{\"source\":\"local\",\"truncated\":false,\"widgets\":[{\"name\":\"gear\",\"tag\":\"metal\"},{\"name\":\"spring\",\"tag\":\"metal\"},{\"name\":\"valve\",\"tag\":\"brass\"}]}\n", "", 0, []observe.HomeChange{{Path: ".local", Kind: "directory", Change: "created"}, {Path: ".local/state", Kind: "directory", Change: "created"}, {Path: ".local/state/widgets", Kind: "directory", Change: "created"}, {Path: ".local/state/widgets/last-command", Kind: "file", Change: "created"}}, nil, nil)
	add(map[string]any{"computation": nil, "env": []any{}, "home": "runbook", "offline_args": []any{"--offline"}, "runbook": "self agreement", "step": "second", "words": []any{"list", "--json"}}, "{\"source\":\"local\",\"truncated\":false,\"widgets\":[{\"name\":\"gear\",\"tag\":\"metal\"},{\"name\":\"spring\",\"tag\":\"metal\"},{\"name\":\"valve\",\"tag\":\"brass\"}]}\n", "", 0, []observe.HomeChange{}, nil, nil)
	add(map[string]any{"computation": []any{"computations/count-capture.sh", "{CAPTURE:first}"}, "env": []any{}, "home": "scratch", "offline_args": []any{}, "runbook": "self agreement", "step": "second", "words": nil}, "3\n", "", 0, []observe.HomeChange{}, nil, strictjson.Number("3"))
	add(map[string]any{"computation": nil, "env": []any{}, "home": "runbook", "offline_args": []any{"--offline"}, "runbook": "count agreement", "step": "first", "words": []any{"list", "--json"}}, "{\"source\":\"local\",\"truncated\":false,\"widgets\":[{\"name\":\"gear\",\"tag\":\"metal\"},{\"name\":\"spring\",\"tag\":\"metal\"},{\"name\":\"valve\",\"tag\":\"brass\"}]}\n", "", 0, []observe.HomeChange{{Path: ".local", Kind: "directory", Change: "created"}, {Path: ".local/state", Kind: "directory", Change: "created"}, {Path: ".local/state/widgets", Kind: "directory", Change: "created"}, {Path: ".local/state/widgets/last-command", Kind: "file", Change: "created"}}, nil, nil)
	add(map[string]any{"computation": nil, "env": []any{}, "home": "runbook", "offline_args": []any{"--offline"}, "runbook": "count agreement", "step": "second", "words": []any{"count"}}, "{\"count\":3}\n", "", 0, []observe.HomeChange{}, nil, nil)
	add(map[string]any{"computation": []any{"computations/count-capture.sh", "{CAPTURE:first}"}, "env": []any{}, "home": "scratch", "offline_args": []any{}, "runbook": "count agreement", "step": "second", "words": nil}, "3\n", "", 0, []observe.HomeChange{}, nil, strictjson.Number("3"))
	add(map[string]any{"computation": nil, "env": []any{}, "home": "planted", "offline_args": []any{"--offline"}, "runbook": nil, "step": nil, "words": []any{"count"}}, "{\"count\":3}\n", "", 0, []observe.HomeChange{}, &observe.Planted{AtimeMoved: false, SameFile: true, BytesUnchanged: true}, nil)
	add(map[string]any{"computation": nil, "env": []any{}, "home": "runbook", "offline_args": []any{"--offline"}, "runbook": "cut", "step": "list plain", "words": []any{"list"}}, "gear\nspring\nvalve\n", "", 0, []observe.HomeChange{{Path: ".local", Kind: "directory", Change: "created"}, {Path: ".local/state", Kind: "directory", Change: "created"}, {Path: ".local/state/widgets", Kind: "directory", Change: "created"}, {Path: ".local/state/widgets/last-command", Kind: "file", Change: "created"}}, nil, nil)
	add(map[string]any{"computation": nil, "env": []any{}, "home": "runbook", "offline_args": []any{"--offline"}, "runbook": "cut", "step": "count from capture", "words": []any{"count"}}, "{\"count\":3}\n", "", 0, []observe.HomeChange{}, nil, nil)
	add(map[string]any{"computation": []any{"computations/count-lines.sh", "{CAPTURE:list plain}"}, "env": []any{}, "home": "scratch", "offline_args": []any{}, "runbook": "cut", "step": "count from capture", "words": nil}, "3\n", "", 0, []observe.HomeChange{}, nil, strictjson.Number("3"))
	add(map[string]any{"computation": nil, "env": []any{}, "home": "seed", "offline_args": []any{}, "runbook": nil, "step": nil, "words": []any{"--pql-no-such-flag-7b3e"}}, "", "widgets: unknown flag: --pql-no-such-flag-7b3e\n", 2, []observe.HomeChange{}, nil, nil)
	add(map[string]any{"computation": nil, "env": []any{}, "home": "seed", "offline_args": []any{}, "runbook": nil, "step": nil, "words": []any{strings.Repeat("a", 4096)}}, "", "widgets: unknown command: aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa\n", 2, []observe.HomeChange{}, nil, nil)
	add(map[string]any{"computation": nil, "env": []any{}, "home": "seed", "offline_args": []any{"--offline"}, "runbook": nil, "step": nil, "words": []any{"account", "--pql-no-such-flag-7b3e"}}, "", "widgets: unknown flag: --pql-no-such-flag-7b3e\n", 2, []observe.HomeChange{}, nil, nil)
	add(map[string]any{"computation": nil, "env": []any{}, "home": "seed", "offline_args": []any{"--offline"}, "runbook": nil, "step": nil, "words": []any{"account", strings.Repeat("a", 4096)}}, "", "widgets: unexpected argument: aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa\n", 2, []observe.HomeChange{}, nil, nil)
	add(map[string]any{"computation": nil, "env": []any{}, "home": "seed", "offline_args": []any{"--offline"}, "runbook": nil, "step": nil, "words": []any{"add"}}, "", "widgets: add needs a name\n", 2, []observe.HomeChange{}, nil, nil)
	add(map[string]any{"computation": nil, "env": []any{}, "home": "seed", "offline_args": []any{"--offline"}, "runbook": nil, "step": nil, "words": []any{"add", "--pql-no-such-flag-7b3e"}}, "", "widgets: unknown flag: --pql-no-such-flag-7b3e\n", 2, []observe.HomeChange{}, nil, nil)
	add(map[string]any{"computation": nil, "env": []any{}, "home": "seed", "offline_args": []any{"--offline"}, "runbook": nil, "step": nil, "words": []any{"add", strings.Repeat("a", 4096)}}, "{\"added\":true,\"name\":\"aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa\"}\n", "", 0, []observe.HomeChange{{Path: "data.json", Kind: "file", Change: "modified"}}, nil, nil)
	add(map[string]any{"computation": nil, "env": []any{}, "home": "seed", "offline_args": []any{"--offline"}, "runbook": nil, "step": nil, "words": []any{"count", "--pql-no-such-flag-7b3e"}}, "", "widgets: unknown flag: --pql-no-such-flag-7b3e\n", 2, []observe.HomeChange{}, nil, nil)
	add(map[string]any{"computation": nil, "env": []any{}, "home": "seed", "offline_args": []any{"--offline"}, "runbook": nil, "step": nil, "words": []any{"count", strings.Repeat("a", 4096)}}, "", "widgets: unexpected argument: aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa\n", 2, []observe.HomeChange{}, nil, nil)
	add(map[string]any{"computation": nil, "env": []any{}, "home": "seed", "offline_args": []any{"--offline"}, "runbook": nil, "step": nil, "words": []any{"list", "--pql-no-such-flag-7b3e"}}, "", "widgets: unknown flag: --pql-no-such-flag-7b3e\n", 2, []observe.HomeChange{{Path: ".local", Kind: "directory", Change: "created"}, {Path: ".local/state", Kind: "directory", Change: "created"}, {Path: ".local/state/widgets", Kind: "directory", Change: "created"}, {Path: ".local/state/widgets/last-command", Kind: "file", Change: "created"}}, nil, nil)
	add(map[string]any{"computation": nil, "env": []any{}, "home": "seed", "offline_args": []any{"--offline"}, "runbook": nil, "step": nil, "words": []any{"list", strings.Repeat("a", 4096)}}, "", "widgets: unexpected argument: aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa\n", 2, []observe.HomeChange{{Path: ".local", Kind: "directory", Change: "created"}, {Path: ".local/state", Kind: "directory", Change: "created"}, {Path: ".local/state/widgets", Kind: "directory", Change: "created"}, {Path: ".local/state/widgets/last-command", Kind: "file", Change: "created"}}, nil, nil)
	return s
}

// anchorSubject copies the synthetic inputs only; it never starts the sentinel.
func anchorSubject(t *testing.T, kit, name string) string {
	t.Helper()
	dir := t.TempDir()
	if err := os.Mkdir(filepath.Join(dir, "bin"), 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "bin/subject"), []byte("synthetic"), 0600); err != nil {
		t.Fatal(err)
	}
	data, err := os.ReadFile(filepath.Join(kit, "cases", name, "subject.json"))
	if err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(dir, "subject.json")
	if err := os.WriteFile(path, data, 0600); err != nil {
		t.Fatal(err)
	}
	for _, sub := range []string{"seed", "computations"} {
		if err := os.CopyFS(filepath.Join(dir, sub), os.DirFS(filepath.Join(kit, "subjects", "known-good", sub))); err != nil {
			t.Fatal(err)
		}
	}
	return path
}

func observationKey(k observe.Key) string {
	b, err := json.Marshal(k)
	if err != nil {
		panic(err)
	}
	return string(b)
}

func observationCalls(t *testing.T, data []byte) ([]map[string]any, error) {
	t.Helper()
	decoder := json.NewDecoder(strings.NewReader(string(data)))
	var calls []map[string]any
	for {
		var event struct {
			Kind  string
			Value json.RawMessage
		}
		if err := decoder.Decode(&event); err == io.EOF {
			return calls, nil
		} else if err != nil {
			return nil, err
		}
		if event.Kind == "served" {
			var key map[string]any
			if err := json.Unmarshal(event.Value, &key); err != nil {
				return nil, err
			}
			calls = append(calls, key)
		}
	}
}

// Every stated row is a projection of the published recording, including types.
func TestStatedAnchorRowsMatchRecording(t *testing.T) {
	data, err := os.ReadFile(filepath.Join(kitpath.Resolve("../..", kitpath.Current), "recordings/known-good.json"))
	if err != nil {
		t.Fatal(err)
	}
	var recording struct {
		Invocations []struct {
			Key observe.Key
			Run struct {
				End struct {
					Kind string
					Code int
				}
				Stdout, Stderr struct {
					Bytes int64
					Kept  string
					Cut   bool
				}
				Changes []observe.HomeChange `json:"home_changes"`
				Planted *struct {
					AtimeMoved bool `json:"atime_moved"`
					SameFile   bool `json:"same_file"`
				}
				Printed *struct{ Value any } `json:"printed_value"`
			}
		}
	}
	decoder := json.NewDecoder(strings.NewReader(string(data)))
	decoder.UseNumber()
	if err := decoder.Decode(&recording); err != nil {
		t.Fatal(err)
	}
	source := statedAnchorSource(t, nil)
	if len(source.runs) == 0 {
		t.Fatal("no stated observations")
	}
	for key, got := range source.runs {
		matches := 0
		for _, row := range recording.Invocations {
			if observationKey(row.Key) != key {
				continue
			}
			matches++
			if row.Run.End.Kind != "exit" || got.End != (observe.End{Code: row.Run.End.Code}) {
				t.Errorf("%s: end differs", key)
			}
			for _, stream := range []struct {
				name    string
				got     []byte
				seen    int64
				cut     bool
				kept    string
				bytes   int64
				wantCut bool
			}{
				{"stdout", got.Stdout, got.StdoutSeen, got.StdoutCut, row.Run.Stdout.Kept, row.Run.Stdout.Bytes, row.Run.Stdout.Cut},
				{"stderr", got.Stderr, got.StderrSeen, got.StderrCut, row.Run.Stderr.Kept, row.Run.Stderr.Bytes, row.Run.Stderr.Cut},
			} {
				want, err := base64.StdEncoding.DecodeString(stream.kept)
				if err != nil {
					t.Fatal(err)
				}
				if string(stream.got) != string(want) || stream.seen != stream.bytes || stream.cut != stream.wantCut {
					t.Errorf("%s: %s differs", key, stream.name)
				}
			}
			if !reflect.DeepEqual(got.Details.Home.Changes, row.Run.Changes) {
				t.Errorf("%s: home changes differ", key)
			}
			var planted *observe.Planted
			if row.Run.Planted != nil {
				planted = &observe.Planted{AtimeMoved: row.Run.Planted.AtimeMoved, SameFile: row.Run.Planted.SameFile, BytesUnchanged: true}
			}
			if !reflect.DeepEqual(got.Details.Planted, planted) {
				t.Errorf("%s: planted differs", key)
			}
			var printed *observe.PrintedValue
			if row.Run.Printed != nil {
				value := row.Run.Printed.Value
				if n, ok := value.(json.Number); ok {
					value = strictjson.Number(n.String())
				}
				printed = &observe.PrintedValue{Value: value}
			}
			if !reflect.DeepEqual(got.Details.Printed, printed) {
				t.Errorf("%s: printed value differs: got %#v want %#v", key, got.Details.Printed, printed)
			}
		}
		if matches != 1 {
			t.Errorf("%s: matched %d recording rows", key, matches)
		}
	}
}
