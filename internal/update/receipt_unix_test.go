//go:build !windows

package update

import (
	"path/filepath"
	"testing"
)

// sudoReceipt writes a receipt under home as if vf ran as root under sudo
// for the user with uid 1000, with homeOwner owning home and root owning
// everything vf made. It returns the paths handed to each owner.
func sudoReceipt(t *testing.T, euid, homeOwner int) map[string]int {
	t.Helper()
	home := t.TempDir()
	t.Setenv("SUDO_UID", "1000")
	t.Setenv("SUDO_GID", "1000")
	chowned := map[string]int{}
	geteuid, chown, owner := receiptGeteuid, receiptChown, receiptOwner
	t.Cleanup(func() { receiptGeteuid, receiptChown, receiptOwner = geteuid, chown, owner })
	receiptGeteuid = func() int { return euid }
	receiptChown = func(name string, uid, _ int) error { chowned[name] = uid; return nil }
	receiptOwner = func(name string) int {
		if name == home {
			return homeOwner
		}
		return 0
	}
	if err := WriteReceipt(ReceiptPath(home), "/opt/tools/vf", "0.368.0"); err != nil {
		t.Fatal(err)
	}
	return chowned
}

func TestAReceiptWrittenUnderSudoBelongsToTheUser(t *testing.T) {
	chowned := sudoReceipt(t, 0, 1000)
	if len(chowned) != 3 {
		t.Fatalf("chowned %v, want the receipt, ~/.config/vf and ~/.config", chowned)
	}
	for name, uid := range chowned {
		if uid != 1000 || !(filepath.Base(name) == "install.json" || filepath.Base(name) == "vf" || filepath.Base(name) == ".config") {
			t.Fatalf("chowned %v", chowned)
		}
	}
}

func TestAReceiptIsLeftAloneOutsideSudoOrInRootsHome(t *testing.T) {
	if chowned := sudoReceipt(t, 1000, 1000); len(chowned) != 0 {
		t.Fatalf("not root: chowned %v", chowned)
	}
	if chowned := sudoReceipt(t, 0, 0); len(chowned) != 0 {
		t.Fatalf("root's own HOME: chowned %v", chowned)
	}
}
