// Package settings imports Electron preferences once and saves Go preferences
// separately. An invalid saved host survives unrelated preference changes.
package settings

import (
	"encoding/json"
	"errors"
	"os"
	"path/filepath"

	"github.com/goodmorningkay/fixlinks/internal/links"
)

const (
	FileName       = "config-go.json"
	legacyFileName = "config.json"
)

// Config contains the effective settings. Pause is local to the current session.
type Config struct {
	AutomaticUpdates bool `json:"automaticUpdates"`
	RunAtLogin       bool `json:"runAtLogin"`
	links.Options
}

func defaults() Config {
	return Config{AutomaticUpdates: true, RunAtLogin: true, Options: links.Defaults()}
}

// Store belongs to the UI thread. It updates the active settings only after
// the corresponding file has been saved.
type Store struct {
	path           string
	current        Config
	preservedHosts json.RawMessage
}

func (s *Store) Current() Config    { return s.current }
func (s *Store) InvalidHosts() bool { return s.preservedHosts != nil }

// The outer targetHosts field takes priority over Config.Options.TargetHosts
// in encoding/json. Decode the rest of the preferences even if a host is invalid.
type diskConfig struct {
	Config
	RawHosts json.RawMessage `json:"targetHosts"`
}

// Open reads the Go profile first. On the first run, import the old file
// without writing to it so the user can still return to Electron.
func Open(dir string) (*Store, error) {
	path := filepath.Join(dir, FileName)
	data, err := os.ReadFile(path)
	firstRun := errors.Is(err, os.ErrNotExist)
	if firstRun {
		data, err = os.ReadFile(filepath.Join(dir, legacyFileName))
		if errors.Is(err, os.ErrNotExist) {
			data, err = []byte("{}"), nil
		}
	}
	if err != nil {
		return nil, err
	}

	disk := diskConfig{Config: defaults()}
	if err := json.Unmarshal(data, &disk); err != nil {
		return nil, err
	}
	s := &Store{path: path, current: disk.Config}
	if disk.RawHosts != nil {
		s.loadHosts(disk.RawHosts)
	}
	if firstRun {
		if err := s.commit(s.current, s.preservedHosts); err != nil {
			return nil, err
		}
	}
	return s, nil
}

// Start with defaults. Apply each valid entry independently. Missing entries
// are fine. Keep the whole original map if any supplied entry needs repair.
func (s *Store) loadHosts(data json.RawMessage) {
	var values map[string]json.RawMessage
	if json.Unmarshal(data, &values) != nil || values == nil {
		s.preservedHosts = data
		return
	}
	hosts := &s.current.TargetHosts
	fields := map[string]*string{
		"instagram": &hosts.Instagram,
		"twitter":   &hosts.Twitter,
		"tiktok":    &hosts.TikTok,
	}
	for key, field := range fields {
		raw, exists := values[key]
		if !exists {
			continue
		}
		var input string
		if json.Unmarshal(raw, &input) != nil {
			s.preservedHosts = data
			continue
		}
		host, valid := links.NormalizeHost(input)
		if !valid {
			s.preservedHosts = data
			continue
		}
		*field = host
	}
}

// SaveSwitches cannot overwrite a destination, including a malformed value.
func (s *Store) SaveSwitches(next Config) error {
	next.TargetHosts = s.current.TargetHosts
	return s.commit(next, s.preservedHosts)
}

// SaveHosts replaces all three destinations together after validation.
func (s *Store) SaveHosts(hosts links.Hosts) error {
	for _, value := range []*string{&hosts.Instagram, &hosts.Twitter, &hosts.TikTok} {
		host, ok := links.NormalizeHost(*value)
		if !ok {
			return errors.New("invalid destination hostname")
		}
		*value = host
	}
	next := s.current
	next.TargetHosts = hosts
	return s.commit(next, nil)
}

func (s *Store) commit(next Config, preserved json.RawMessage) error {
	var value any = next
	if preserved != nil {
		value = diskConfig{Config: next, RawHosts: preserved}
	}
	data, err := json.MarshalIndent(value, "", "  ")
	if err != nil {
		return err
	}
	if err := replaceFile(s.path, append(data, '\n')); err != nil {
		return err
	}
	s.current = next
	s.preservedHosts = preserved
	return nil
}

// Write beside the old file so the final rename stays on the same volume.
func replaceFile(path string, data []byte) error {
	dir := filepath.Dir(path)
	if err := os.MkdirAll(dir, 0700); err != nil {
		return err
	}
	file, err := os.CreateTemp(dir, ".config-*.tmp")
	if err != nil {
		return err
	}
	defer os.Remove(file.Name())
	if _, err := file.Write(data); err != nil {
		file.Close()
		return err
	}
	if err := file.Sync(); err != nil {
		file.Close()
		return err
	}
	if err := file.Close(); err != nil {
		return err
	}
	return os.Rename(file.Name(), path)
}
