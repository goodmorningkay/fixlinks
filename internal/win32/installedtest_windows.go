//go:build installedtest

package win32

import (
	"github.com/goodmorningkay/fixlinks/internal/links"
	"github.com/goodmorningkay/fixlinks/internal/resource"
)

func (w *Window) TestSave(hosts links.Hosts) bool {
	if !w.HasSettings() {
		return false
	}
	fillHosts(w.dialog, hosts)
	sendMessage.Call(w.dialog, wmCommand, resource.OK, 0)
	return !w.HasSettings()
}
