package update

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"time"
)

// Receipt records an install made by the install scripts or by vf update, so
// a script install in a custom VF_INSTALL_DIR is still recognised. It lives
// at ~/.config/vf/install.json on every platform, beside config.yaml.
type Receipt struct {
	Method      Method `json:"method"`
	Path        string `json:"path"`
	Version     string `json:"version"`
	InstalledAt string `json:"installedAt,omitempty"`
}

// ReceiptPath returns where the receipt lives under home.
func ReceiptPath(home string) string {
	return filepath.Join(home, ".config", "vf", "install.json")
}

// readReceipt returns the receipt at name, or nil when there is none or it
// does not parse; a bad receipt only means detection falls back to paths.
func readReceipt(readFile func(string) ([]byte, error), name string) *Receipt {
	if readFile == nil {
		return nil
	}
	data, err := readFile(name)
	if err != nil {
		return nil
	}
	// Windows PowerShell writes a UTF-8 byte order mark unless told not to;
	// install.ps1 avoids it, but a receipt edited by hand may have one.
	data = bytes.TrimPrefix(data, []byte("\xef\xbb\xbf"))
	var receipt Receipt
	if json.Unmarshal(data, &receipt) != nil || receipt.Path == "" {
		return nil
	}
	return &receipt
}

// WriteReceipt records a script install of version at path.
func WriteReceipt(name, path, version string) error {
	data, err := json.MarshalIndent(Receipt{
		Method:      MethodScript,
		Path:        path,
		Version:     version,
		InstalledAt: time.Now().UTC().Format(time.RFC3339),
	}, "", "  ")
	if err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(name), 0o700); err != nil {
		return err
	}
	if err := os.WriteFile(name, append(data, '\n'), 0o600); err != nil {
		return err
	}
	handBackToSudoUser(name)
	return nil
}
