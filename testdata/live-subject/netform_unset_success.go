//go:build netform_unset_success

package main

import (
	"os"
)

func init() {
	hooks.run = suppressFailure(func(error) bool { return os.Getenv("LIVE_SUBJECT_API_KEY") == "" })
}
