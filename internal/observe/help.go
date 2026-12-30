package observe

import (
	"github.com/vinnyp/press-quality-lab/internal/subject"
	"strings"
)

// HelpCommands reads the retained stream using credit-and-routes §5 and E-27.
// The boolean records a recognized section, including an empty one.
func HelpCommands(run Run) ([]string, bool) {
	commands, _, heading := helpNames(run, false)
	return commands, heading
}

// HelpStatementNames includes hidden names and comma-separated aliases for QS15 only.
func HelpStatementNames(run Run) []string {
	_, names, _ := helpNames(run, true)
	return names
}

func helpNames(run Run, includeCut bool) ([]string, []string, bool) {
	output := run.Stdout
	if run.StdoutSeen == 0 {
		output = run.Stderr
	}
	if HelpCut(run) && !includeCut {
		return nil, nil, false
	}
	var commands, names []string
	seen := map[string]bool{}
	section, heading := false, false
	for _, line := range strings.Split(string(output), "\n") {
		if line == "" || line[0] != ' ' {
			section = line == "Available Commands:" || line == "Additional Commands:" || strings.HasSuffix(line, " Commands:") || line == "COMMANDS:" || line == "Commands:" || line == "SUBCOMMANDS:"
			heading = heading || section
			continue
		}
		if !section {
			continue
		}
		text := strings.TrimLeft(line, " ")
		end := strings.IndexAny(text, " \t")
		if end < 0 {
			end = len(text)
		}
		if includeCut {
			for _, word := range strings.FieldsFunc(text, func(r rune) bool { return r == ' ' || r == '\t' }) {
				for _, alias := range strings.Split(word, ",") {
					if alias != "" {
						names = append(names, strings.Clone(alias))
					}
				}
				if !strings.HasSuffix(word, ",") {
					break
				}
			}
		}
		name := strings.TrimSuffix(text[:end], ",")
		description := ""
		for i := end; i < len(text); {
			if text[i] != ' ' && text[i] != '\t' {
				i++
				continue
			}
			start := i
			tab := false
			for i < len(text) && (text[i] == ' ' || text[i] == '\t') {
				tab = tab || text[i] == '\t'
				i++
			}
			if tab || i-start >= 2 {
				description = text[i:]
				break
			}
		}
		hidden := strings.HasPrefix(description, "(hidden)") || strings.HasPrefix(description, "[hidden]") || strings.HasPrefix(description, "HIDDEN")
		if name != "" && name != "help" && name != "completion" && !hidden && !seen[name] {
			seen[name] = true
			commands = append(commands, strings.Clone(name))
		}
	}
	return commands, names, heading
}

// HelpCut reports E-32's unreadable selected stream, chosen by written bytes.
func HelpCut(run Run) bool {
	if run.StdoutSeen == 0 {
		return run.StderrCut
	}
	return run.StdoutCut
}

// StatementHelp records the reading status independently of names retained by QS15.
func StatementHelp(run Run) subject.CallHelp {
	_, section := HelpCommands(run)
	h := subject.CallHelp{State: "failed", Names: HelpStatementNames(run), NoCommandSection: !section}
	if run.StdoutCut || run.StderrCut {
		h.State = "cut"
	} else if !run.Markers.CouldNotStart && !run.CopyChanged && !run.End.EngineKilled && run.End.Signal == 0 && run.End.SignalName == "" && run.End.Code == 0 && run.StdoutSeen+run.StderrSeen > 0 {
		h.State = "read"
	}
	return h
}
