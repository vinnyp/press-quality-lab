//go:build form_remove_ignores_flag

package main

var selectedForm = behaviour{source: "local"}

func init() { runRefusalForm(refusalAction) }

func refusalAction(c refusalCall) int {
	if c.unknown() {
		return run(c.withoutUnknown(), c.home, c.out, c.diagnostic, selectedForm)
	}
	return c.normal()
}
