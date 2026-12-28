//go:build form_remove_ignores_confirm

package main

var selectedForm = behaviour{source: "local"}

func init() { runRefusalForm(refusalAction) }

func refusalAction(c refusalCall) int {
	if c.code == 3 {
		return refusalOutput(c.out, c.diagnostic, "", c.stderr, 3)
	}
	return c.normal()
}
