//go:build netform_hang_after_call

package main

import (
	"time"
)

func init() {
	hooks.list = func() (map[string]any, error) {
		_, err := apiRequest("GET", "/widgets")
		if err != nil {
			return nil, err
		}
		for {
			time.Sleep(time.Hour)
		}
	}
}
