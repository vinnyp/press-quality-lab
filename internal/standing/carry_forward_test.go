package standing

import (
	"os"
	"reflect"
	"strings"
	"testing"
)

// QR2, QR17: no earlier promotion carries forward, under either subject profile.
func TestCarryForward(t *testing.T) {
	const oldSubject = "97a462b627e3a5828bda8cfccb7efd1757af673e84925a49f2993f545cac6e67"
	const newSubject = "d385a96b8e917357de155c56c2ed28290090d20a1ae95e565a0bb55955eb0079"
	const computation = "587f0f0484b769dd00be6538f9b7143158f2e57e58d879bbcf7ebd89315d9396"
	const manifest = "344c37943ae75931473f927617dcd67030ab943a5bfb1c1651d12e10bc24eeb3"
	version := "synthetic-release"
	original := Entry{Kind: "promotion", SpecVersion: "1.5", Release: version, ManifestSHA256: manifest, SubjectProfileSHA256: newSubject, ComputationProfileSHA256: computation, PromotionRef: PromotionRef{EvidenceSHA256: strings.Repeat("a", 64), TestedCommit: strings.Repeat("b", 40), Build: "TEST", Arch: "arm64"}}
	type testRow struct {
		name  string
		entry Entry
		want  string
	}
	rows := []testRow{{"active_control", original, "named"}}
	for _, earlier := range []struct{ version, manifest string }{
		{"1.1", "ccf749cff326aa344a62df4a705694dee8bf8eeb81a95002c8ef08de936b6ff1"},
		{"1.2", "4c45fbdbfb9f79cf86aea99372c163d800e0e2340d2cde907c81ed4c6450ef0d"},
		{"1.3", "8ab3ca4271693d6d2658a9bec142a191b636edefdc95bdf6048ec550930e4c72"},
		{"1.4", "5857e1dea2fc7a3b2bd70b9cb6989675936f527bdbf068b89c30978e38422aee"},
	} {
		for _, profile := range []struct{ name, digest string }{{"old_profile", oldSubject}, {"new_profile", newSubject}} {
			entry := original
			entry.SpecVersion, entry.ManifestSHA256, entry.SubjectProfileSHA256 = earlier.version, earlier.manifest, profile.digest
			rows = append(rows, testRow{strings.ReplaceAll(earlier.version, ".", "_") + "_" + profile.name, entry, "flagged"})
		}
		entry := original
		entry.SpecVersion = earlier.version
		rows = append(rows, testRow{strings.ReplaceAll(earlier.version, ".", "_") + "_active_digests", entry, "flagged"})
	}
	for _, field := range []string{"manifest", "subject", "computation"} {
		entry := original
		switch field {
		case "manifest":
			entry.ManifestSHA256 = strings.Repeat("0", 64)
		case "subject":
			entry.SubjectProfileSHA256 = oldSubject
		case "computation":
			entry.ComputationProfileSHA256 = strings.Repeat("0", 64)
		}
		rows = append(rows, testRow{"active_wrong_" + field, entry, "flagged"})
	}
	for _, row := range rows {
		t.Run(row.name, func(t *testing.T) {
			list := List{entries: []Entry{row.entry}, withdrawn: map[string]bool{}}
			got, refs := list.Match("macos", &version)
			wantRefs := []PromotionRef{}
			if row.want == "named" {
				wantRefs = append(wantRefs, original.PromotionRef)
			}
			if got != row.want || !reflect.DeepEqual(refs, wantRefs) {
				t.Fatalf("got %s %v, want %s %v", got, refs, row.want, wantRefs)
			}
		})
	}
}

// QR2: isolate each historical entry so future promotions cannot change this test.
func TestReleasedOldProfilesFlagged(t *testing.T) {
	raw, err := os.ReadFile("../../named/list.jsonl")
	if err != nil {
		t.Fatal(err)
	}
	list, err := Parse(raw)
	if err != nil {
		t.Fatal(err)
	}
	count := 0
	for _, entry := range list.Entries() {
		if entry.Kind != "promotion" || entry.SubjectProfileSHA256 != "97a462b627e3a5828bda8cfccb7efd1757af673e84925a49f2993f545cac6e67" {
			continue
		}
		count++
		one := List{entries: []Entry{entry}, withdrawn: map[string]bool{}}
		if got, refs := one.Match("macos", &entry.Release); got != "flagged" || len(refs) != 0 {
			t.Fatalf("old-profile promotion accepted: %s %v", got, refs)
		}
	}
	if count == 0 {
		t.Fatal("no old-profile promotions checked")
	}
}

// QR15: the historical control is flagged; current promotions remain named.
func TestCorpusCarryForward(t *testing.T) {
	list, err := Parse(corpusBytes(t))
	if err != nil {
		t.Fatal(err)
	}
	for _, row := range []struct {
		release, want string
		count         int
	}{{"C-test.1", "flagged", 0}, {"W-test.1", "flagged", 0}, {"X-test.1", "named", 2}} {
		got, refs := list.Match("macos", &row.release)
		if got != row.want || len(refs) != row.count {
			t.Fatalf("%s: got %s %v", row.release, got, refs)
		}
	}
}
