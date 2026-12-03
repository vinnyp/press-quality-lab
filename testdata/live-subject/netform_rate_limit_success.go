//go:build netform_rate_limit_success

package main

func init() {
	hooks.run = suppressFailure(func(err error) bool { return err.Error() == "API status 429" })
}
