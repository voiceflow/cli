package update

import (
	"archive/tar"
	"archive/zip"
	"bufio"
	"bytes"
	"compress/gzip"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"time"
)

const (
	// maxArchiveSize bounds a release archive download; today's are about 10 MB.
	maxArchiveSize = 256 << 20
	// maxBinarySize bounds the extracted binary; today's is about 30 MB.
	maxBinarySize = 512 << 20
)

// ErrNotWritable means the binary's directory cannot be written, so vf cannot
// replace itself without more permissions than it runs with.
var ErrNotWritable = errors.New("the install directory is not writable")

// Installer replaces a script-installed vf with another release from GitHub.
type Installer struct {
	Client *http.Client
	// DownloadURL is the base that release assets are served under; an asset
	// is at <DownloadURL>/v<version>/<name>.
	DownloadURL string
	GOOS        string
	GOARCH      string
	// ReceiptPath is where the install receipt is written; empty skips it.
	ReceiptPath string
	// RunVersion runs a staged binary's version command and returns its
	// output, so a binary that does not start is never swapped in.
	RunVersion func(ctx context.Context, binary string) (string, error)
}

// NewInstaller returns an Installer for the running platform.
func NewInstaller(home string) *Installer {
	installer := &Installer{
		Client:      &http.Client{Timeout: 5 * time.Minute},
		DownloadURL: "https://github.com/voiceflow/cli/releases/download",
		GOOS:        runtime.GOOS,
		GOARCH:      runtime.GOARCH,
		RunVersion:  runVersion,
	}
	if home != "" {
		installer.ReceiptPath = ReceiptPath(home)
	}
	return installer
}

// Install replaces the binary at executable with release version. The new
// binary is checked against the release's checksums.txt, staged next to the
// target and run once before it is renamed over the target, so a failure at
// any step leaves the current binary in place.
func (i *Installer) Install(ctx context.Context, executable, version string) error {
	archiveName, binaryName, err := assetNames(i.GOOS, i.GOARCH)
	if err != nil {
		return err
	}

	// Stage first: it is the cheapest way to find out the directory is not
	// writable, before anything is downloaded.
	dir := filepath.Dir(executable)
	removeStaleStaged(dir)
	staged, err := os.CreateTemp(dir, ".vf-update-*"+filepath.Ext(binaryName))
	if err != nil {
		if errors.Is(err, fs.ErrPermission) {
			return fmt.Errorf("%w: %s", ErrNotWritable, dir)
		}
		return fmt.Errorf("could not stage the new binary in %s: %w", dir, err)
	}
	stagedPath := staged.Name()
	committed := false
	defer func() {
		_ = staged.Close()
		if !committed {
			_ = os.Remove(stagedPath)
		}
	}()

	checksums, err := i.download(ctx, version, "checksums.txt", 1<<20)
	if err != nil {
		return err
	}
	want, err := checksumFor(checksums, archiveName)
	if err != nil {
		return err
	}
	archive, err := i.download(ctx, version, archiveName, maxArchiveSize)
	if err != nil {
		return err
	}
	sum := sha256.Sum256(archive)
	if got := hex.EncodeToString(sum[:]); got != want {
		return fmt.Errorf("%s does not match its checksum in checksums.txt (got %s, want %s); nothing was changed", archiveName, got, want)
	}

	if err := extractBinary(archive, archiveName, binaryName, staged); err != nil {
		return err
	}
	if err := staged.Close(); err != nil {
		return err
	}
	if err := os.Chmod(stagedPath, 0o755); err != nil {
		return err
	}

	output, err := i.RunVersion(ctx, stagedPath)
	if err != nil {
		return fmt.Errorf("the downloaded vf %s did not run (%w); nothing was changed", version, err)
	}
	if reported := reportedVersion(output); reported != version {
		return fmt.Errorf("the downloaded binary reports %q, not vf %s; nothing was changed", strings.TrimSpace(output), version)
	}

	if err := swapBinary(i.GOOS, stagedPath, executable); err != nil {
		return err
	}
	committed = true

	if i.ReceiptPath != "" {
		// The update has happened; a receipt that fails to write only costs
		// detection of a custom install directory.
		_ = WriteReceipt(i.ReceiptPath, executable, version)
	}
	return nil
}

