//go:build netform_invented_shape

package main

func init() {
	hooks.run = renderRun(func(v map[string]any) error { v["credential"] = shapedToken("invented"); return nil })
}
