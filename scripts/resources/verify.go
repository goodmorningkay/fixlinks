package main

import (
	"archive/zip"
	"bytes"
	"debug/buildinfo"
	"debug/pe"
	"errors"
	"fmt"
	"io"
	"strings"

	"github.com/goodmorningkay/fixlinks/internal/resource"
	"github.com/tc-hib/winres"
	"github.com/tc-hib/winres/version"
)

// Check the deliverable inside the NuGet archive as well as the outer manifest.
func verifyPackage(file, release string) error {
	z, err := zip.OpenReader(file)
	if err != nil {
		return err
	}
	defer z.Close()
	want := map[string]bool{
		"lib/net45/fixlinks.exe": true, "lib/net45/fixlinks_executionstub.exe": true,
		"lib/net45/squirrel.exe": true, "lib/net45/license": true,
	}
	for _, entry := range z.File {
		name := strings.ToLower(strings.ReplaceAll(entry.Name, "\\", "/"))
		if !strings.HasPrefix(name, "lib/") || entry.FileInfo().IsDir() {
			continue
		}
		if !want[name] || entry.UncompressedSize64 == 0 {
			return fmt.Errorf("unexpected or empty app file %s", name)
		}
		delete(want, name)
		if name == "lib/net45/fixlinks.exe" {
			r, err := entry.Open()
			if err != nil {
				return err
			}
			defer r.Close()
			data, err := io.ReadAll(r)
			if err != nil {
				return err
			}
			if err := verifyExecutable(data, release); err != nil {
				return err
			}
		}
	}
	if len(want) != 0 {
		return fmt.Errorf("missing package files %v", want)
	}
	return nil
}

func verifyExecutable(data []byte, release string) error {
	r := bytes.NewReader(data)
	build, err := buildinfo.Read(r)
	if err != nil {
		return fmt.Errorf("cannot read Go build info: %w", err)
	}
	if build.Path != "github.com/goodmorningkay/fixlinks/cmd/fixlinks" {
		return fmt.Errorf("unexpected binary %q", build.Path)
	}
	for _, setting := range build.Settings {
		if setting.Key == "-tags" && strings.Contains(setting.Value, "installedtest") {
			return errors.New("test driver in release executable")
		}
	}
	exe, err := pe.NewFile(r)
	if err != nil {
		return err
	}
	defer exe.Close()
	header, ok := exe.OptionalHeader.(*pe.OptionalHeader64)
	if !ok || exe.Machine != pe.IMAGE_FILE_MACHINE_AMD64 || header.Subsystem != pe.IMAGE_SUBSYSTEM_WINDOWS_GUI {
		return errors.New("expected a Windows x64 GUI executable")
	}
	rs, err := winres.LoadFromEXE(r)
	if err != nil {
		return err
	}
	if _, err := rs.GetIcon(winres.ID(resource.Icon)); err != nil {
		return fmt.Errorf("invalid tray icon: %w", err)
	}
	manifest := rs.Get(winres.RT_MANIFEST, winres.ID(1), winres.LCIDDefault)
	if !bytes.Contains(bytes.ToLower(manifest), []byte("permonitorv2")) {
		return errors.New("missing per-monitor DPI manifest")
	}
	for _, id := range []winres.ID{resource.Settings, resource.Restart} {
		if len(rs.Get(winres.RT_DIALOG, id, version.LangDefault)) == 0 {
			return fmt.Errorf("missing dialog %d", id)
		}
	}
	raw := rs.Get(winres.RT_VERSION, winres.ID(1), version.LangDefault)
	if len(raw) == 0 || len(raw) > 4096 {
		return errors.New("missing or oversized Squirrel version resource")
	}
	info, err := version.FromBytes(raw)
	if err != nil {
		return err
	}
	table := info.Table().GetMainTranslation()
	if table["SquirrelAwareVersion"] != "1" || table[version.ProductVersion] != release ||
		table[version.FileVersion] != release || table[version.OriginalFilename] != "FixLinks.exe" {
		return errors.New("invalid app version or Squirrel metadata")
	}
	return nil
}
