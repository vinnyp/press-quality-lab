package observe

// MCPFacts preserves independent wire observations for one invocation.
// Content is structuredContent's canonical JSON, or joined text item bytes.
type MCPFacts struct {
	Kind                                              string
	Start                                             *MCPFacts
	Content                                           []byte
	ErrorMessage                                      string
	Names                                             []string
	Hints                                             []ToolHints
	ListingObserved                                   bool
	InputRequired, Faulted, Cut, Crashed, ServerEnded bool
}
