package record

func rowAction(context ActionContext, id string) (string, string, bool) {
	cause := context.RowResults[id].Result.Cause
	switch cause {
	case "rows_cut":
		return cause, "The output passed the bytes the engine keeps. Declare arguments that return less.", true
	case "rows_unreadable":
		return cause, "Check the declared format and pointer against the output, and for a tool that the declared text item exists.", true
	case "zero_rows":
		return cause, "Seed data the command returns, or declare why its rows may be empty.", true
	}
	return "", "", false
}
