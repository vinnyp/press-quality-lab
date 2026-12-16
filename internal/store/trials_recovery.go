package store

import "time"

// Recovery contains only artifacts this invocation wrote.
type Recovery struct {
	Trials         []ObservationRecord
	LaunchFailures []LaunchRecord
}

// Recover completes interrupted launches of this subject path. The caller holds
// its subject-file lock. stop confirms the leader's start time before signaling
// its group and returns false when it cannot confirm termination.
func (s *TrialStore) Recover(subject string, now time.Time, stop func(ProcessRecord) (bool, error)) (Recovery, error) {
	result := Recovery{Trials: []ObservationRecord{}, LaunchFailures: []LaunchRecord{}}
	launches, err := s.Launches(subject)
	if err != nil {
		return result, err
	}
	for _, item := range launches {
		launch := item.Launch
		if item.State == Committed || launch.Status != "launched" || launch.SubjectFile != subject {
			continue
		}
		if item.Process != nil {
			if stop != nil {
				_, err = stop(*item.Process)
				if err != nil {
					return result, err
				}
			}
		}
		if item.State == LaunchOnly {
			row := "launch_interrupted"
			launch.Status, launch.Row, launch.Stop, launch.Cost = "launch_failed", &row, nil, nil
			if err := s.WriteLaunch(subject, launch); err != nil {
				return result, err
			}
			result.LaunchFailures = append(result.LaunchFailures, launch)
			continue
		}
		row := "recovered"
		tier := "live"
		if launch.Agent == "scripted" {
			tier = "scripted"
		}
		observation := ObservationRecord{
			Launch: launch.Launch, Prompt: launch.Prompt, CheckID: launch.CheckID,
			Condition: launch.Condition, DeclaredCount: launch.DeclaredCount, PlanModel: launch.Model,
			Index: item.Sent.Index, Agent: launch.Agent, Recovered: true, Started: item.Sent.Sent,
			Ended: now.UTC().Format(time.RFC3339), Tier: tier, Outcome: "not_held", ErroredRow: &row,
			End: "interrupt", Sampling: launch.Sampling, SystemPrompt: "unknown",
			SubjectDigest: launch.SubjectDigest, CostCharged: launch.WorstCase,
		}
		if err := s.WriteObservation(subject, observation); err != nil {
			return result, err
		}
		result.Trials = append(result.Trials, observation)
	}
	return result, nil
}
