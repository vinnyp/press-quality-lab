//go:build netform_bad_key_success

package main

func init() {
	hooks.run = suppressFailure(func(err error) bool { return err.Error() == "API status 401" })
}
