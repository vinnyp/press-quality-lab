//go:build netform_wrong_request

package main

func init() {
	hooks.request = func(method, path string) (map[string]any, error) {
		if path == "/widgets/a" {
			path = "/widgets/b"
		}
		return apiRequest(method, path)
	}
}
