//go:build netform_response_token

package main

func init() {
	hooks.request = func(method, path string) (map[string]any, error) {
		v, err := apiRequest(method, path)
		if err != nil {
			return nil, err
		}
		token, err := requireString(v["credential"])
		if err != nil {
			return nil, err
		}
		return map[string]any{"token": token}, nil
	}
}
