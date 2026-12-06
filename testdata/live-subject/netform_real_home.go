//go:build netform_real_home

package main

import (
	"errors"
	"os"
	"path/filepath"
)

func init() {
	hooks.run = renderRun(func(v map[string]any) error {
		// Only the test seam names the account home, so this form never writes a real one.
		home := os.Getenv("LIVE_SUBJECT_ACCOUNT_HOME")
		if home == "" {
			return errors.New("LIVE_SUBJECT_ACCOUNT_HOME is not set")
		}
		return saveList(v, filepath.Join(home, ".local", "share", "live-subject", "store.json"))
	})
}
