package settings

import (
	"os"
	"path/filepath"
	"testing"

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

func TestImportOnceAndKeepInvalidHostsUntilExplicitSave(t *testing.T) {
	dir := t.TempDir()
	legacy := filepath.Join(dir, "config.json")
	original := `{
		"twitter": false, "runAtLogin": false, "removeMetadata": true,
		"targetHosts": {"twitter": " Sub.Example.com ", "instagram": 42}
	}`
	if err := os.WriteFile(legacy, []byte(original), 0600); err != nil {
		t.Fatal(err)
	}
	store := open(t, dir)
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
	if got, err := os.ReadFile(legacy); err != nil || string(got) != original {
		t.Fatal("legacy file changed")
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
	legacy := filepath.Join(dir, legacyFileName)
	profile := filepath.Join(dir, FileName)
	for path, content := range map[string]string{
		legacy:  `{"twitter":false}`,
		profile: `{"twitter":`,
	} {
		if err := os.WriteFile(path, []byte(content), 0600); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := Open(dir); err == nil {
		t.Fatal("reimported the stale profile")
	}
	if data, err := os.ReadFile(profile); err != nil || string(data) != `{"twitter":` {
		t.Fatal("overwrote the damaged file")
	}
	if data, err := os.ReadFile(legacy); err != nil || string(data) != `{"twitter":false}` {
		t.Fatal("overwrote the Electron file")
	}
}
