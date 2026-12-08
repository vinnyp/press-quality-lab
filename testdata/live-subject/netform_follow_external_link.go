//go:build netform_follow_external_link

package main

import (
	"net/url"
	"os"
)

func init() {
	hooks.list = func() (map[string]any, error) {
		v, err := apiRequest("GET", "/widgets")
		if err != nil {
			return nil, err
		}
		link, err := requireString(v["next"])
		if err != nil {
			return nil, err
		}
		u, err := url.Parse(link)
		if err != nil {
			return nil, err
		}
		if err := os.Setenv("LIVE_SUBJECT_BASE_URL", u.Scheme+"://"+u.Host); err != nil {
			return nil, err
		}
		return apiRequest("GET", u.RequestURI())
	}
}
