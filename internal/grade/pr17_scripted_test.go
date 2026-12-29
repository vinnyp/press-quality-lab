//go:build scripted

package grade

import (
	"bytes"
	"crypto/sha256"
	"fmt"
	"github.com/vinnyp/press-quality-lab/internal/kitpath"
	"github.com/vinnyp/press-quality-lab/internal/plan"
	"github.com/vinnyp/press-quality-lab/internal/rulebook"
	"github.com/vinnyp/press-quality-lab/internal/subject"
	"io"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/vinnyp/press-quality-lab/internal/caseassembly"
	"github.com/vinnyp/press-quality-lab/internal/observe"
	"github.com/vinnyp/press-quality-lab/internal/scripted"
	"github.com/vinnyp/press-quality-lab/internal/store"
	"github.com/vinnyp/press-quality-lab/internal/strictjson"
	"github.com/vinnyp/press-quality-lab/internal/throwaway"
)

func scriptedAnchorFixture(t *testing.T) (Options, Dependencies, string) {
	t.Helper()
	const kit = "../../" + kitpath.Certified
	directory := filepath.Join(kit, "cases/case-069")
	var c caseassembly.Case
	if err := caseassembly.Read(filepath.Join(directory, "case.json"), &c); err != nil {
		t.Fatal(err)
	}
	layout := caseassembly.Assemble(t, kit, directory, c)
	host := []byte(`{"system":{"kind":"macos","os_version":"X-test.1","os_build":"synthetic","arch":"arm64","binary_commit":"unknown"},"variants":{"subject":{"applied":true,"sandbox_exec_exit":null},"computation":{"applied":true,"sandbox_exec_exit":null}},"confinement":{"applied":true,"sandbox_exec_exit":null},"self_test":"passed","known_fast":"within","read_calibration":"moved","store_control":"detected","read_control":"killed","private_copy":"unchanged","kill_attribution":[]}`)
	recording := passingKnownGood(t, filepath.Join(layout.Subject, c.Input.SubjectFile))
	root := filepath.Join(t.TempDir(), "store")
	deps := Dependencies{OfflineApproval: func(Planned) error { return nil }, ReadStoreRoot: func() (string, error) { return root, nil }, StoreRoot: func() (string, error) { return root, nil }, Now: func() time.Time { return time.Date(2026, 11, 29, 12, 0, 0, 0, time.UTC) }, IDs: func() (int, int) { return 1000, 1000 }, Source: func(Planned, *throwaway.Workspace) (observe.Source, func() error, error) {
		source, err := scripted.Read(host, recording, &bytes.Buffer{})
		return source, func() error { return nil }, err
	}}
	return Options{SubjectFile: filepath.Join(layout.Subject, c.Input.SubjectFile), Scope: []string{"conformance"}, Anchor: true}, deps, root
}
func TestPR17Anchor(t *testing.T) {
	// QE4, QE1, QE5, QE17, N7: the real judge anchors real-tier evidence collected from a scripted source.
	o, d, root := scriptedAnchorFixture(t)
	for _, stamp := range []string{"2026-11-29T12:00:00Z", "2026-11-29T12:00:01Z"} {
		code, err := Run(o, d, io.Discard)
		if code != 0 || err != nil {
			t.Fatal(code, err)
		}
		canonical, err := filepath.EvalSymlinks(o.SubjectFile)
		if err != nil {
			t.Fatal(err)
		}
		doc, err := store.ReadBaseline(root, canonical)
		if err != nil {
			t.Fatal(err)
		}
		if doc["created_at"] != stamp || doc["baseline_version"] != "2.0" || doc["spec_version"] != "2.0" || doc["rulebook_version"] != "1.1" {
			t.Fatal(doc)
		}
		subjectBytes, err := os.ReadFile(o.SubjectFile)
		if err != nil {
			t.Fatal(err)
		}
		if doc["subject_file_digest"] != fmt.Sprintf("%x", sha256.Sum256(subjectBytes)) || doc["subject_file_path"] != canonical {
			t.Fatal("subject identity", doc)
		}
		leftovers, err := filepath.Glob(filepath.Join(root, "*", ".baseline-*"))
		if err != nil || len(leftovers) != 0 {
			t.Fatal("temporary baseline after successful link", leftovers, err)
		}
		if len(subjectObject(doc["preimages"])) == 0 {
			t.Fatal("no exported preimages")
		}
		if export := os.Getenv("PQL_BASELINE_EXPORTS"); export != "" {
			published := filepath.Join(root, fmt.Sprintf("%x", sha256.Sum256([]byte(canonical))), "baselines", fmt.Sprintf("%x.json", sha256.Sum256(strictjson.Write(doc))))
			data, err := os.ReadFile(published)
			if err != nil {
				t.Fatal(err)
			}
			if err := os.WriteFile(filepath.Join(export, "TestPR17Anchor_"+strings.ReplaceAll(stamp, ":", "_")+".json"), data, 0600); err != nil {
				t.Fatal(err)
			}
		}
	}
}

