// Command resources adds the native icon, DPI manifest and Squirrel version
// information to the cross-compiled executable without a C toolchain.
package main

import (
	"fmt"
	"log"
	"os"
	"path/filepath"
	"strings"

	"github.com/goodmorningkay/fixlinks/internal/resource"
	"github.com/tc-hib/winres"
	"github.com/tc-hib/winres/version"
)

func main() {
	if len(os.Args) == 4 && os.Args[1] == "verify" {
		if err := verifyPackage(os.Args[2], os.Args[3]); err != nil {
			log.Fatal(err)
		}
		return
	}
	if len(os.Args) != 5 {
		log.Fatal("usage: resources input.exe output.exe version product")
	}
	if err := build(os.Args[1], os.Args[2], os.Args[3], os.Args[4]); err != nil {
		log.Fatal(err)
	}
}

func build(input, output, release, product string) error {
	file, err := os.Open("assets/fixlinks.ico")
	if err != nil {
		return err
	}
	defer file.Close()
	icon, err := winres.LoadICO(file)
	if err != nil {
		return err
	}
	var resources winres.ResourceSet
	if err := resources.SetIcon(winres.ID(resource.Icon), icon); err != nil {
		return err
	}
	for id, template := range map[winres.ID][]byte{resource.Settings: settingsDialog(), resource.Restart: restartDialog()} {
		if err := resources.Set(winres.RT_DIALOG, id, version.LangDefault, template); err != nil {
			return err
		}
	}
	resources.SetManifest(winres.AppManifest{
		Compatibility:       winres.Win10AndAbove,
		DPIAwareness:        winres.DPIPerMonitorV2,
		UseCommonControlsV6: true,
	})
	var info version.Info
	name := filepath.Base(output)
	for key, value := range map[string]string{
		version.CompanyName:      "FixLinks contributors",
		version.ProductName:      product,
		version.InternalName:     strings.TrimSuffix(name, ".exe"),
		version.OriginalFilename: name,
		version.FileDescription:  product,
		"SquirrelAwareVersion":   "1",
	} {
		if err := info.Set(version.LangDefault, key, value); err != nil {
			return err
		}
	}
	info.Flags.Prerelease = strings.Contains(release, "-")
	info.SetFileVersion(release)
	info.SetProductVersion(release)
	if len(info.Bytes()) > 4096 {
		return fmt.Errorf("Squirrel version resource is too large")
	}
	resources.SetVersionInfo(info)
	src, err := os.Open(input)
	if err != nil {
		return err
	}
	defer src.Close()
	dst, err := os.Create(output)
	if err != nil {
		return err
	}
	if err := resources.WriteToEXE(dst, src, winres.ForceCheckSum()); err != nil {
		dst.Close()
		return err
	}
	return dst.Close()
}
