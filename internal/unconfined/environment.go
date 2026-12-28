// Package unconfined collects live and replay process facts without confinement.
package unconfined

import (
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"sort"
	"strings"
)

// Settings are runtime values, separate from identity and plan preimages.
type Settings struct {
	// Offline selects QH12 and rejects live-only runtime settings.
	Offline                                 bool
	Home                                    string
	StoreName, StorePath, BaseName, BaseURL string
	Declared                                map[string]string
	Credentials                             map[string]string
	NeedsCredential                         bool
	AccountHome                             string
	realUID                                 func() int
}

func reserved(name string) bool {
	switch strings.ToUpper(name) {
	case "HTTP_PROXY", "HTTPS_PROXY", "ALL_PROXY", "NO_PROXY":
		return true
	}
	if strings.HasPrefix(name, "LD_") || strings.HasPrefix(name, "DYLD_") || strings.HasPrefix(name, "PQL_") {
		return true
	}
	switch name {
	case "HOME", "XDG_CONFIG_HOME", "XDG_DATA_HOME", "XDG_CACHE_HOME", "XDG_STATE_HOME", "TMPDIR", "PATH", "LANG", "LC_ALL", "TZ", "__CF_USER_TEXT_ENCODING", "SSL_CERT_FILE", "SSL_CERT_DIR", "CURL_CA_BUNDLE", "REQUESTS_CA_BUNDLE", "NODE_EXTRA_CA_CERTS", "GODEBUG", "GOFLAGS":
		return true
	}
	return false
}

func offlineReserved(name string) bool {
	switch name {
	case "HOME", "TMPDIR", "PATH", "LANG", "LC_ALL", "TZ":
		return true
	}
	return strings.HasPrefix(name, "DYLD_") || strings.HasPrefix(name, "__CF_")
}

// Environment builds QL21's table, or QH12 for Offline, from nothing.
func Environment(s Settings) ([]string, error) {
	if s.Offline && (s.StoreName != "" || s.StorePath != "" || s.BaseName != "" || s.BaseURL != "" || len(s.Credentials) > 0 || s.NeedsCredential || s.AccountHome != "") {
		return nil, fmt.Errorf("offline settings cannot contain live runtime values")
	}
	if !filepath.IsAbs(s.Home) || strings.ContainsRune(s.Home, 0) {
		return nil, fmt.Errorf("home must be absolute")
	}
	var env []string
	var reservedName func(string) bool
	if s.Offline {
		env = []string{"HOME=" + s.Home, "TMPDIR=" + filepath.Join(s.Home, ".pql-tmp") + "/", "PATH=/usr/bin:/bin", "LANG=C", "LC_ALL=C", "TZ=UTC"}
		reservedName = offlineReserved
	} else {
		env = []string{"HOME=" + s.Home, "XDG_CONFIG_HOME=" + filepath.Join(s.Home, ".config"), "XDG_DATA_HOME=" + filepath.Join(s.Home, ".local/share"), "XDG_CACHE_HOME=" + filepath.Join(s.Home, ".cache"), "XDG_STATE_HOME=" + filepath.Join(s.Home, ".local/state"), "TMPDIR=" + filepath.Join(s.Home, ".pql-tmp") + "/", "PATH=/usr/bin:/bin", "LANG=C", "LC_ALL=C", "TZ=UTC"}
		reservedName = reserved
	}
	if runtime.GOOS == "darwin" {
		env = append(env, fmt.Sprintf("__CF_USER_TEXT_ENCODING=0x%X:0x0:0x0", environmentUID(s)))
	}
	seen := map[string]bool{}
	add := func(name, value string) error {
		if name == "" || strings.ContainsAny(name, "=\x00") || strings.ContainsRune(value, 0) || seen[name] || reservedName(name) {
			return fmt.Errorf("invalid or reserved environment name %q", name)
		}
		seen[name] = true
		env = append(env, name+"="+value)
		return nil
	}
	if s.StoreName != "" {
		if err := add(s.StoreName, s.StorePath); err != nil {
			return nil, err
		}
	}
	if s.BaseName != "" {
		if err := add(s.BaseName, s.BaseURL); err != nil {
			return nil, err
		}
	}
	names := make([]string, 0, len(s.Declared))
	for n := range s.Declared {
		names = append(names, n)
	}
	sort.Strings(names)
	for _, n := range names {
		if err := add(n, s.Declared[n]); err != nil {
			return nil, err
		}
	}
	names = names[:0]
	for n := range s.Credentials {
		names = append(names, n)
	}
	sort.Strings(names)
	for _, n := range names {
		// Validate even omitted credentials: collisions reject the declaration.
		if err := add(n, s.Credentials[n]); err != nil {
			return nil, err
		}
		if !s.NeedsCredential {
			env = env[:len(env)-1]
		}
	}
	return accountEnvironment(env, s.AccountHome)
}

func environmentUID(s Settings) int {
	if s.realUID != nil {
		return s.realUID()
	}
	return os.Getuid()
}
