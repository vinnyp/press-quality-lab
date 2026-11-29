package store

import (
	"crypto/sha256"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"github.com/vinnyp/press-quality-lab/internal/strictjson"
)

type failingFile struct {
	privateFile
	at     string
	events *[]string
}

func (f failingFile) fault(at string) error {
	*f.events = append(*f.events, at)
	if f.at == at {
		return errors.New("injected " + at)
	}
	return nil
}
func (f failingFile) Chmod(mode os.FileMode) error {
	if err := f.fault("chmod"); err != nil {
		return err
	}
	return f.privateFile.Chmod(mode)
}
func (f failingFile) Write(data []byte) (int, error) {
	if err := f.fault("write"); err != nil {
		return 0, err
	}
	return f.privateFile.Write(data)
}
func (f failingFile) Sync() error {
	if err := f.fault("sync"); err != nil {
		return err
	}
	return f.privateFile.Sync()
}
func (f failingFile) Close() error { return errors.Join(f.fault("close"), f.privateFile.Close()) }

func TestPR17WriteFailures(t *testing.T) {
	// QE17: each temporary-file operation propagates its own fault, closes the file and leaves no published object.
	for _, operation := range []string{"Baseline", "Missing", "Record"} {
		for _, at := range []string{"create", "chmod", "write", "sync", "close", "rename", "directory_sync"} {
			if at == "rename" && operation == "Baseline" {
				continue
			}
			t.Run(operation+at, func(t *testing.T) {
				control, err := New(filepath.Join(t.TempDir(), "control"))
				if err != nil {
					t.Fatal(err)
				}
				switch operation {
				case "Baseline":
					p, e := control.PrepareBaseline("/synthetic/subject.json", []byte("baseline"))
					if e != nil {
						t.Fatal(e)
					}
					if _, e := p.Publish(); e != nil {
						t.Fatal(e)
					}
				case "Missing":
					if _, e := control.WriteMissing("/synthetic/subject.json", strictjson.Array{"id"}); e != nil {
						t.Fatal(e)
					}
				case "Record":
					if _, e := control.Write(Record{SubjectFilePath: "/synthetic/subject.json"}); e != nil {
						t.Fatal(e)
					}
				}
				root := filepath.Join(t.TempDir(), "store")
				st, err := New(root)
				if err != nil {
					t.Fatal(err)
				}
				var events []string
				st.io = &fileIO{rename: func(a, b string) error {
					events = append(events, "rename")
					if at == "rename" {
						return errors.New("injected rename")
					}
					return os.Rename(a, b)
				}, createTemp: func(dir, prefix string) (privateFile, error) {
					events = append(events, "create")
					if at == "create" {
						return nil, errors.New("injected create")
					}
					f, err := os.CreateTemp(dir, prefix)
					if err != nil {
						return nil, err
					}
					return failingFile{f, at, &events}, nil
				}, syncDirectory: func(path string) error {
					events = append(events, "directory_sync")
					if at == "directory_sync" {
						return errors.New("injected directory_sync")
					}
					return syncDirectory(path)
				}}
				const subject = "/synthetic/subject.json"
				switch operation {
				case "Baseline":
					var p *PreparedBaseline
					p, err = st.PrepareBaseline(subject, []byte("baseline"))
					if err == nil {
						_, err = p.Publish()
					}
				case "Missing":
					_, err = st.WriteMissing(subject, strictjson.Array{"id"})
				case "Record":
					_, err = st.Write(Record{SubjectFilePath: subject})
				}
				if err == nil || !containsFault(err, "injected "+at) {
					t.Fatalf("events=%v err=%v", events, err)
				}
				want := []string{"create"}
				switch at {
				case "chmod":
					want = append(want, "chmod", "close")
				case "write":
					want = append(want, "chmod", "write", "close")
				case "sync", "close":
					want = append(want, "chmod", "write", "sync", "close")
				case "rename":
					want = append(want, "chmod", "write", "sync", "close", "rename")
				case "directory_sync":
					want = append(want, "chmod", "write", "sync", "close")
					if operation != "Baseline" {
						want = append(want, "rename")
					}
					want = append(want, "directory_sync")
				}
				if !reflect.DeepEqual(events, want) {
					t.Fatal(events, want)
				}
				if at != "directory_sync" {
					for _, sub := range []string{"baselines", "missing"} {
						files, e := filepath.Glob(filepath.Join(keyDirectory(root, subject), sub, "*.json"))
						if e != nil || len(files) != 0 {
							t.Fatal(files, e)
						}
					}
				}
			})
		}
	}
}
func containsFault(err error, want string) bool {
	for err != nil {
		if err.Error() == want {
			return true
		}
		if joined, ok := err.(interface{ Unwrap() []error }); ok {
			for _, e := range joined.Unwrap() {
				if containsFault(e, want) {
					return true
				}
			}
			return false
		}
		err = errors.Unwrap(err)
	}
	return false
}
func TestPR17PublicationFailures(t *testing.T) {
	// QE17: link failure leaves the baseline unpublished, whereas cleanup and directory-sync failures leave it in use.
	for _, at := range []string{"link", "remove", "directory_sync"} {
		t.Run(at, func(t *testing.T) {
			st, err := New(filepath.Join(t.TempDir(), "store"))
			if err != nil {
				t.Fatal(err)
			}
			st.io = &fileIO{link: func(a, b string) error {
				if at == "link" {
					return errors.New("injected link")
				}
				return os.Link(a, b)
			}, remove: func(p string) error {
				if at == "remove" {
					return errors.New("injected remove")
				}
				return os.Remove(p)
			}, syncDirectory: func(p string) error {
				if at == "directory_sync" {
					return errors.New("injected directory_sync")
				}
				return syncDirectory(p)
			}}
			prepared, err := st.PrepareBaseline("/synthetic/subject.json", []byte("baseline"))
			if err != nil {
				t.Fatal(err)
			}
			used, err := prepared.Publish()
			if used != (at != "link") || err == nil {
				t.Fatal(used, err)
			}
			if at == "link" {
				if !containsFault(err, "injected link") || !strings.Contains(err.Error(), prepared.temporary) {
					t.Fatal(err)
				}
				if _, e := os.Lstat(prepared.path); !os.IsNotExist(e) {
					t.Fatal(e)
				}
			} else {
				data, e := os.ReadFile(prepared.path)
				if e != nil || string(data) != "baseline" {
					t.Fatal(string(data), e)
				}
			}
		})
	}
}
func TestPR17CrashBeforeLink(t *testing.T) {
	// QE17, QE4: a committed record with only a prepared baseline leaves the previous baseline selected.
	root := filepath.Join(t.TempDir(), "store")
	st, err := New(root)
	if err != nil {
		t.Fatal(err)
	}
	const subject = "/synthetic/subject.json"
	doc := boundaryDocument(t)
	doc["subject_file_path"] = subject
	prepared, err := st.PrepareBaseline(subject, strictjson.Write(doc))
	if err != nil {
		t.Fatal(err)
	}
	if _, err := prepared.Publish(); err != nil {
		t.Fatal(err)
	}
	doc["created_at"] = "2026-11-29T12:00:00Z"
	if _, err := st.PrepareBaseline(subject, strictjson.Write(doc)); err != nil {
		t.Fatal(err)
	}
	record, err := st.Write(Record{SubjectFilePath: subject, Request: "anchor", ExitCode: 0})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(record); err != nil {
		t.Fatal(err)
	}
	got, err := ReadBaseline(root, subject)
	if err != nil || got["created_at"] != "2026-11-20T09:00:00Z" {
		t.Fatal(got, err)
	}
}

