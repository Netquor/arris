// Package config holds the candidate configuration, the last saved
// configuration, and the resumable session, all under the user's config dir.
package config

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"

	"github.com/Netquor/arris/internal/gateway"
)

// Wifi is the staged or saved shape of one network. Every field is a pointer so
// "not staged" and "staged to false" stay distinguishable.
type Wifi struct {
	SSID       *string `json:"ssid,omitempty"`
	Security   *string `json:"security,omitempty"`
	Passphrase *string `json:"passphrase,omitempty"`
	Broadcast  *bool   `json:"broadcast,omitempty"`
	WMM        *bool   `json:"wmm,omitempty"`
	Enabled    *bool   `json:"enabled,omitempty"`
}

// Config is a tree of staged or saved values.
type Config struct {
	Device string          `json:"device,omitempty"`
	Wifi   map[string]Wifi `json:"wifi,omitempty"`
}

// Empty reports whether nothing is staged.
func (c *Config) Empty() bool {
	if c == nil {
		return true
	}
	for _, w := range c.Wifi {
		if w.any() {
			return false
		}
	}
	return true
}

// Len counts staged fields, not networks.
func (c *Config) Len() int {
	if c == nil {
		return 0
	}
	n := 0
	for _, w := range c.Wifi {
		n += w.fieldCount()
	}
	return n
}

// Networks lists the networks that carry at least one staged field.
func (c *Config) Networks() []string {
	if c == nil {
		return nil
	}
	var keys []string
	for key, w := range c.Wifi {
		if w.any() {
			keys = append(keys, key)
		}
	}
	sort.Strings(keys)
	return keys
}

func (w Wifi) any() bool { return w.fieldCount() > 0 }

func (w Wifi) fieldCount() int {
	n := 0
	for _, set := range []bool{
		w.SSID != nil, w.Security != nil, w.Passphrase != nil,
		w.Broadcast != nil, w.WMM != nil, w.Enabled != nil,
	} {
		if set {
			n++
		}
	}
	return n
}

// Fields lists the field names the CLI accepts for a network.
var Fields = []string{"ssid", "security", "passphrase", "broadcast", "wmm", "enabled"}

// Set stages one field.
func (c *Config) Set(network, field, value string) error {
	if c.Wifi == nil {
		c.Wifi = map[string]Wifi{}
	}
	w := c.Wifi[network]

	switch field {
	case "ssid":
		if err := gateway.ValidateSSID(value); err != nil {
			return err
		}
		w.SSID = &value
	case "security":
		mode, ok := gateway.ParseSecurity(value)
		if !ok {
			return fmt.Errorf("unknown security mode %q (use %s)", value, strings.Join(gateway.SecurityModes, ", "))
		}
		w.Security = &mode
	case "passphrase":
		if len(value) < 8 || len(value) > 63 {
			return errors.New("passphrase must be 8 to 63 characters")
		}
		w.Passphrase = &value
	case "broadcast", "wmm", "enabled":
		on, err := parseSwitch(value)
		if err != nil {
			return err
		}
		switch field {
		case "broadcast":
			w.Broadcast = &on
		case "wmm":
			w.WMM = &on
		case "enabled":
			w.Enabled = &on
		}
	default:
		return fmt.Errorf("unknown field %q (use %s)", field, strings.Join(Fields, ", "))
	}

	c.Wifi[network] = w
	return nil
}

// Unset removes one staged field.
func (c *Config) Unset(network, field string) error {
	if c == nil || c.Wifi == nil {
		return errors.New("nothing is staged")
	}
	w, ok := c.Wifi[network]
	if !ok {
		return fmt.Errorf("nothing staged for %s", network)
	}
	switch field {
	case "ssid":
		w.SSID = nil
	case "security":
		w.Security = nil
	case "passphrase":
		w.Passphrase = nil
	case "broadcast":
		w.Broadcast = nil
	case "wmm":
		w.WMM = nil
	case "enabled":
		w.Enabled = nil
	default:
		return fmt.Errorf("unknown field %q", field)
	}
	if w.any() {
		c.Wifi[network] = w
	} else {
		delete(c.Wifi, network)
	}
	return nil
}

