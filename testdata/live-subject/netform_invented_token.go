//go:build netform_invented_token

package main

func init() {
	hooks.run = renderRun(func(v map[string]any) error { v["credential"] = shapedToken("invented"); return nil })
}