// staleAfter is how old a staged binary must be before a later update removes
// it. An update stages, downloads and swaps within the client's five-minute
// limit, so an older staged file was left by one that was killed.
const staleAfter = time.Hour

// removeStaleStaged removes the staged binaries in dir that updates killed
// part way left behind: a signal skips the deferred clean-up.
func removeStaleStaged(dir string) {
	staged, _ := filepath.Glob(filepath.Join(dir, ".vf-update-*"))
	for _, name := range staged {
		if info, err := os.Lstat(name); err == nil && info.Mode().IsRegular() && time.Since(info.ModTime()) > staleAfter {
			_ = os.Remove(name)
		}
	}
}

// CleanUpOldBinary removes the copy a Windows update leaves beside the
// binary; Windows cannot delete a running executable, so the update that
// moved it aside cannot remove it.
func CleanUpOldBinary(executable string) {
	_ = os.Remove(executable + ".old")
}

// swapBinary moves staged over target. Unix renames over a running binary
// atomically. Windows refuses to overwrite a running executable but allows
// renaming it, so the target is moved aside first and restored on failure.
func swapBinary(goos, staged, target string) error {
	if goos != "windows" {
		if err := os.Rename(staged, target); err != nil {
			return fmt.Errorf("could not replace %s: %w", target, err)
		}
		return nil
	}
	old := target + ".old"
	_ = os.Remove(old)
	if err := os.Rename(target, old); err != nil {
		return fmt.Errorf("could not move %s aside: %w", target, err)
	}
	if err := os.Rename(staged, target); err != nil {
		if restoreErr := os.Rename(old, target); restoreErr != nil {
			return fmt.Errorf("could not replace %s (%w), and could not restore it from %s: %v", target, err, old, restoreErr)
		}
		return fmt.Errorf("could not replace %s: %w", target, err)
	}
	// Succeeds where the old binary is not running; CleanUpOldBinary gets the rest.
	_ = os.Remove(old)
	return nil
}

// assetNames returns the release archive for a platform, named as
// .goreleaser.yaml names it, and the binary inside it.
func assetNames(goos, goarch string) (archive, binary string, err error) {
	var osName, archName string
	switch goos {
	case "darwin":
		osName = "Darwin"
	case "linux":
		osName = "Linux"
	case "windows":
		osName = "Windows"
	default:
		return "", "", fmt.Errorf("vf has no release build for %s", goos)
	}
	switch goarch {
	case "amd64":
		archName = "x86_64"
	case "arm64":
		archName = "arm64"
	default:
		return "", "", fmt.Errorf("vf has no release build for %s/%s", goos, goarch)
	}
	if goos == "windows" {
		return "vf_" + osName + "_" + archName + ".zip", "vf.exe", nil
	}
	return "vf_" + osName + "_" + archName + ".tar.gz", "vf", nil
}

// download fetches one release asset, refusing anything larger than limit.
func (i *Installer) download(ctx context.Context, version, name string, limit int64) ([]byte, error) {
	url := strings.TrimSuffix(i.DownloadURL, "/") + "/v" + version + "/" + name
	request, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if err != nil {
		return nil, err
	}
	response, err := i.Client.Do(request)
	if err != nil {
		return nil, fmt.Errorf("could not download %s (%w) — check network connectivity", name, err)
	}
	defer response.Body.Close()
	if response.StatusCode == http.StatusNotFound {
		return nil, fmt.Errorf("vf %s has no %s on GitHub — check the version at https://github.com/voiceflow/cli/releases", version, name)
	}
	if response.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("GitHub returned HTTP %d for %s — this is usually transient", response.StatusCode, name)
	}
	data, err := io.ReadAll(io.LimitReader(response.Body, limit+1))
	if err != nil {
		return nil, fmt.Errorf("could not download %s: %w", name, err)
	}
	if int64(len(data)) > limit {
		return nil, fmt.Errorf("%s is larger than vf expects (over %d bytes); nothing was changed", name, limit)
	}
	return data, nil
}