func TestPR17PrivateLayout(t *testing.T) {
	// QE17: both child directories are private and all artifacts stay under the durable subject key.
	subject := filepath.Join(t.TempDir(), "subject.json")
	for _, kind := range []string{"baselines", "missing"} {
		t.Run(kind, func(t *testing.T) {
			root := filepath.Join(t.TempDir(), "store")
			st, err := New(root)
			if err != nil {
				t.Fatal(err)
			}
			write := func() error {
				if kind == "missing" {
					_, err := st.WriteMissing(subject, strictjson.Array{"id"})
					return err
				}
				p, err := st.PrepareBaseline(subject, []byte("baseline"))
				if err != nil {
					return err
				}
				_, err = p.Publish()
				return err
			}
			if err := write(); err != nil {
				t.Fatal("positive control", err)
			}
			dir := filepath.Join(root, fmt.Sprintf("%x", sha256.Sum256([]byte(subject))), kind)
			for _, path := range []string{root, filepath.Dir(dir), dir} {
				info, err := os.Stat(path)
				if err != nil || info.Mode().Perm() != 0700 {
					t.Fatal(path, info, err)
				}
			}
			files, err := os.ReadDir(dir)
			if err != nil || len(files) != 1 {
				t.Fatal(files, err)
			}
			info, err := os.Stat(filepath.Join(dir, files[0].Name()))
			if err != nil || info.Mode().Perm() != 0600 {
				t.Fatal(info, err)
			}
			if err := os.Chmod(dir, 0755); err != nil {
				t.Fatal(err)
			}
			if err := write(); err == nil || err.Error() != "store directory must have mode 0700" {
				t.Fatal(err)
			}
		})
	}
}

func TestPR17PublicationCollision(t *testing.T) {
	// QE17: an existing destination is accepted only as a private regular file holding the same bytes.
	for _, kind := range []string{"Directory", "Link", "Bytes", "Mode"} {
		t.Run(kind, func(t *testing.T) {
			st, err := New(filepath.Join(t.TempDir(), "store"))
			if err != nil {
				t.Fatal(err)
			}
			p, err := st.PrepareBaseline("/synthetic/subject.json", []byte("baseline"))
			if err != nil {
				t.Fatal(err)
			}
			if used, err := p.Publish(); err != nil || !used {
				t.Fatal("positive control", used, err)
			}
			p, err = st.PrepareBaseline("/synthetic/subject.json", []byte("baseline"))
			if err != nil {
				t.Fatal(err)
			}
			if err := os.Remove(p.path); err != nil {
				t.Fatal(err)
			}
			want := "existing baseline is not a private regular file"
			switch kind {
			case "Directory":
				if err := os.Mkdir(p.path, 0700); err != nil {
					t.Fatal(err)
				}
			case "Link":
				if err := os.Symlink(p.temporary, p.path); err != nil {
					t.Fatal(err)
				}
			case "Bytes":
				if err := os.WriteFile(p.path, []byte("wrong"), 0600); err != nil {
					t.Fatal(err)
				}
				want = "existing baseline has different bytes"
			case "Mode":
				if err := os.WriteFile(p.path, []byte("baseline"), 0644); err != nil {
					t.Fatal(err)
				}
			}
			used, err := p.Publish()
			if used || err == nil || !containsFault(err, want) {
				t.Fatal(used, err)
			}
			data, err := os.ReadFile(p.temporary)
			if err != nil || string(data) != "baseline" {
				t.Fatal(string(data), err)
			}
		})
	}
}
