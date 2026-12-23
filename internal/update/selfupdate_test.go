package update

import (
	"archive/tar"
	"archive/zip"
	"bytes"
	"compress/gzip"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"testing"
	"time"
)

// release is a fake GitHub release: its archive holds a "binary" whose
// contents are its version, so a test can tell which binary is installed.
type release struct {
	version      string
	goos, goarch string
	// checksum overrides the archive's real checksum in checksums.txt.
	checksum string
	// omitChecksum leaves the archive out of checksums.txt.
	omitChecksum bool
}

func (r release) archive(t *testing.T) (name string, data []byte) {
	t.Helper()
	name, binary, err := assetNames(r.goos, r.goarch)
	if err != nil {
		t.Fatal(err)
	}
	contents := []byte("binary " + r.version)
	var buf bytes.Buffer
	if strings.HasSuffix(name, ".zip") {
		writer := zip.NewWriter(&buf)
		for _, file := range []string{"README.md", binary} {
			w, err := writer.Create(file)
			if err != nil {
				t.Fatal(err)
			}
			_, _ = w.Write(contents)
		}
		if err := writer.Close(); err != nil {
			t.Fatal(err)
		}
		return name, buf.Bytes()
	}
	gz := gzip.NewWriter(&buf)
	writer := tar.NewWriter(gz)
	for _, file := range []string{"LICENSE", binary} {
		if err := writer.WriteHeader(&tar.Header{Name: file, Mode: 0o755, Size: int64(len(contents)), Typeflag: tar.TypeReg}); err != nil {
			t.Fatal(err)
		}
		_, _ = writer.Write(contents)
	}
	if err := writer.Close(); err != nil {
		t.Fatal(err)
	}
	if err := gz.Close(); err != nil {
		t.Fatal(err)
	}
	return name, buf.Bytes()
}

// serve starts a server for the release and returns an Installer that
// installs from it into a fresh directory, and the path of the binary there.
func (r release) serve(t *testing.T) (*Installer, string) {
	t.Helper()
	name, archive := r.archive(t)
	sum := sha256.Sum256(archive)
	checksum := hex.EncodeToString(sum[:])
	if r.checksum != "" {
		checksum = r.checksum
	}
	checksums := "0000000000000000000000000000000000000000000000000000000000000000  vf_Other.tar.gz\n"
	if !r.omitChecksum {
		checksums += checksum + "  " + name + "\n"
	}

	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, req *http.Request) {
		switch req.URL.Path {
		case "/v" + r.version + "/checksums.txt":
			_, _ = w.Write([]byte(checksums))
		case "/v" + r.version + "/" + name:
			_, _ = w.Write(archive)
		default:
			http.NotFound(w, req)
		}
	}))
	t.Cleanup(server.Close)

	dir := t.TempDir()
	executable := filepath.Join(dir, "vf")
	if err := os.WriteFile(executable, []byte("binary 0.360.0"), 0o755); err != nil {
		t.Fatal(err)
	}
	return &Installer{
		Client:      server.Client(),
		DownloadURL: server.URL,
		GOOS:        r.goos,
		GOARCH:      r.goarch,
		ReceiptPath: filepath.Join(t.TempDir(), ".config", "vf", "install.json"),
		RunVersion: func(_ context.Context, binary string) (string, error) {
			data, err := os.ReadFile(binary)
			return "vf " + strings.TrimPrefix(string(data), "binary "), err
		},
	}, executable
}

// installed returns the version of the binary at executable.
func installed(t *testing.T, executable string) string {
	t.Helper()
	data, err := os.ReadFile(executable)
	if err != nil {
		t.Fatal(err)
	}
	return strings.TrimPrefix(string(data), "binary ")
}

// assertOnlyBinary fails when anything but the binary is left in its directory.
func assertOnlyBinary(t *testing.T, executable string) {
	t.Helper()
	entries, err := os.ReadDir(filepath.Dir(executable))
	if err != nil {
		t.Fatal(err)
	}
	if len(entries) != 1 || entries[0].Name() != filepath.Base(executable) {
		var names []string
		for _, e := range entries {
			names = append(names, e.Name())
		}
		t.Fatalf("directory holds %v, want only %s", names, filepath.Base(executable))
	}
}

