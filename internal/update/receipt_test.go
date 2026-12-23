package update

import (
	"os"
	"path/filepath"
	"testing"
)

func TestReceiptRoundTrip(t *testing.T) {
	name := filepath.Join(t.TempDir(), ".config", "vf", "install.json")
	if err := WriteReceipt(name, "/usr/local/bin/vf", "0.368.0"); err != nil {
		t.Fatal(err)
	}
	receipt := readReceipt(os.ReadFile, name)
	if receipt == nil || receipt.Method != MethodScript || receipt.Path != "/usr/local/bin/vf" || receipt.Version != "0.368.0" || receipt.InstalledAt == "" {
		t.Fatalf("receipt = %+v", receipt)
	}
}

func TestReadReceiptIgnoresMissingAndMalformedFiles(t *testing.T) {
	dir := t.TempDir()
	if receipt := readReceipt(os.ReadFile, filepath.Join(dir, "missing.json")); receipt != nil {
		t.Fatalf("missing file read as %+v", receipt)
	}
	for name, contents := range map[string]string{
		"malformed.json": "{",
		"nopath.json":    `{"method":"script","version":"0.368.0"}`,
	} {
		path := filepath.Join(dir, name)
		if err := os.WriteFile(path, []byte(contents), 0o600); err != nil {
			t.Fatal(err)
		}
		if receipt := readReceipt(os.ReadFile, path); receipt != nil {
			t.Errorf("%s read as %+v", name, receipt)
		}
	}
}

func TestReadReceiptAcceptsAByteOrderMark(t *testing.T) {
	name := filepath.Join(t.TempDir(), "install.json")
	if err := os.WriteFile(name, []byte("\xef\xbb\xbf"+`{"method":"script","path":"C:\\vf\\vf.exe","version":"0.368.0"}`), 0o600); err != nil {
		t.Fatal(err)
	}
	if receipt := readReceipt(os.ReadFile, name); receipt == nil || receipt.Path != `C:\vf\vf.exe` {
		t.Fatalf("receipt = %+v", receipt)
	}
}
