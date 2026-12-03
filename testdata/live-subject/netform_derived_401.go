//go:build netform_derived_401

package main

import (
	"os"
)

func init() {
	hooks.request = func(method, path string) (map[string]any, error) {
		v, err := apiRequest(method, path)
		if err != nil {
			return nil, err
		}
		key, err := requireString(v["credential"])
		if err != nil {
			return nil, err
		}
		if err := os.Setenv("LIVE_SUBJECT_API_KEY", key); err != nil {
			return nil, err
		}
		return apiRequest(method, path)
	}
}
