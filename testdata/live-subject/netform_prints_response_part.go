//go:build netform_prints_response_part

package main

import (
	"encoding/json"
	"io"
	"net/http"
	"net/url"
)

func init() {
	hooks.run = func(args []string, in io.Reader, out io.Writer) error {
		if len(args) != 2 || args[0] != "get" || args[1] == "--help" {
			return runDefault(args, in, out)
		}
		response, err := request(http.MethodGet, "/widgets/"+url.PathEscape(args[1]))
		if err != nil {
			return err
		}
		part, err := requireString(response["credential"])
		if err != nil {
			return err
		}
		return json.NewEncoder(out).Encode(map[string]any{"part": part})
	}
}
