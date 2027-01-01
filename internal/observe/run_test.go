package observe

import "testing"

func TestCopyComparison(t *testing.T) {
	original := CopySnapshot{Entries: []string{"program"}, Inode: 11, Mode: 0700, Size: 19, MtimeSeconds: 20, MtimeNanos: 21, CtimeSeconds: 22, CtimeNanos: 23, Digest: [32]byte{1}}
	if !SameCopy(original, original) {
		t.Fatal("unchanged copy rejected")
	}
	for _, name := range []string{"entries", "renamed entry", "inode", "mode", "size", "mtime seconds", "mtime nanos", "ctime seconds", "ctime nanos", "digest"} {
		t.Run(name, func(t *testing.T) {
			changed := original
			switch name {
			case "entries":
				changed.Entries = []string{"program", "extra"}
			case "renamed entry":
				changed.Entries = []string{"renamed"}
			case "inode":
				changed.Inode++
			case "mode":
				changed.Mode++
			case "size":
				changed.Size++
			case "mtime seconds":
				changed.MtimeSeconds++
			case "mtime nanos":
				changed.MtimeNanos++
			case "ctime seconds":
				changed.CtimeSeconds++
			case "ctime nanos":
				changed.CtimeNanos++
			case "digest":
				changed.Digest[0]++
			}
			if SameCopy(original, changed) {
				t.Fatal("changed copy accepted")
			}
		})
	}
}
