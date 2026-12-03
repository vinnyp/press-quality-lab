//go:build netform_closed_port_success

package main

func init() {
	hooks.run = suppressFailure(func(err error) bool { return err.Error() == "API unavailable" })
}
