package grade

import (
	"github.com/vinnyp/press-quality-lab/internal/collect"
	"github.com/vinnyp/press-quality-lab/internal/strictjson"
	"sort"
)

func liveCheckCauses(checks []collect.Check) strictjson.Array {
	causes := strictjson.Array{}
	for _, ch := range checks {
		if ch.Result.Cause == "" {
			continue
		}
		var exchange any
		if ch.Result.CauseExchange != "" {
			exchange = ch.Result.CauseExchange
		}
		causes = append(causes, strictjson.Object{"check_id": ch.Plan.ID, "cause": ch.Result.Cause, "exchange": exchange})
	}
	sort.Slice(causes, func(i, j int) bool {
		return stringValue(subjectObject(causes[i])["check_id"]) < stringValue(subjectObject(causes[j])["check_id"])
	})
	return causes
}
