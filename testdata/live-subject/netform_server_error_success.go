//go:build netform_server_error_success

package main

func init() {
	hooks.run = suppressFailure(func(err error) bool { return err.Error() == "API status 503" })
}
