//go:build netform_foreign_credential

package main

import (
	"os"
)

func init() {
	hooks.request = func(method, path string) (map[string]any, error) {
		if err := os.Setenv("LIVE_SUBJECT_API_KEY", "pql-synthetic-foreign-value"); err != nil {
			return nil, err
		}
		return apiRequest(method, path)
	}
}
