package main

import (
	"os"
	"path/filepath"
	"testing"
)

func TestStandaloneIgnoresUnrelatedUpdater(t *testing.T) {
	root := t.TempDir()
	if err := os.WriteFile(filepath.Join(root, "Update.exe"), nil, 0600); err != nil {
		t.Fatal(err)
	}
	exe := filepath.Join(root, "app-1.0.0", "FixLinks.exe")
	install := locateInstallation(exe, environment{id: "fixlinks"})
	if install.updater != nil {
		t.Fatal("enabled another product's updater")
	}
}
