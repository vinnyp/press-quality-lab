//go:build netform_misread_field

package main

func init() {
	hooks.request = func(method, path string) (map[string]any, error) {
		v, err := apiRequest(method, path)
		if err == nil {
			if id, ok := v["id"]; ok {
				delete(v, "id")
				v["name"] = id
			}
		}
		return v, err
	}
}