// Merge lays staged values over a live state, which is what commit applies.
func Merge(live gateway.WifiState, staged Wifi) gateway.WifiState {
	out := live
	if staged.SSID != nil {
		out.SSID = *staged.SSID
	}
	if staged.Security != nil {
		out.Security = *staged.Security
	}
	if staged.Passphrase != nil {
		out.Passphrase = *staged.Passphrase
	}
	if staged.Broadcast != nil {
		out.Broadcast = *staged.Broadcast
	}
	if staged.WMM != nil {
		out.WMM = *staged.WMM
	}
	if staged.Enabled != nil {
		out.Enabled = *staged.Enabled
	}
	return out
}

func parseSwitch(value string) (bool, error) {
	switch strings.ToLower(strings.TrimSpace(value)) {
	case "on", "true", "yes", "enable", "enabled":
		return true, nil
	case "off", "false", "no", "disable", "disabled":
		return false, nil
	}
	return false, fmt.Errorf("expected on or off, got %q", value)
}

// Store is the on-disk state directory.
type Store struct {
	Dir string
}

// Open locates the state directory, creating it if needed.
func Open() (*Store, error) {
	base, err := os.UserConfigDir()
	if err != nil {
		return nil, err
	}
	dir := filepath.Join(base, "arris")
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return nil, err
	}
	return &Store{Dir: dir}, nil
}

// SessionPath is where the resumable session lives.
func (s *Store) SessionPath() string { return filepath.Join(s.Dir, "session.json") }

// CandidatePath is where staged changes live.
func (s *Store) CandidatePath() string { return filepath.Join(s.Dir, "candidate.json") }

// SavedPath is where `save` writes the running configuration.
func (s *Store) SavedPath() string { return filepath.Join(s.Dir, "config.json") }

// LoadCandidate reads staged changes; a missing file is an empty candidate.
func (s *Store) LoadCandidate() (*Config, error) {
	cfg := &Config{}
	err := readJSON(s.CandidatePath(), cfg)
	if errors.Is(err, os.ErrNotExist) {
		return cfg, nil
	}
	return cfg, err
}

// SaveCandidate writes staged changes; an empty candidate removes the file.
func (s *Store) SaveCandidate(cfg *Config) error {
	if cfg.Empty() {
		return s.remove(s.CandidatePath())
	}
	return writeJSON(s.CandidatePath(), cfg, 0o600)
}

// LoadSession reads a resumable session.
func (s *Store) LoadSession() (gateway.State, bool) {
	var st gateway.State
	if err := readJSON(s.SessionPath(), &st); err != nil {
		return gateway.State{}, false
	}
	return st, st.CSRF != ""
}

// SaveSession writes the session so a later invocation can resume it.
func (s *Store) SaveSession(st gateway.State) error {
	if st.CSRF == "" || len(st.Cookies) == 0 {
		return s.remove(s.SessionPath())
	}
	return writeJSON(s.SessionPath(), st, 0o600)
}

// ClearSession forgets the session.
func (s *Store) ClearSession() error { return s.remove(s.SessionPath()) }

// LoadSaved reads the last saved configuration.
func (s *Store) LoadSaved() (*Config, error) {
	cfg := &Config{}
	err := readJSON(s.SavedPath(), cfg)
	if errors.Is(err, os.ErrNotExist) {
		return cfg, nil
	}
	return cfg, err
}

// SaveRunning writes a snapshot of the running configuration.
func (s *Store) SaveRunning(cfg *Config) error {
	return writeJSON(s.SavedPath(), cfg, 0o600)
}

func (s *Store) remove(path string) error {
	err := os.Remove(path)
	if errors.Is(err, os.ErrNotExist) {
		return nil
	}
	return err
}

func readJSON(path string, into any) error {
	data, err := os.ReadFile(path)
	if err != nil {
		return err
	}
	return json.Unmarshal(data, into)
}

func writeJSON(path string, value any, perm os.FileMode) error {
	data, err := json.MarshalIndent(value, "", "  ")
	if err != nil {
		return err
	}
	data = append(data, '\n')
	tmp := path + ".tmp"
	if err := os.WriteFile(tmp, data, perm); err != nil {
		return err
	}
	return os.Rename(tmp, path)
}
