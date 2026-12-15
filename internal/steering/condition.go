// Package steering computes conditions, pool counts and scheduling without I/O.
package steering

import (
	"slices"
	"strconv"

	"github.com/vinnyp/press-quality-lab/internal/jcs"
	"github.com/vinnyp/press-quality-lab/internal/strictjson"
)

// Condition holds the components of a condition under LS11. Served is the
// digest of the masked served list, including annotations and instructions.
// Rulebook and CollectorRevision are explicit so older pools remain describable.
type Condition struct {
	Served                string
	Forwarded             []string
	Model                 string
	Sampling              any
	Text                  string
	Acceptable, Forbidden []string
	Framing               string
	DeclaredCount         int
	Rulebook              string
	CollectorRevision     int
}

func sorted(names []string) strictjson.Array {
	result := append([]string{}, names...)
	slices.Sort(result)
	values := make(strictjson.Array, len(result))
	for i, name := range result {
		values[i] = name
	}
	return values
}

// Object returns the complete preimage, with sets in code-point order.
func (c Condition) Object() strictjson.Object {
	return strictjson.Object{
		"scheme": "pql-steering-condition-1", "served": c.Served,
		"forwarded": sorted(c.Forwarded), "model": c.Model, "sampling": c.Sampling,
		"prompt":  strictjson.Object{"text": c.Text, "acceptable": sorted(c.Acceptable), "forbidden": sorted(c.Forbidden)},
		"framing": c.Framing, "declared_count": strictjson.Number(strconv.Itoa(c.DeclaredCount)),
		"rulebook": c.Rulebook, "collector_revision": strictjson.Number(strconv.Itoa(c.CollectorRevision)),
	}
}

// Canonical returns the RFC 8785 condition preimage.
func (c Condition) Canonical() ([]byte, error) { return jcs.Canonical(c.Object()) }

// Digest returns the condition's lowercase hexadecimal SHA-256.
func (c Condition) Digest() (string, error) { return jcs.Digest(c.Object()) }

// FramingDigest covers fixed agent-facing texts and the placeholder profile.
func FramingDigest(texts strictjson.Object, profile strictjson.Object) (string, error) {
	return jcs.Digest(strictjson.Object{"texts": texts, "profile": profile})
}

// PoolKey identifies a pool even when a later run resumes an earlier condition.
type PoolKey struct{ CheckID, Condition string }

// Pool returns the pool identified by a prompt check and this condition.
func (c Condition) Pool(checkID string) (PoolKey, error) {
	digest, err := c.Digest()
	return PoolKey{checkID, digest}, err
}

// ServedModel selects LS9's first differing non-synthetic model, or the plan model.
func ServedModel(plan string, models []string) string {
	for _, model := range models {
		if model != "<synthetic>" && model != plan {
			return model
		}
	}
	return plan
}
