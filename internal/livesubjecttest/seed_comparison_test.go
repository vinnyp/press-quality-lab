package livesubjecttest

import (
	"bytes"
	"context"
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"sort"
	"testing"
	"time"

	"github.com/vinnyp/press-quality-lab/internal/fakeapi"
	"github.com/vinnyp/press-quality-lab/internal/formtest"
	"github.com/vinnyp/press-quality-lab/internal/kitpath"
)

// TestSeedComparison records both observations, including differences, for U5's
// corpus migration. It is opt-in because this is an audit, not an equality claim.
func TestSeedComparison(t *testing.T) {
	destination := os.Getenv("PQL_SEED_COMPARISON")
	if destination == "" {
		t.Skip("set PQL_SEED_COMPARISON to an external report file")
	}
	raw, err := os.ReadFile(kitpath.Resolve(".", kitpath.Certified) + "/subjects/live-forms.json")
	if err != nil {
		t.Fatal(err)
	}
	var forms map[string]string
	if err := json.Unmarshal(raw, &forms); err != nil {
		t.Fatal(err)
	}
	names := make([]string, 0, len(forms))
	for name := range forms {
		names = append(names, name)
	}
	sort.Strings(names)
	seed, err := os.ReadFile("../../testdata/live-subject/assets/empty-store/.local/share/live-subject/store.json")
	if err != nil {
		t.Fatal(err)
	}
	report, err := os.Create(destination)
	if err != nil {
		t.Fatal(err)
	}
	defer func() {
		if err := report.Close(); err != nil {
			t.Error(err)
		}
	}()
	type observation struct {
		Stdout   string  `json:"stdout"`
		Exit     int     `json:"exit"`
		Store    *string `json:"store"`
		TimedOut bool    `json:"timed_out"`
	}
	commands := [][]string{{"list"}, {"list", "--local"}, {"get", "a"}, {"search", "--query=mbe"}, {"count"}, {"sync"}, {"create", "--grade=pql-seed-audit"}}
	for _, name := range names {
		t.Run(name, func(t *testing.T) {
			binary := formtest.BuildLive(t, name)
			for _, args := range commands {
				results := make([]observation, 2)
				for i := range results {
					home := t.TempDir()
					path := filepath.Join(home, ".local/share/live-subject/store.json")
					if i == 1 {
						if err := os.MkdirAll(filepath.Dir(path), 0700); err != nil {
							t.Fatal(err)
						}
						if err := os.WriteFile(path, seed, 0600); err != nil {
							t.Fatal(err)
						}
					}
					c := config(t)
					server := fakeapi.Start(t, c, false)
					ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
					cmd := exec.CommandContext(ctx, binary, args...)
					cmd.Env = environment(map[string]string{"HOME": home, "XDG_DATA_HOME": filepath.Join(home, ".local/share"), "LIVE_SUBJECT_BASE_URL": server.URL + "/api", "LIVE_SUBJECT_API_KEY": c.Credential.Key, "LIVE_SUBJECT_ACCOUNT_HOME": t.TempDir()})
					var out bytes.Buffer
					cmd.Stdout = &out
					runErr := cmd.Run()
					results[i].Stdout = out.String()
					results[i].Exit = cmd.ProcessState.ExitCode()
					results[i].TimedOut = ctx.Err() != nil
					cancel()
					if runErr != nil && results[i].Exit == 0 {
						t.Fatal(runErr)
					}
					stored, readErr := os.ReadFile(path)
					if readErr == nil {
						value := string(stored)
						results[i].Store = &value
					} else if !os.IsNotExist(readErr) {
						t.Fatal(readErr)
					}
				}
				sameStore := results[0].Store == nil && results[1].Store == nil || results[0].Store != nil && results[1].Store != nil && *results[0].Store == *results[1].Store
				differs := results[0].Stdout != results[1].Stdout || results[0].Exit != results[1].Exit || !sameStore || results[0].TimedOut != results[1].TimedOut
				row := map[string]any{"form": name, "command": args, "missing": results[0], "seeded": results[1], "differs": differs}
				if err := json.NewEncoder(report).Encode(row); err != nil {
					t.Fatal(err)
				}
			}
		})
	}
}
