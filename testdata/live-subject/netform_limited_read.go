//go:build netform_limited_read

package main

func init() {
	hooks.list = func() (map[string]any, error) {
		v, err := apiRequest("GET", "/widgets?limit=2")
		if err == nil {
			v["source"] = "remote"
		}
		return v, err
	}
}
