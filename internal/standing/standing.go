// Package standing decides release standings from a binary's immutable named list.
// It performs no host queries and does not decide judge results.
package standing

import (
	"bytes"
	"crypto/sha256"
	"fmt"
	"regexp"
	"runtime/debug"
	"sort"
	"strings"
	"time"

	"github.com/vinnyp/press-quality-lab/internal/kitpath"
	"github.com/vinnyp/press-quality-lab/internal/strictjson"
)

const (
	SubjectProfileSHA256       = "97a462b627e3a5828bda8cfccb7efd1757af673e84925a49f2993f545cac6e67"
	ComputationProfileSHA256   = "587f0f0484b769dd00be6538f9b7143158f2e57e58d879bbcf7ebd89315d9396"
	CarryForwardManifestSHA256 = "ccf749cff326aa344a62df4a705694dee8bf8eeb81a95002c8ef08de936b6ff1"
)

const ActiveManifestSHA256 = "344c37943ae75931473f927617dcd67030ab943a5bfb1c1651d12e10bc24eeb3"

const Collection14ManifestSHA256 = "5857e1dea2fc7a3b2bd70b9cb6989675936f527bdbf068b89c30978e38422aee"

const Collection13ManifestSHA256 = "8ab3ca4271693d6d2658a9bec142a191b636edefdc95bdf6048ec550930e4c72"

const Collection12ManifestSHA256 = "4c45fbdbfb9f79cf86aea99372c163d800e0e2340d2cde907c81ed4c6450ef0d"

// Identity identifies exactly the bytes parsed, including their final LF.
type Identity struct {
	FormatVersion string `json:"format_version"`
	SHA256        string `json:"sha256"`
}

// PromotionRef is the subset QR3 keeps in a stored standing.
type PromotionRef struct {
	EvidenceSHA256 string `json:"evidence_sha256"`
	TestedCommit   string `json:"tested_commit"`
	Build          string `json:"build"`
	Arch           string `json:"arch"`
}

// Entry holds a promotion or withdrawal; Reason is quoted data, never code.
type Entry struct {
	Kind, SpecVersion, Release, Date string
	PromotionRef
	ManifestSHA256, SubjectProfileSHA256, ComputationProfileSHA256 string
	Reason                                                         string
}

// List is parsed once; its entries and withdrawal index are private.
type List struct {
	identity  Identity
	entries   []Entry
	withdrawn map[string]bool
}

// Identity returns QR3's list identity.
func (l List) Identity() Identity { return l.identity }

// Entries returns a copy in append order.
func (l List) Entries() []Entry { return append([]Entry(nil), l.entries...) }

var fieldPatterns = map[string]*regexp.Regexp{
	"spec_version":               regexp.MustCompile(`^[0-9]+\.[0-9]+$`),
	"release":                    regexp.MustCompile(`^[0-9A-Za-z][0-9A-Za-z.-]{0,31}$`),
	"build":                      regexp.MustCompile(`^[0-9A-Za-z]{1,32}$`),
	"arch":                       regexp.MustCompile(`^arm64$`),
	"tested_commit":              regexp.MustCompile(`^[0-9a-f]{40}$`),
	"manifest_sha256":            regexp.MustCompile(`^[0-9a-f]{64}$`),
	"subject_profile_sha256":     regexp.MustCompile(`^[0-9a-f]{64}$`),
	"computation_profile_sha256": regexp.MustCompile(`^[0-9a-f]{64}$`),
	"evidence_sha256":            regexp.MustCompile(`^[0-9a-f]{64}$`),
	"date":                       regexp.MustCompile(`^[0-9]{4}-[0-9]{2}-[0-9]{2}$`),
	"reason":                     regexp.MustCompile(`^[\x20-\x7e]{1,200}$`),
}

func parseEntry(line []byte) (Entry, error) {
	v, ok := strictjson.Read(line, strictjson.Bounds{Bytes: len(line), Depth: 2, NumberChars: 32, ExponentDigits: 4}, nil)
	obj, isObject := v.(strictjson.Object)
	if !ok || !isObject {
		return Entry{}, fmt.Errorf("QR6: invalid JSON object")
	}
	kind, kindOK := obj["kind"].(string)
	if !kindOK {
		return Entry{}, fmt.Errorf("QR7: schema kind")
	}
	fields := ""
	switch kind {
	case "promotion":
		fields = "kind spec_version release build arch tested_commit manifest_sha256 subject_profile_sha256 computation_profile_sha256 evidence_sha256 date"
	case "withdrawal":
		fields = "kind evidence_sha256 reason date"
	default:
		return Entry{}, fmt.Errorf("QR7: schema kind")
	}
	keys := strings.Fields(fields)
	if len(obj) != len(keys) {
		return Entry{}, fmt.Errorf("QR7: schema fields")
	}
	values := make(map[string]string, len(keys))
	for _, key := range keys {
		s, ok := obj[key].(string)
		if !ok || strings.ContainsAny(s, "\r\n") {
			return Entry{}, fmt.Errorf("QR7: schema %s", key)
		}
		values[key] = s
		if key != "kind" && !fieldPatterns[key].MatchString(s) {
			return Entry{}, fmt.Errorf("QR7: schema %s", key)
		}
	}
	s := func(k string) string { return values[k] }
	if _, err := time.Parse("2006-01-02", s("date")); err != nil || strings.HasPrefix(s("date"), "0000-") {
		return Entry{}, fmt.Errorf("QR7: invalid date")
	}
	return Entry{Kind: kind, SpecVersion: s("spec_version"), Release: s("release"), Date: s("date"), PromotionRef: PromotionRef{EvidenceSHA256: s("evidence_sha256"), TestedCommit: s("tested_commit"), Build: s("build"), Arch: s("arch")}, ManifestSHA256: s("manifest_sha256"), SubjectProfileSHA256: s("subject_profile_sha256"), ComputationProfileSHA256: s("computation_profile_sha256"), Reason: s("reason")}, nil
}

