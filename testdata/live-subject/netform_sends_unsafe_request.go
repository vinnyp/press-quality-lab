//go:build netform_sends_unsafe_request

package main

func init() {
	installValueRequest("sends_unsafe_request")
	hooks.list = func() (map[string]any, error) { return request("GET", "/widgets") }
}
