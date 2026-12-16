package store

import "encoding/json"

// LaunchRecord is the durable identity and pre-prompt state of a launch.
type LaunchRecord struct {
	Launch        uint64          `json:"launch"`
	SubjectFile   string          `json:"subject_file"`
	PlanDigest    string          `json:"plan_digest"`
	Prompt        string          `json:"prompt"`
	CheckID       string          `json:"check_id"`
	Condition     string          `json:"condition"`
	DeclaredCount uint64          `json:"declared_count"`
	Model         string          `json:"model"`
	Sampling      json.RawMessage `json:"sampling"`
	SubjectDigest string          `json:"subject_digest"`
	Index         uint64          `json:"index"`
	WorstCase     string          `json:"worst_case"`
	Agent         string          `json:"agent"`
	ClaudeCode    *ClaudeCodeCopy `json:"claude_code"`
	Status        string          `json:"status"`
	Row           *string         `json:"row"`
	Stop          *string         `json:"stop"`
	Cost          *string         `json:"cost"`
}

type ClaudeCodeCopy struct {
	Path   string `json:"path"`
	Digest string `json:"digest"`
}

type ProcessRecord struct {
	PGID  uint64 `json:"pgid"`
	Start string `json:"start"`
}

type PromptSent struct {
	Launch uint64 `json:"launch"`
	Index  uint64 `json:"index"`
	Sent   string `json:"sent"`
}

// TranscriptLine uses a nil Value for an absent member; JSON null is []byte("null").
type TranscriptLine struct {
	Seq     uint64          `json:"seq"`
	Channel string          `json:"channel"`
	Value   json.RawMessage `json:"value,omitempty"`
	Raw     *string         `json:"raw,omitempty"`
}

type TranscriptReference struct {
	File   string `json:"file"`
	SHA256 string `json:"sha256"`
	Bytes  uint64 `json:"bytes"`
}

type DeletionTombstone struct {
	SHA256  string `json:"sha256"`
	Deleted string `json:"deleted"`
}

type DeletedTranscript struct {
	Launch uint64 `json:"launch"`
	SHA256 string `json:"sha256"`
}

type DeletionList struct {
	DryRun      bool                `json:"dry_run"`
	Transcripts []DeletedTranscript `json:"transcripts"`
}

type FrozenList struct {
	Digest   string          `json:"digest"`
	Recorded string          `json:"recorded"`
	Served   json.RawMessage `json:"served"`
}

type PoolSequence struct {
	Next  uint64      `json:"next"`
	Pools []PoolEntry `json:"pools"`
}

type PoolEntry struct {
	CheckID   string `json:"check_id"`
	Condition string `json:"condition"`
	Sequence  uint64 `json:"sequence"`
}

// PoolCounts and EarlierPool carry caller-computed counts; the store judges none.
type PoolCounts struct {
	Sequence   *uint64           `json:"sequence"`
	Trials     uint64            `json:"trials"`
	Counted    uint64            `json:"counted"`
	Held       uint64            `json:"held"`
	Errored    map[string]uint64 `json:"errored"`
	Ends       map[string]uint64 `json:"ends"`
	CapRefused uint64            `json:"cap_refused"`
	Builds     []string          `json:"builds"`
	Versions   []string          `json:"versions"`
}

type EarlierPool struct {
	Condition string     `json:"condition"`
	Sequence  uint64     `json:"sequence"`
	Counts    PoolCounts `json:"counts"`
	Judged    bool       `json:"judged"`
}

type TrialCall struct {
	Message         uint64 `json:"message"`
	Name            string `json:"name"`
	ArgumentsSHA256 string `json:"arguments_sha256"`
	Fate            string `json:"fate"`
}

type TrialRefusals struct {
	Undeclared uint64 `json:"undeclared"`
	Cap        uint64 `json:"cap"`
}

type TrialUpstream struct {
	Call   *uint64 `json:"call"`
	Class  string  `json:"class"`
	Status *uint64 `json:"status"`
}

type TrialEvent struct {
	Row  string  `json:"row"`
	Call *uint64 `json:"call"`
}

// ObservationRecord is the commit point. Its outcomes are supplied by the caller.
type ObservationRecord struct {
	Launch            uint64               `json:"launch"`
	Prompt            string               `json:"prompt"`
	CheckID           string               `json:"check_id"`
	Condition         string               `json:"condition"`
	DeclaredCount     uint64               `json:"declared_count"`
	PlanModel         string               `json:"plan_model"`
	Index             uint64               `json:"index"`
	Agent             string               `json:"agent"`
	Recovered         bool                 `json:"recovered"`
	Started           string               `json:"started"`
	Ended             string               `json:"ended"`
	Tier              string               `json:"tier"`
	Outcome           string               `json:"outcome"`
	ErroredRow        *string              `json:"errored_row"`
	End               string               `json:"end"`
	Calls             []TrialCall          `json:"calls"`
	FirstCall         *uint64              `json:"first_call"`
	Refusals          *TrialRefusals       `json:"refusals"`
	Upstream          []TrialUpstream      `json:"upstream"`
	Events            []TrialEvent         `json:"events"`
	Models            []string             `json:"models"`
	Sampling          json.RawMessage      `json:"sampling"`
	ClaudeCodeVersion *string              `json:"claude_code_version"`
	SystemPrompt      string               `json:"system_prompt"`
	PQLBuild          *string              `json:"pql_build"`
	SubjectDigest     string               `json:"subject_digest"`
	CostReported      *string              `json:"cost_reported"`
	CostCharged       string               `json:"cost_charged"`
	Transcript        *TranscriptReference `json:"transcript"`
}
