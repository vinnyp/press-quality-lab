package unconfined

import (
	"fmt"
	"os"
	"os/user"
	"sort"
	"strconv"

	"github.com/vinnyp/press-quality-lab/internal/throwaway"
)

func userHome() (string, error) { return accountHomeFrom(user.LookupId) }

func accountHomeFrom(lookup func(string) (*user.User, error)) (string, error) {
	u, err := lookup(strconv.Itoa(os.Getuid()))
	if err != nil {
		return "", fmt.Errorf("real_home_unreadable: account lookup: %w", err)
	}
	if u.HomeDir == "" {
		return "", fmt.Errorf("real_home_unreadable: account has no home")
	}
	return u.HomeDir, nil
}

// Guard records both real homes before any subject starts, in either mode.
// Changes must be read after the last process and before the judge is called.
type Guard struct {
	homes   []string
	store   string
	configs []string
	before  []throwaway.LiveMetadataSet
}

func NewGuard(store string, configs []string, accountHome string) (*Guard, error) {
	account, err := accountDirectory(accountHome)
	if err != nil {
		return nil, err
	}
	return guardAt([]string{os.Getenv("HOME"), account}, store, configs)
}
func guardAt(homes []string, store string, configs []string) (*Guard, error) {
	g := &Guard{homes: append([]string(nil), homes...), store: store, configs: append([]string(nil), configs...)}
	for _, home := range g.homes {
		m, err := throwaway.RealHomeMetadata(home, store, configs)
		if err != nil {
			return nil, err
		}
		names := make([]string, 0, len(m))
		for name := range m {
			names = append(names, name)
		}
		sort.Strings(names)
		for _, name := range names {
			if m[name].Unreadable {
				return nil, fmt.Errorf("real_home_unreadable: %s", name)
			}
		}
		g.before = append(g.before, m)
	}
	return g, nil
}

// Changes names paths relative to their home, including unreadable metadata.
// No grade or check outcome is decided here.
func (g *Guard) Changes() ([]string, error) {
	changed := map[string]bool{}
	for i, home := range g.homes {
		after, err := throwaway.RealHomeMetadata(home, g.store, g.configs)
		if err != nil {
			return nil, err
		}
		before := g.before[i]
		for n, a := range after {
			b, ok := before[n]
			if !ok || a.Unreadable || b.Unreadable || a != b {
				changed[n] = true
			}
		}
		for n := range before {
			if _, ok := after[n]; !ok {
				changed[n] = true
			}
		}
	}
	names := make([]string, 0, len(changed))
	for n := range changed {
		names = append(names, n)
	}
	sort.Strings(names)
	return names, nil
}