func TestInstallReplacesTheBinary(t *testing.T) {
	for _, r := range []release{
		{version: "0.368.0", goos: "darwin", goarch: "arm64"},
		{version: "0.368.0", goos: "linux", goarch: "amd64"},
		// The Windows path renames the running binary aside first; renames
		// behave the same on Unix, so it is tested here too.
		{version: "0.368.0", goos: "windows", goarch: "amd64"},
	} {
		t.Run(r.goos, func(t *testing.T) {
			installer, executable := r.serve(t)
			if err := installer.Install(context.Background(), executable, r.version); err != nil {
				t.Fatalf("Install: %v", err)
			}
			if got := installed(t, executable); got != "0.368.0" {
				t.Fatalf("installed %q, want 0.368.0", got)
			}
			// Windows file modes have no execute bits to check.
			if runtime.GOOS != "windows" {
				info, err := os.Stat(executable)
				if err != nil {
					t.Fatal(err)
				}
				if info.Mode().Perm() != 0o755 {
					t.Errorf("mode = %v, want 0755", info.Mode().Perm())
				}
			}
			assertOnlyBinary(t, executable)

			receipt := readReceipt(os.ReadFile, installer.ReceiptPath)
			if receipt == nil || receipt.Method != MethodScript || receipt.Path != executable || receipt.Version != "0.368.0" {
				t.Fatalf("receipt = %+v", receipt)
			}
		})
	}
}

func TestInstallLeavesTheBinaryAloneOnFailure(t *testing.T) {
	for name, tc := range map[string]struct {
		release    release
		version    string
		runVersion func(context.Context, string) (string, error)
		wantErr    string
	}{
		"checksum mismatch": {
			release: release{version: "0.368.0", goos: "linux", goarch: "amd64", checksum: strings.Repeat("ab", 32)},
			wantErr: "does not match its checksum",
		},
		"archive missing from checksums.txt": {
			release: release{version: "0.368.0", goos: "linux", goarch: "amd64", omitChecksum: true},
			wantErr: "no checksum for vf_Linux_x86_64.tar.gz",
		},
		"malformed checksum": {
			release: release{version: "0.368.0", goos: "linux", goarch: "amd64", checksum: "not-hex"},
			wantErr: "malformed checksum",
		},
		"release does not exist": {
			release: release{version: "0.368.0", goos: "linux", goarch: "amd64"},
			version: "0.999.0",
			wantErr: "has no checksums.txt",
		},
		"new binary does not run": {
			release: release{version: "0.368.0", goos: "darwin", goarch: "arm64"},
			runVersion: func(context.Context, string) (string, error) {
				return "", errors.New("exec format error")
			},
			wantErr: "did not run",
		},
		"new binary reports another version": {
			release: release{version: "0.368.0", goos: "darwin", goarch: "arm64"},
			runVersion: func(context.Context, string) (string, error) {
				return "vf 0.1.0", nil
			},
			wantErr: "not vf 0.368.0",
		},
		"new binary reports a version that only starts the same": {
			release: release{version: "0.368.0", goos: "darwin", goarch: "arm64"},
			runVersion: func(context.Context, string) (string, error) {
				return "vf 0.368.01\nBuilt: now", nil
			},
			wantErr: "not vf 0.368.0",
		},
		"new binary reports a prerelease": {
			release: release{version: "0.368.0", goos: "darwin", goarch: "arm64"},
			runVersion: func(context.Context, string) (string, error) {
				return "vf 0.368.0-rc.1", nil
			},
			wantErr: "not vf 0.368.0",
		},
		"unsupported platform": {
			release: release{version: "0.368.0", goos: "linux", goarch: "amd64"},
			wantErr: "no release build for freebsd",
		},
	} {
		t.Run(name, func(t *testing.T) {
			installer, executable := tc.release.serve(t)
			if tc.runVersion != nil {
				installer.RunVersion = tc.runVersion
			}
			if name == "unsupported platform" {
				installer.GOOS = "freebsd"
			}
			version := tc.version
			if version == "" {
				version = tc.release.version
			}
			err := installer.Install(context.Background(), executable, version)
			if err == nil || !strings.Contains(err.Error(), tc.wantErr) {
				t.Fatalf("Install error = %v, want one containing %q", err, tc.wantErr)
			}
			if got := installed(t, executable); got != "0.360.0" {
				t.Fatalf("binary was replaced with %q", got)
			}
			assertOnlyBinary(t, executable)
			if _, err := os.Stat(installer.ReceiptPath); !os.IsNotExist(err) {
				t.Fatalf("a receipt was written after a failed install")
			}
		})
	}
}