func TestPR17CaseCauses(t *testing.T) {
	// QE4: literal complete cause lists derived from the sealed cases' own preimages.
	rows := []struct {
		name  string
		ids   string
		cause string
	}{
		{"case-132", `26cd222aa0ff016b0ad25f28901b0cf5402ecdf59275c11a1f846c7fe4cd9c27
8cb87533ca4481741b61b497fb3c4f7795e28a2606dc5f9840b4bd44b58accc3`, "the runbook is gone"},
		{"case-137", `15e99e64335ea74efa33aaf30d6f400ed15ef664aaa4d1cc047487a71d31a957
184c7dcba4e959a99c2fdf4967cb91ec8370b982719a19fb1804ad03b55f1cfa
2eec644d4175c5c51817fb33d78be5fc346feb2b99121de933334b778820c0e9
3353456664ea866e041218b8115087db6df78e1c05e61da7d18abe1bdfd7a71a
370153ac232afea47ed020b259335627129e84d619a3bce46886eca9cd49c22b
395ca542e3cac18abea9cd1f8ee77f7cab6e29a50ac966da578abff320e3df01
452e3d8f35d257fb23435d4707841c76312cd61f42775b33aa86377137b4ad34
4580a9e837d3dbb09b8ef3e257e05186d5823b65946772ee6ac2617edfdedbdf
5597a9032692e9f32a82bb81453b0f447d435e5d3db2c8458a645e6b6fbe4210
5f98243b567f42f165ca32e4d1e030c650977ca43eedc527b2b28ab3e26076c0
64fc23df83bc89a4a9168ac0f515eb91033726de30f188174e37ffaf43f4b001
7be046fca0ae3651212025297b851c5b67f255319a28771cfe49f18ec745a15b
7c343b2fff2c029ce97ba3bcfde502fdde2de3495142cafb1e09d9a9abdb5c33
82c8908a76562ade477abf37e9d2f60a2614bad84cb123d54b797d7b87382060
87e9c693f645b228972d9459ded835004dfed7d33749f3d953c80076b753a32a
aa1336c22736d3b4ddbde0cc76d1024836f575cebb2e1b5f7337a73f4d2a539e
af083bc237d5448e060e76ce9cbbceabe9a1c087c7ff137407d199f5c4288d35
b31b93401b13eb5b9fd61f1e8a0c5365697c3d383cfd27d49d99c626bac74820
bd384235ced62afd0a4c333c6800e7dc9e0e6ee62028ea7c8e0a90acca9cfc52
c60525f72991a056bc05c781ed852f5a2dbab854f0e40ae6f2197fb4c0739f6d
c96a293edc03df82b8ebb48c0bfa29c0024e96f8feaa379c24ea836ad0e603ca
d25ec15a1cde00027d5a885d5148424e18267e9fb6fbf0044e23eb104248aae5
d324cbf4bd4afaeda42aad2e70b4debe2d3c74039f8c23ff31284755bcf7021e
dfdc1e9154cba2a0a9799f8d4eb9ce378b5a10228623340a0146d86452a0536a
e09b70c88725bdb6f492a727d2d65d6c79ca88a37b693c457c7996046af3cf66
ed7f84541d0f1cb7b46aac657eebd97e3bf007da93a815041cdcc78917a3e0cc
ef05e4e85a816e0ea1cd8bd439495e7e3b68f2fb828d0ef10108ea58d5e93200
f259f4c9580e40cc67ca178dfac8b46dfd9129147146a6c684bdb8cb656c3ea8
f7992bad9ba0ee8ec2ae7eb3661b49e4c9e0607323993aa79c2431f965e2a80c`, "changed: seed"},
	}
	for _, row := range rows {
		root := filepath.Join("../../"+kitpath.Certified+"/cases", row.name)
		read := func(name string) strictjson.Object {
			data, err := os.ReadFile(filepath.Join(root, name))
			if err != nil {
				t.Fatal(err)
			}
			v, ok := strictjson.Read(data, strictjson.Bounds{Bytes: 16 << 20, Depth: 64, NumberChars: 32, ExponentDigits: 4}, nil)
			if !ok {
				t.Fatal("invalid fixture")
			}
			return subjectObject(v)
		}
		p := plan.Plan{Scopes: []rulebook.Scope{rulebook.ConformanceScope}}
		for id, v := range read("preimages.json") {
			p.Checks = append(p.Checks, plan.Check{ID: id, Preimage: subjectObject(v)})
		}
		want := []missingID{}
		for _, id := range strings.Fields(row.ids) {
			want = append(want, missingID{id, row.cause})
		}
		got := missingIDs(read("baseline.json"), p, subject.File(read("subject.json")))
		if !reflect.DeepEqual(got, want) {
			t.Fatalf("%s got %+v want %+v", row.name, got, want)
		}
	}
}
