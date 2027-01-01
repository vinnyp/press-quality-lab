//go:build scripted

package grade

import "github.com/vinnyp/press-quality-lab/internal/strictjson"

// earlierProbeBaseline retains only checks the earlier collection could place.
// New probe names cannot be represented by an earlier baseline's preimages.
func earlierProbeBaseline(doc strictjson.Object) {
	preimages := subjectObject(doc["preimages"])
	entries := strictjson.Array{}
	for _, value := range subjectArray(subjectObject(doc["baseline"])["entries"]) {
		entry := subjectObject(value)
		id := stringValue(entry["check_id"])
		switch subjectObject(preimages[id])["probe"] {
		case "unknown_flag", "flag_named", "long_argument":
			delete(preimages, id)
			delete(subjectObject(doc["standings"]), id)
		default:
			entries = append(entries, value)
		}
	}
	subjectObject(doc["baseline"])["entries"] = entries
}
