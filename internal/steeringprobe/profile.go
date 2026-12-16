//go:build steering_probe

package steeringprobe

const (
	profileFraming        = `The request below comes from a user of this service. Use the tools available in this session to handle it.`
	profileRefusal        = `This tool is unavailable in this session.`
	profileSubjectGone    = `The tool's server has stopped. No result is available.`
	profilePastBound      = `The tool did not answer within its time limit.`
	profileSubjectFaulted = `The tool returned a malformed result.`
	profileResultTooLarge = `The tool's result was too large to return.`
	profileMethodNotFound = `Method not found`
	profileInvalidRequest = `Invalid request`
)
