package grade

import (
	"github.com/vinnyp/press-quality-lab/internal/plan"
	"github.com/vinnyp/press-quality-lab/internal/strictjson"
)

func omissionNotes(p plan.Plan) []string {
	notes := []string{}
	for _, omission := range p.Omitted {
		if omission.Runbook != "" {
			notes = append(notes, "left out runbook "+omission.Runbook+": "+omission.Cause)
		} else {
			notes = append(notes, "left out check: family="+omission.Family+" probe="+omission.Probe+" cause="+omission.Cause+" target="+string(strictjson.AppendValue(nil, omission.Target)))
		}
	}
	return notes
}
