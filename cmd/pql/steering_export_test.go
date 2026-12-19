package main

import "github.com/vinnyp/press-quality-lab/internal/relaywire"

// These test-only exports let the integration harness own HTTP without adding
// those imports to the command's dependency boundary.
type SteeringRelay = steeringRelay
type SteeringGatewayOptions = steeringGatewayOptions

func StartSteeringGateway(o SteeringGatewayOptions) (*steeringGateway, error) {
	return startSteeringGateway(o)
}
func SteeringLifetime(s *steeringGateway) relaywire.Close { return s.lifetime }

type SteeringTrialOptions = steeringTrialOptions

var RunSteeringTrial = runSteeringTrial

var SteeringTrialFacts = steeringTrialFacts

type SteeringTrial = steeringTrial

// RunCommand runs the command in this process.
var RunCommand = run
