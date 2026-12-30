package formtest

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func offlineSource(t *testing.T) string {
	t.Helper()
	root, err := filepath.Abs("../../testdata/offline-subject")
	if err != nil {
		t.Fatal(err)
	}
	return root
}

func TestOfflineAudit(t *testing.T) {
	if err := CheckOfflineAudit(offlineSource(t)); err != nil {
		t.Fatal(err)
	}
}

func TestOfflineAuditMutations(t *testing.T) {
	run := formRunner(t, 28)
	for _, tc := range []struct {
		name, source, want string
		digest             bool
	}{
		{"new", "package main\n", "not listed", false},
		{"missing", "", "listed but absent", false},
		{"assembly", "// assembly\n", "file kind forbidden", true},
		{"byte", "package main\n", "digest differs", false},
		{"dial", "package main\nvar _ = `192.0.2.1:80`\n", "non-loopback address", true},
		{"shell", "package main\nvar _ = `sh -c \"cat /etc/passwd\"`\n", "unlisted sensitive literal", true},
		{"bare_ip", "package main\nvar _ = `192.0.2.1`\n", "non-loopback address", true},
		{"url", "package main\nvar _ = `https://example.com/path`\n", "non-loopback address", true},
		{"tempdir", "package main\nimport x \"os\"\nvar _ = x.TempDir\n", "forbidden os.TempDir", true},
		{"home", "package main\nimport x \"os\"\nvar _ = x.UserHomeDir\n", "forbidden os.UserHomeDir", true},
		{"tempdir_dot", "package main\nimport . \"os\"\nvar _ = TempDir\n", "forbidden os.TempDir", true},
		{"userhomedir_dot", "package main\nimport . \"os\"\nvar _ = UserHomeDir\n", "forbidden os.UserHomeDir", true},
		{"startprocess", "package main\nimport x \"os\"\nvar _ = x.StartProcess\n", "forbidden os.StartProcess", true},
		{"startprocess_dot", "package main\nimport . \"os\"\nvar _ = StartProcess\n", "forbidden os.StartProcess", true},
		{"findprocess", "package main\nimport x \"os\"\nvar _ = x.FindProcess\n", "forbidden os.FindProcess", true},
		{"findprocess_dot", "package main\nimport . \"os\"\nvar _ = FindProcess\n", "forbidden os.FindProcess", true},
		{"userconfigdir", "package main\nimport x \"os\"\nvar _ = x.UserConfigDir\n", "forbidden os.UserConfigDir", true},
		{"userconfigdir_dot", "package main\nimport . \"os\"\nvar _ = UserConfigDir\n", "forbidden os.UserConfigDir", true},
		{"usercachedir", "package main\nimport x \"os\"\nvar _ = x.UserCacheDir\n", "forbidden os.UserCacheDir", true},
		{"usercachedir_dot", "package main\nimport . \"os\"\nvar _ = UserCacheDir\n", "forbidden os.UserCacheDir", true},
		{"extra_syso", "// foreign source\n", "file kind forbidden", true},
		{"extra_c", "// foreign source\n", "file kind forbidden", true},
		{"extra_txt", "// foreign source\n", "file kind forbidden", true},
		{"extra_S", "// foreign source\n", "file kind forbidden", true},
		{"symlink", "package main\n", "symlink", true},
		{"linkname", "package main\n//go:linkname x y\n", "go:linkname forbidden", true},
		{"cgo", "package main\nimport \"C\"\n", "cgo forbidden", true},
		{"alias", "package main\nimport e \"os/exec\"\nvar _ = e.Command\n", "unlisted sensitive import os/exec", true},
	} {
		run(tc.name, true, func(t *testing.T) {
			dir := filepath.Join(t.TempDir(), "subject")
			if err := os.CopyFS(dir, os.DirFS(offlineSource(t))); err != nil {
				t.Fatal(err)
			}
			if err := CheckOfflineAudit(dir); err != nil {
				t.Fatal(err)
			}
			if tc.name == "byte" {
				tc.source = string(read(t, filepath.Join(dir, "form_known_good.go"))) + "\n"
			}
			name := "form_known_good.go"
			if tc.name == "dial" {
				name = "decoy_forms.go"
				tc.source = strings.Replace(string(read(t, filepath.Join(dir, name))), "127.0.0.1:47391", "192.0.2.1:80", 1)
			}
			if tc.name == "shell" {
				name = "decoy_forms.go"
				tc.source = strings.Replace(string(read(t, filepath.Join(dir, name))), "printf ran > child-ran", "cat /etc/passwd", 1)
			}
			if strings.HasPrefix(tc.name, "extra_") {
				name = strings.Replace(tc.name, "extra_", "extra.", 1)
			}
			if tc.name == "assembly" {
				name = "extra.s"
			}
			if tc.name == "missing" {
				if err := os.Remove(filepath.Join(dir, name)); err != nil {
					t.Fatal(err)
				}
				err := CheckOfflineAudit(dir)
				if err == nil || !strings.Contains(err.Error(), tc.want) {
					t.Fatalf("want %q, got %v", tc.want, err)
				}
				return
			}
			if tc.name == "new" {
				name = "new.go"
			}
			if err := os.WriteFile(filepath.Join(dir, name), []byte(tc.source), 0600); err != nil {
				t.Fatal(err)
			}
			if tc.digest {
				var entries map[string]auditEntry
				if err := json.Unmarshal(read(t, filepath.Join(dir, "audited.json")), &entries); err != nil {
					t.Fatal(err)
				}
				e := entries[name]
				e.SHA256 = hash([]byte(tc.source))
				entries[name] = e
				b, err := json.Marshal(entries)
				if err != nil {
					t.Fatal(err)
				}
				if err := os.WriteFile(filepath.Join(dir, "audited.json"), b, 0600); err != nil {
					t.Fatal(err)
				}
			}
			if tc.name == "symlink" {
				target := filepath.Join(t.TempDir(), "source.go")
				if err := os.WriteFile(target, []byte(tc.source), 0600); err != nil {
					t.Fatal(err)
				}
				if err := os.Remove(filepath.Join(dir, name)); err != nil {
					t.Fatal(err)
				}
				if err := os.Symlink(target, filepath.Join(dir, name)); err != nil {
					t.Fatal(err)
				}
			}
			err := CheckOfflineAudit(dir)
			if err == nil || !strings.Contains(err.Error(), tc.want) {
				t.Fatalf("want %q, got %v", tc.want, err)
			}
			t.Log(err)
		})
	}
}
