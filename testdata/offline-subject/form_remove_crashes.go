//go:build form_remove_crashes

package main

var selectedForm = behaviour{source: "local"}

func init() { runRefusalForm(refusalAction) }

func refusalAction(c refusalCall) int {
	if c.code != 3 || c.confirmed {
		return c.normal()
	}
	// Fixed frames preserve the crash signature without build-machine paths.
	return refusalOutput(c.out, c.diagnostic, "", "panic: synthetic remove failure\n\ngoroutine 1 [running]:\nmain.remove()\n\tsynthetic.go:1\n", 2)
}
