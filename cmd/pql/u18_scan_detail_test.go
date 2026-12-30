package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/vinnyp/press-quality-lab/internal/livecapture"
	"github.com/vinnyp/press-quality-lab/internal/relaywire"
	"github.com/vinnyp/press-quality-lab/internal/strictjson"
)

func TestU18ScanDetailCapture(t *testing.T) {
	for _, name := range []string{"Store", "Unreadable", "OutsideLink", "Stream", "Request"} {
		t.Run(name, func(t *testing.T) {
			c := newKeyLeakCollector(relaywire.Config{}, nil)
			workspace, home := keyLeakTestHome(t)
			want := ""
			switch name {
			case "Store":
				if err := os.WriteFile(filepath.Join(home, "store"), []byte("large"), 0600); err != nil {
					t.Fatal(err)
				}
				c.home(home, strictjson.Object{"store_max_bytes": strictjson.Number("5")}, "store", nil, relaywire.Config{}, workspace)
				if c.result().ScanBound {
					t.Fatal("at-limit control failed")
				}
				c.home(home, strictjson.Object{"store_max_bytes": strictjson.Number("4")}, "store", nil, relaywire.Config{}, workspace)
				want = "store_max_bytes bound reached"
			case "Unreadable":
				path := filepath.Join(home, "entry")
				if err := os.WriteFile(path, []byte("value"), 0600); err != nil {
					t.Fatal(err)
				}
				c.home(home, strictjson.Object{}, "", nil, relaywire.Config{}, workspace)
				if c.result().ScanBound {
					t.Fatal("readable control failed")
				}
				if err := os.Chmod(path, 0000); err != nil {
					t.Fatal(err)
				}
				c.home(home, strictjson.Object{}, "", nil, relaywire.Config{}, workspace)
				want = "entry could not be read"
			case "OutsideLink":
				if err := os.Symlink("../outside", filepath.Join(home, "link")); err != nil {
					t.Fatal(err)
				}
				c.home(home, strictjson.Object{}, "", nil, relaywire.Config{}, workspace)
				want = "link target is outside the home"
			case "Stream":
				c.text("mcp_result", []byte("value"), false, false)
				if c.result().ScanBound {
					t.Fatal("whole stream control failed")
				}
				c.text("mcp_result", []byte("value"), true, false)
				want = "mcp_result: kept stream or result byte bound reached"
			case "Request":
				source := &liveCommandSource{keyLeaks: c, final: livecapture.RelayStoreResult{ScanBound: true}}
				source.closeOnce.Do(func() {})
				facts, err := source.KeyLeakEvidence()
				if err != nil {
					t.Fatal(err)
				}
				if !facts.ScanBound || !strings.Contains(strings.Join(facts.ScanDetails, "\n"), "subject request could not be read in full") {
					t.Fatal(facts)
				}
				return
			}
			facts := c.result()
			if !facts.ScanBound || !strings.Contains(strings.Join(facts.ScanDetails, "\n"), want) {
				t.Fatalf("%+v want %s", facts, want)
			}
		})
	}
}