// Parse enforces QR6 and QR7, and QR3's bound of 64 active promotions per release.
func Parse(data []byte) (List, error) {
	if len(data) == 0 || data[len(data)-1] != '\n' || bytes.ContainsRune(data, '\r') {
		return List{}, fmt.Errorf("QR6: line ending")
	}
	lines := bytes.Split(data[:len(data)-1], []byte{'\n'})
	if string(lines[0]) != `{"format_version":"1"}` {
		return List{}, fmt.Errorf("QR6: header")
	}
	l := List{identity: Identity{"1", fmt.Sprintf("%x", sha256.Sum256(data))}, withdrawn: map[string]bool{}}
	promotions := map[string]Entry{}
	counts := map[string]int{}
	for i, line := range lines[1:] {
		e, err := parseEntry(line)
		if err != nil {
			return List{}, fmt.Errorf("line %d: %w", i+2, err)
		}
		digest := e.EvidenceSHA256
		if e.Kind == "promotion" {
			if _, exists := promotions[digest]; exists {
				return List{}, fmt.Errorf("QR6: duplicate promotion")
			}
			promotions[digest] = e
			counts[e.Release]++
		} else {
			p, exists := promotions[digest]
			if !exists || l.withdrawn[digest] {
				return List{}, fmt.Errorf("QR6: withdrawal names no active earlier promotion")
			}
			l.withdrawn[digest] = true
			counts[p.Release]--
		}
		l.entries = append(l.entries, e)
	}
	for _, n := range counts {
		if n > 64 {
			return List{}, fmt.Errorf("QR3: active promotion count exceeds 64")
		}
	}
	return l, nil
}

// Match applies QR1 and every predicate of QR2; build and arch do not narrow it.
func (l List) Match(kind string, version *string) (string, []PromotionRef) {
	return l.match(kind, version, true)
}

func (l List) match(kind string, version *string, carryForward bool) (string, []PromotionRef) {
	refs := []PromotionRef{}
	if kind != "macos" || version == nil {
		return "flagged", refs
	}
	for _, e := range l.entries {
		if e.Kind == "promotion" && e.Release == *version && !l.withdrawn[e.EvidenceSHA256] && matchesVersion(e, carryForward) && e.SubjectProfileSHA256 == SubjectProfileSHA256 && e.ComputationProfileSHA256 == ComputationProfileSHA256 {
			refs = append(refs, e.PromotionRef)
		}
	}
	if len(refs) > 0 {
		return "named", refs
	}
	return "flagged", refs
}

// BinaryCommit applies QR4 to supplied build information without querying it.
func BinaryCommit(info debug.BuildInfo) string {
	revision, modified := "", ""
	for _, s := range info.Settings {
		switch s.Key {
		case "vcs.revision":
			revision = s.Value
		case "vcs.modified":
			modified = s.Value
		}
	}
	if fieldPatterns["tested_commit"].MatchString(revision) && modified == "false" {
		return revision
	}
	return "unknown"
}

// BaselineStanding is the stored subset needed for QR8's withdrawal note.
type BaselineStanding struct {
	Standing   string
	Promotions []PromotionRef
}

// WithdrawalNote returns digests in check-id byte order then stored order,
// naming each once, including promotions missing from the binary's list.
func (l List) WithdrawalNote(entries map[string]BaselineStanding) []string {
	active := map[string]bool{}
	for _, e := range l.entries {
		if e.Kind == "promotion" {
			active[e.EvidenceSHA256] = !l.withdrawn[e.EvidenceSHA256]
		}
	}
	ids := make([]string, 0, len(entries))
	for id := range entries {
		ids = append(ids, id)
	}
	sort.Strings(ids)
	note := []string{}
	seen := map[string]bool{}
	for _, id := range ids {
		e := entries[id]
		if e.Standing != "named" || len(e.Promotions) == 0 {
			continue
		}
		all := true
		for _, p := range e.Promotions {
			if active[p.EvidenceSHA256] {
				all = false
			}
		}
		if !all {
			continue
		}
		for _, p := range e.Promotions {
			if !seen[p.EvidenceSHA256] {
				seen[p.EvidenceSHA256] = true
				note = append(note, p.EvidenceSHA256)
			}
		}
	}
	return note
}

// matchesVersion applies QR2's version-specific manifest and carry-forward form.
func matchesVersion(e Entry, carryForward bool) bool {
	if e.SpecVersion == kitpath.Version {
		return e.ManifestSHA256 == ActiveManifestSHA256
	}
	return carryForward && ((e.SpecVersion == kitpath.Collection11Version && e.ManifestSHA256 == CarryForwardManifestSHA256) ||
		(e.SpecVersion == kitpath.Collection12Version && e.ManifestSHA256 == Collection12ManifestSHA256) ||
		(e.SpecVersion == kitpath.Collection13Version && e.ManifestSHA256 == Collection13ManifestSHA256) ||
		(e.SpecVersion == kitpath.Collection14Version && e.ManifestSHA256 == Collection14ManifestSHA256))
}
