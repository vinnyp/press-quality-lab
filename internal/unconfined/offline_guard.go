package unconfined

import (
	"os"
	"sort"

	"github.com/vinnyp/press-quality-lab/internal/throwaway"
)

// OfflineGuard retains metadata only. Home paths stay private to this value;
// Changes returns only names relative to those homes.
type OfflineGuard struct {
	homes   []string
	store   string
	configs []string
	before  []throwaway.LiveMetadataSet
}

// NewOfflineGuard reads both real homes without refusing an unreadable first
// snapshot. An empty account override resolves the engine user's account.
func NewOfflineGuard(store string, configs []string, account string) *OfflineGuard {
	if account == "" {
		var err error
		account, err = userHome()
		if err != nil {
			// An unresolved home is unreadable, so the guard cannot confirm it.
			account = ""
		}
	}
	return offlineGuardAt([]string{os.Getenv("HOME"), account}, store, configs)
}

func offlineGuardAt(homes []string, store string, configs []string) *OfflineGuard {
	g := &OfflineGuard{homes: append([]string(nil), homes...), store: store, configs: append([]string(nil), configs...)}
	for _, home := range homes {
		g.before = append(g.before, g.read(home))
	}
	return g
}

func (g *OfflineGuard) read(home string) throwaway.LiveMetadataSet {
	m, err := throwaway.OfflineHomeMetadata(home, g.store, g.configs)
	if err != nil {
		m["."] = throwaway.LiveMetadata{Unreadable: true}
	}
	return m
}

func (g *OfflineGuard) Changes() ([]string, error) {
	changed := map[string]bool{}
	for i, home := range g.homes {
		after := g.read(home)
		for name, a := range after {
			b, ok := g.before[i][name]
			if !ok || a.Unreadable || b.Unreadable || a != b {
				changed[name] = true
			}
		}
		for name := range g.before[i] {
			if _, ok := after[name]; !ok {
				changed[name] = true
			}
		}
	}
	names := make([]string, 0, len(changed))
	for name := range changed {
		names = append(names, name)
	}
	sort.Strings(names)
	return names, nil
}
