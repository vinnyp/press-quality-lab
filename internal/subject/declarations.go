package subject

import (
	"github.com/vinnyp/press-quality-lab/internal/strictjson"
	"strconv"
)

// Subject retains the validated file and typed author declarations. Reading it
// places no check and decides no observation. File remains available to callers
// that read the older declarations through the JSON representation.
type Subject struct {
	File         File
	Offline      []OfflineDeclaration
	Commands     []CommandDeclaration
	LiveCommands []LiveDeclaration
	Tools        []ToolDeclaration
}

// CommandDeclaration holds the optional declarations of QS6 and QS13, in file order.
type CommandDeclaration struct {
	Words        []string
	ProbeOptOuts *ProbeOptOuts
	Refusal      *Refusal
	Rows         *Rows
}

// ProbeOptOuts preserves each author-supplied reason; an empty string is absent.
type ProbeOptOuts struct{ UnknownFlag, LongArgument string }

// Refusal describes a valid unconfirmed invocation and its confirmation control.
// Env holds literal values, including an author's synthetic dummy credential.
type Refusal struct {
	Args     []string
	Confirm  Confirmation
	Text     string
	Preview  string
	Env      map[string]string
	ReadBack *ReadBack
}

// Confirmation states where its arguments follow the declared command words.
type Confirmation struct {
	Args     []string
	Position string
}

// ReadBack names a declared command and its explicit arguments.
type ReadBack struct{ Words, Args []string }

// Rows distinguishes no declaration (a nil pointer) from an explicit "none".
// MayBeEmpty is nil for the declared null value, otherwise it holds the reason.
type Rows struct {
	None                 bool
	Offline, Live, Store *RowLocation
	MayBeEmpty           *string
}

// RowLocation retains the output format, JSON Pointer and, for tools, source.
type RowLocation struct {
	Format, Pointer, Source string
	MayBeEmpty              *string
	SingleRecord            bool
	Item                    *int
}

// OfflineDeclaration retains settings in file order and distinguishes absent input.
type OfflineDeclaration struct {
	AppliesTo [][]string
	Args      []string
	Env       map[string]string
	Stdin     *string
}

// LiveDeclaration retains a command's reason for exclusion from live runs.
type LiveDeclaration struct {
	Words      []string
	MustNotRun *string
}

// ToolDeclaration retains a tool's optional destructive, row and exclusion declarations.
type ToolDeclaration struct {
	Name        string
	Destructive *bool
	Rows        *Rows
	MustNotRun  *string
}

// ParseSubject uses the same strict reading and validation as Parse, then
// converts the new declarations once into fields for later collectors.
func ParseSubject(data []byte) (*Subject, *Error) {
	file, err := Parse(data)
	if err != nil {
		return nil, err
	}
	return Declarations(file), nil
}

// Declarations retains typed declarations from a file already validated by Parse.
func Declarations(file File) *Subject {
	s := &Subject{File: file}
	for _, value := range arr(file["offline"]) {
		setting := obj(value)
		d := OfflineDeclaration{Args: declarationWords(setting["args"]), Env: map[string]string{}, Stdin: declarationString(setting["stdin"])}
		for _, words := range arr(setting["applies_to"]) {
			d.AppliesTo = append(d.AppliesTo, declarationWords(words))
		}
		for name, value := range obj(setting["env"]) {
			d.Env[name] = text(value)
		}
		s.Offline = append(s.Offline, d)
	}
	for _, v := range arr(file["commands"]) {
		c := obj(v)
		d := CommandDeclaration{Words: declarationWords(c["words"]), Rows: declarationRows(c["rows"])}
		if o := obj(c["probe_opt_outs"]); o != nil {
			d.ProbeOptOuts = &ProbeOptOuts{UnknownFlag: text(o["unknown_flag"]), LongArgument: text(o["long_argument"])}
		}
		if r := obj(c["refusal"]); r != nil {
			confirm := obj(r["confirm"])
			d.Refusal = &Refusal{Args: declarationWords(r["args"]), Confirm: Confirmation{Args: declarationWords(confirm["args"]), Position: text(confirm["position"])}, Text: text(r["text"]), Preview: text(r["preview"]), Env: map[string]string{}}
			for name, value := range obj(r["env"]) {
				d.Refusal.Env[name] = text(value)
			}
			if read := obj(r["read_back"]); read != nil {
				d.Refusal.ReadBack = &ReadBack{Words: declarationWords(read["words"]), Args: declarationWords(read["args"])}
			}
		}
		s.Commands = append(s.Commands, d)
	}
	live := obj(file["live"])
	for _, v := range arr(live["commands"]) {
		c := obj(v)
		s.LiveCommands = append(s.LiveCommands, LiveDeclaration{Words: declarationWords(c["words"]), MustNotRun: declarationString(c["must_not_run"])})
	}
	for _, v := range arr(obj(live["mcp"])["tools"]) {
		c := obj(v)
		d := ToolDeclaration{Name: text(c["name"]), Rows: declarationRows(c["rows"]), MustNotRun: declarationString(c["must_not_run"])}
		if value, ok := c["destructive"].(bool); ok {
			d.Destructive = &value
		}
		s.Tools = append(s.Tools, d)
	}
	return s
}
func declarationWords(v any) []string {
	values := arr(v)
	out := make([]string, len(values))
	for i, value := range values {
		out[i] = text(value)
	}
	return out
}
func declarationString(v any) *string {
	value, ok := v.(string)
	if !ok {
		return nil
	}
	return &value
}
func declarationRows(v any) *Rows {
	if v == nil {
		return nil
	}
	if v == "none" {
		return &Rows{None: true}
	}
	o := obj(v)
	r := &Rows{MayBeEmpty: declarationString(o["may_be_empty"])}
	r.Offline, r.Live, r.Store = DeclarationRowLocation(o["offline"]), DeclarationRowLocation(o["live"]), DeclarationRowLocation(o["store"])
	return r
}

// DeclarationRowLocation retains a row location from a validated declaration.
func DeclarationRowLocation(value any) *RowLocation {
	p := obj(value)
	if p == nil {
		return nil
	}
	location := &RowLocation{Format: text(p["format"]), Pointer: text(p["pointer"]), Source: text(p["source"]), MayBeEmpty: declarationString(p["may_be_empty"]), SingleRecord: p["single_record"] == true}
	if value, ok := p["item"].(strictjson.Number); ok {
		n, err := strconv.Atoi(string(value))
		if err != nil {
			// The schema bounds item to an integer from 0 to 65535.
			n = 0
		}
		location.Item = &n
	}
	return location
}