// checksumFor returns the SHA-256 that checksums.txt lists for name.
func checksumFor(checksums []byte, name string) (string, error) {
	scanner := bufio.NewScanner(bytes.NewReader(checksums))
	for scanner.Scan() {
		fields := strings.Fields(scanner.Text())
		if len(fields) == 2 && strings.TrimPrefix(fields[1], "*") == name {
			sum := strings.ToLower(fields[0])
			if decoded, err := hex.DecodeString(sum); err != nil || len(decoded) != sha256.Size {
				return "", fmt.Errorf("checksums.txt has a malformed checksum for %s", name)
			}
			return sum, nil
		}
	}
	return "", fmt.Errorf("checksums.txt has no checksum for %s; nothing was changed", name)
}

// extractBinary copies the binary named binaryName at the root of archive
// into out.
func extractBinary(archive []byte, archiveName, binaryName string, out io.Writer) error {
	if strings.HasSuffix(archiveName, ".zip") {
		reader, err := zip.NewReader(bytes.NewReader(archive), int64(len(archive)))
		if err != nil {
			return fmt.Errorf("could not open %s: %w", archiveName, err)
		}
		for _, file := range reader.File {
			if file.Name != binaryName || !file.Mode().IsRegular() {
				continue
			}
			contents, err := file.Open()
			if err != nil {
				return fmt.Errorf("could not read %s from %s: %w", binaryName, archiveName, err)
			}
			defer contents.Close()
			return copyBinary(out, contents, binaryName)
		}
		return fmt.Errorf("%s does not contain %s", archiveName, binaryName)
	}

	gz, err := gzip.NewReader(bytes.NewReader(archive))
	if err != nil {
		return fmt.Errorf("could not open %s: %w", archiveName, err)
	}
	reader := tar.NewReader(gz)
	for {
		header, err := reader.Next()
		if errors.Is(err, io.EOF) {
			return fmt.Errorf("%s does not contain %s", archiveName, binaryName)
		}
		if err != nil {
			return fmt.Errorf("could not read %s: %w", archiveName, err)
		}
		if header.Name == binaryName && header.Typeflag == tar.TypeReg {
			return copyBinary(out, reader, binaryName)
		}
	}
}

func copyBinary(out io.Writer, in io.Reader, binaryName string) error {
	n, err := io.Copy(out, io.LimitReader(in, maxBinarySize+1))
	if err != nil {
		return fmt.Errorf("could not extract %s: %w", binaryName, err)
	}
	if n > maxBinarySize {
		return fmt.Errorf("%s is larger than vf expects; nothing was changed", binaryName)
	}
	return nil
}

// reportedVersion returns the version from "vf <version>" in the output of
// vf version, without a leading "v", or "" when there is no such line.
func reportedVersion(output string) string {
	for _, line := range strings.Split(output, "\n") {
		if fields := strings.Fields(line); len(fields) == 2 && fields[0] == "vf" {
			return strings.TrimPrefix(fields[1], "v")
		}
	}
	return ""
}

// runVersion runs binary's version command.
func runVersion(ctx context.Context, binary string) (string, error) {
	ctx, cancel := context.WithTimeout(ctx, 30*time.Second)
	defer cancel()
	output, err := versionCommand(ctx, binary).CombinedOutput()
	return string(output), err
}

// versionCommand is the command that runs binary's version command. The
// child's own update check is turned off: it would look up a release, write
// the state, and on a rollback print a notice about the release just left.
func versionCommand(ctx context.Context, binary string) *exec.Cmd {
	cmd := exec.CommandContext(ctx, binary, "version")
	cmd.Env = append(os.Environ(), "VF_NO_UPDATE_CHECK=1")
	return cmd
}
