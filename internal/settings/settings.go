// Package settings reads and saves FixLinks preferences in config.json.
package settings

import (
	"bytes"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"

	"github.com/goodmorningkay/fixlinks/internal/links"
)

const (
	FileName     = "config.json"
	betaFileName = "config-go.json"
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

// Open uses the same file as Electron. The Go beta wrote a separate file.
// If the user switched between versions, keep the most recent preferences.
func Open(dir string) (*Store, error) {
	path := filepath.Join(dir, FileName)
	betaPath := filepath.Join(dir, betaFileName)
	source := path
	beta, err := os.Stat(betaPath)
	if err != nil && !errors.Is(err, os.ErrNotExist) {
		return nil, err
	}
	if beta != nil {
		current, err := os.Stat(path)
		if err != nil && !errors.Is(err, os.ErrNotExist) {
			return nil, err
		}
		if current == nil || beta.ModTime().After(current.ModTime()) {
			source = betaPath
		}
	}

	data, err := os.ReadFile(source)
	if errors.Is(err, os.ErrNotExist) && beta == nil {
		s := &Store{path: path}
		if err := s.commit(defaults(), nil); err != nil {
			return nil, err
		}
		return s, nil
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
	if beta != nil {
		if err := migrateBeta(path, betaPath, source, data); err != nil {
			return nil, err
		}
	}
	return s, nil
}

// Do not change either file until the selected settings have been decoded.
// Keep a private backup if the other file contains different preferences.
func migrateBeta(path, betaPath, source string, data []byte) error {
	other := betaPath
	if source == betaPath {
		other = path
	}
	previous, err := os.ReadFile(other)
	if err != nil && !errors.Is(err, os.ErrNotExist) {
		return err
	}
	var backup string
	if err == nil && !bytes.Equal(previous, data) {
		backup, err = writeUnique(filepath.Dir(path), "config-*.bak", previous)
		if err != nil {
			return err
		}
	}
	if source == betaPath {
		err = os.Rename(betaPath, path)
	} else {
		err = os.Remove(betaPath)
	}
	if err != nil && backup != "" {
		// Both originals are still present. Avoid a new backup on every retry.
		os.Remove(backup)
	}
	return err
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
	temp, err := writeUnique(dir, ".config-*.tmp", data)
	if err != nil {
		return err
	}
	defer os.Remove(temp)
	return os.Rename(temp, path)
}

func writeUnique(dir, pattern string, data []byte) (string, error) {
	file, err := os.CreateTemp(dir, pattern)
	if err != nil {
		return "", err
	}
	if _, err = file.Write(data); err == nil {
		err = file.Sync()
	}
	if err := errors.Join(err, file.Close()); err != nil {
		os.Remove(file.Name())
		return "", err
	}
	return file.Name(), nil
}
