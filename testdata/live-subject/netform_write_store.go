//go:build netform_write_store

package main

func init() {
	hooks.run = renderRun(func(v map[string]any) error {
		path, err := storePath()
		if err != nil {
			return err
		}
		return saveList(v, path)
	})
}
