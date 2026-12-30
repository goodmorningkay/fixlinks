package updates

import (
	"bytes"
	"encoding/json"
	"errors"
)

// Feed uses the same stable Windows x64 release channel as Electron.
func Feed(version string) string {
	return "https://update.electronjs.org/goodmorningkay/fixlinks/win32-x64/" + version
}

// Squirrel prints progress before a final line of JSON.
func available(output []byte) (bool, error) {
	out := bytes.TrimSpace(output)
	var result struct {
		Releases []json.RawMessage `json:"releasesToApply"`
	}
	if err := json.Unmarshal(out[bytes.LastIndexByte(out, '\n')+1:], &result); err != nil || result.Releases == nil {
		return false, errors.New("invalid Squirrel response")
	}
	return len(result.Releases) > 0, nil
}
