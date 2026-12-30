package settings

import (
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/goodmorningkay/fixlinks/internal/links"
)

func open(t *testing.T, dir string) *Store {
	t.Helper()
	s, err := Open(dir)
	if err != nil {
		t.Fatal(err)
	}
	return s
}

func TestUseElectronFileAndKeepInvalidHostsUntilExplicitSave(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "config.json")
	original := `{
		"twitter": false, "runAtLogin": false, "removeMetadata": true,
		"targetHosts": {"twitter": " Sub.Example.com ", "instagram": 42}
	}`
	if err := os.WriteFile(path, []byte(original), 0600); err != nil {
		t.Fatal(err)
	}
	store := open(t, dir)
	if got, err := os.ReadFile(path); err != nil || string(got) != original {
		t.Fatal("opening the profile changed the file")
	}
	want := Config{AutomaticUpdates: true, Options: links.Defaults()}
	want.Twitter = false
	want.RemoveMetadata = true
	want.TargetHosts.Twitter = "sub.example.com"
	if store.Current() != want || !store.InvalidHosts() {
		t.Fatalf("imported %+v", store)
	}
	want.AutomaticUpdates = false
	if err := store.SaveSwitches(want); err != nil {
		t.Fatal(err)
	}
	store = open(t, dir)
	if store.Current() != want || !store.InvalidHosts() {
		t.Fatalf("lost imported preferences %+v", store)
	}
	h := want.TargetHosts
	h.Instagram = "bad host"
	if store.SaveHosts(h) == nil || !store.InvalidHosts() || store.Current() != want {
		t.Fatal("accepted invalid hostname")
	}
	h.Instagram = " New.Example.com "
	if err := store.SaveHosts(h); err != nil {
		t.Fatal(err)
	}
	want.TargetHosts.Instagram = "new.example.com"
	store = open(t, dir)
	if store.Current() != want || store.InvalidHosts() {
		t.Fatalf("saved %+v", store)
	}
	if files, err := os.ReadDir(dir); err != nil || len(files) != 1 || files[0].Name() != "config.json" {
		t.Fatal("expected only config.json")
	}
}

func TestKeepNewerSettingsWhenBothVersionsWereUsed(t *testing.T) {
	for _, newer := range []string{"config.json", "config-go.json"} {
		t.Run(newer, func(t *testing.T) {
			dir := t.TempDir()
			const older = `{"twitter":false}`
			const latest = `{"twitter":true,"removeMetadata":true}`
			for _, name := range []string{"config.json", "config-go.json"} {
				path := filepath.Join(dir, name)
				data, modified := older, time.Unix(1600000000, 0)
				if name == newer {
					data, modified = latest, modified.Add(time.Hour)
				}
				if err := os.WriteFile(path, []byte(data), 0600); err != nil {
					t.Fatal(err)
				}
				if err := os.Chtimes(path, modified, modified); err != nil {
					t.Fatal(err)
				}
			}
			store := open(t, dir)
			if !store.Current().RemoveMetadata || !store.Current().Twitter {
				t.Fatal("ignored the newer file")
			}
			if got, err := os.ReadFile(filepath.Join(dir, FileName)); err != nil || string(got) != latest {
				t.Fatal("the latest settings are missing from config.json")
			}
			if _, err := os.Stat(filepath.Join(dir, betaFileName)); !os.IsNotExist(err) {
				t.Fatal("the beta file is still active")
			}
			backups, err := filepath.Glob(filepath.Join(dir, "config-*.bak"))
			if err != nil || len(backups) != 1 {
				t.Fatal("expected a backup of the older file")
			}
			if got, err := os.ReadFile(backups[0]); err != nil || string(got) != older {
				t.Fatal("the backup did not preserve the older settings")
			}
		})
	}
}

func TestWriteFailurePreservesActiveSettings(t *testing.T) {
	dir := t.TempDir()
	s := open(t, dir)
	before := s.Current()
	next := before
	next.RunAtLogin = !next.RunAtLogin
	s.path = dir
	if err := s.SaveSwitches(next); err == nil || s.Current() != before {
		t.Fatal("committed settings after a failed write")
	}
	files, err := os.ReadDir(dir)
	if err != nil || len(files) != 1 || files[0].Name() != FileName {
		t.Fatal("did not clean up temporary file")
	}
}

func TestUnreadableJSONPreservesBothFiles(t *testing.T) {
	dir := t.TempDir()
	beta := filepath.Join(dir, betaFileName)
	profile := filepath.Join(dir, FileName)
	for path, content := range map[string]string{
		beta:    `{"twitter":false}`,
		profile: `{"twitter":`,
	} {
		if err := os.WriteFile(path, []byte(content), 0600); err != nil {
			t.Fatal(err)
		}
	}
	past := time.Unix(1600000000, 0)
	if err := os.Chtimes(beta, past, past); err != nil {
		t.Fatal(err)
	}
	if _, err := Open(dir); err == nil {
		t.Fatal("reimported the stale profile")
	}
	if data, err := os.ReadFile(profile); err != nil || string(data) != `{"twitter":` {
		t.Fatal("overwrote the damaged file")
	}
	if data, err := os.ReadFile(beta); err != nil || string(data) != `{"twitter":false}` {
		t.Fatal("overwrote the beta file")
	}
}
