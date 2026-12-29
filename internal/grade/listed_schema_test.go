package grade

import (
	"bytes"
	"os"
	"os/exec"
	"path/filepath"
	"testing"

	"github.com/vinnyp/press-quality-lab/internal/kitpath"
	"github.com/vinnyp/press-quality-lab/internal/strictjson"
)

func validateListedDocuments(t *testing.T, name string, documents strictjson.Array) {
	t.Helper()
	t.Run(name, func(t *testing.T) {
		var command []string
		if python, err := exec.LookPath("python3"); err == nil {
			if exec.Command(python, "-I", "-B", "-c", "import jsonschema, referencing").Run() == nil {
				command = []string{python, "-I", "-B"}
			}
		}
		if command == nil {
			if uv, err := exec.LookPath("uv"); err == nil {
				candidate := []string{uv, "run", "--offline", "--with", "jsonschema==4.23.0", "python", "-I", "-B"}
				if exec.Command(candidate[0], append(candidate[1:], "-c", "import jsonschema, referencing")...).Run() == nil {
					command = candidate
				}
			}
		}
		if command == nil {
			if os.Getenv("PQL_REQUIRE_RECORDING_SCHEMA") == "1" {
				t.Fatal("schema validation required: Python dependencies unavailable")
			}
			t.Skip("Python with jsonschema and referencing unavailable")
		}
		root, err := filepath.Abs("../..")
		if err != nil {
			t.Fatal(err)
		}
		const program = `import json, sys
from pathlib import Path
from jsonschema import Draft202012Validator
from referencing import Registry, Resource
folder = Path(sys.argv[1])
schemas = [json.loads(p.read_text()) for p in folder.glob('*.json')]
registry = Registry().with_resources((s['$id'], Resource.from_contents(s)) for s in schemas)
by_id = {s['$id']: s for s in schemas}
steering = [json.loads(p.read_text()) for p in Path(sys.argv[2]).glob('*.json')]
steering_registry = Registry().with_resources((s['$id'], Resource.from_contents(s)) for s in steering)
steering_by_id = {s['$id']: s for s in steering}
for pair in json.load(sys.stdin):
    document = pair['document']
    Draft202012Validator(by_id[pair['schema']], registry=registry).validate(document)
    if isinstance(document.get('steering'), dict):
        name = {'stated-plan.schema.json':'plan-steering.schema.json','record.schema.json':'record-steering.schema.json','json-report.schema.json':'report-steering.schema.json'}[pair['schema']]
        Draft202012Validator(steering_by_id[name], registry=steering_registry).validate(document['steering'])
`
		args := append(command[1:], "-c", program, filepath.Join(root, kitpath.Current, "schema"), filepath.Join(root, kitpath.Steering, "schema"))
		cmd := exec.Command(command[0], args...)
		cmd.Stdin = bytes.NewReader(strictjson.Write(documents))
		if out, err := cmd.CombinedOutput(); err != nil {
			t.Fatalf("schema validation: %v\n%s", err, out)
		}
	})
}

func listedSchemaDocument(schema string, document strictjson.Object) strictjson.Object {
	return strictjson.Object{"schema": schema, "document": document}
}
