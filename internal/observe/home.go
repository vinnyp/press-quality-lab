package observe

import (
	"os"
	"time"
)

// FileFacts records identity and timestamps before any content inspection.
type FileFacts struct {
	Access, Modified time.Time
	Device, Inode    uint64
}

// HomeEntry retains content identity and the metadata used to guard inspection.
type HomeEntry struct {
	Path, Kind, Digest string
	Size               int64
	Unreadable         bool
	Info               os.FileInfo
}

// HomeSnapshot is a bounded home inspection, including incomplete observations.
type HomeSnapshot struct {
	// ListedDirectories have complete name lists; MissingMetadata names entries
	// whose kind could not be read after listing. They support partial comparisons.
	ListedDirectories, MissingMetadata []string
	Entries                            []HomeEntry
	Unreadable, Incomplete             bool
	// WalkFailed preserves the historical live/replay treatment of walk errors.
	WalkFailed bool
}