func TestInstallReportsAnUnwritableDirectory(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("chmod on Windows sets the read-only attribute, which does not stop files being created")
	}
	if os.Geteuid() == 0 {
		t.Skip("root can write to any directory")
	}
	installer, executable := release{version: "0.368.0", goos: "linux", goarch: "amd64"}.serve(t)
	dir := filepath.Dir(executable)
	if err := os.Chmod(dir, 0o555); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.Chmod(dir, 0o755) })

	err := installer.Install(context.Background(), executable, "0.368.0")
	if !errors.Is(err, ErrNotWritable) {
		t.Fatalf("Install error = %v, want ErrNotWritable", err)
	}
	if got := installed(t, executable); got != "0.360.0" {
		t.Fatalf("binary was replaced with %q", got)
	}
}

func TestInstallRemovesStagedFilesAKilledUpdateLeft(t *testing.T) {
	installer, executable := release{version: "0.368.0", goos: "linux", goarch: "amd64"}.serve(t)
	dir := filepath.Dir(executable)
	stale, fresh := filepath.Join(dir, ".vf-update-111"), filepath.Join(dir, ".vf-update-222")
	for _, name := range []string{stale, fresh} {
		if err := os.WriteFile(name, []byte("partial"), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	old := time.Now().Add(-2 * staleAfter)
	if err := os.Chtimes(stale, old, old); err != nil {
		t.Fatal(err)
	}

	if err := installer.Install(context.Background(), executable, "0.368.0"); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(stale); !os.IsNotExist(err) {
		t.Fatal("a staged file older than an update can take was left")
	}
	// A recent one may belong to an update still running.
	if _, err := os.Stat(fresh); err != nil {
		t.Fatalf("a recent staged file was removed: %v", err)
	}
}

func TestTheStagedBinaryRunsWithoutItsOwnUpdateCheck(t *testing.T) {
	cmd := versionCommand(context.Background(), "/tmp/.vf-update-1")
	if !slices.Contains(cmd.Env, "VF_NO_UPDATE_CHECK=1") || strings.Join(cmd.Args, " ") != "/tmp/.vf-update-1 version" {
		t.Fatalf("command = %v, env ends %v", cmd.Args, cmd.Env[len(cmd.Env)-1:])
	}
}

func TestCleanUpOldBinary(t *testing.T) {
	executable := filepath.Join(t.TempDir(), "vf.exe")
	if err := os.WriteFile(executable+".old", []byte("old"), 0o755); err != nil {
		t.Fatal(err)
	}
	CleanUpOldBinary(executable)
	if _, err := os.Stat(executable + ".old"); !os.IsNotExist(err) {
		t.Fatalf("%s.old still exists", executable)
	}
}

func TestAssetNamesMatchGoreleaser(t *testing.T) {
	for _, tc := range []struct{ goos, goarch, archive, binary string }{
		{"darwin", "arm64", "vf_Darwin_arm64.tar.gz", "vf"},
		{"darwin", "amd64", "vf_Darwin_x86_64.tar.gz", "vf"},
		{"linux", "arm64", "vf_Linux_arm64.tar.gz", "vf"},
		{"linux", "amd64", "vf_Linux_x86_64.tar.gz", "vf"},
		{"windows", "arm64", "vf_Windows_arm64.zip", "vf.exe"},
		{"windows", "amd64", "vf_Windows_x86_64.zip", "vf.exe"},
	} {
		archive, binary, err := assetNames(tc.goos, tc.goarch)
		if err != nil || archive != tc.archive || binary != tc.binary {
			t.Errorf("assetNames(%s, %s) = %q, %q, %v; want %q, %q", tc.goos, tc.goarch, archive, binary, err, tc.archive, tc.binary)
		}
	}
}

func TestReportedVersion(t *testing.T) {
	for output, want := range map[string]string{
		"vf 0.368.0\n": "0.368.0",
		"vf v0.368.0\nBuilt: 2026-12-14T22:26:10Z\n": "0.368.0",
		"vf 0.368.0-rc.1": "0.368.0-rc.1",
		"something else":  "",
		"":                "",
	} {
		if got := reportedVersion(output); got != want {
			t.Errorf("reportedVersion(%q) = %q, want %q", output, got, want)
		}
	}
}
