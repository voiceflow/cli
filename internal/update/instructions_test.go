package update

import (
	"context"
	"net/http"
	"strings"
	"testing"
)

func TestInstructions(t *testing.T) {
	for _, tc := range []struct {
		name        string
		install     Install
		goos        string
		wantCommand string
		wantNote    string
	}{
		{
			name:        "install script",
			install:     Install{Method: MethodScript, Executable: "/usr/local/bin/vf"},
			goos:        "darwin",
			wantCommand: "/usr/local/bin/vf update --version 0.368.0",
		},
		{
			name:        "install script in a directory that needs quoting",
			install:     Install{Method: MethodScript, Executable: "/Users/ada/my tools/vf"},
			goos:        "darwin",
			wantCommand: "'/Users/ada/my tools/vf' update --version 0.368.0",
		},
		{
			name:        "install script on Windows",
			install:     Install{Method: MethodScript, Executable: `C:\Users\Ada O'Neil\vf\vf.exe`},
			goos:        "windows",
			wantCommand: `& 'C:\Users\Ada O''Neil\vf\vf.exe' update --version 0.368.0`,
		},
		{
			name:        "unknown install",
			install:     Install{Method: MethodUnknown, Executable: "/opt/tools/vf"},
			goos:        "linux",
			wantCommand: "curl -fsSL https://raw.githubusercontent.com/voiceflow/cli/HEAD/scripts/install.sh | VF_INSTALL_DIR=/opt/tools VF_VERSION=v0.368.0 bash",
			wantNote:    "/opt/tools/vf update --force --version 0.368.0",
		},
		{
			name:        "install script in a directory that needs quoting",
			install:     Install{Method: MethodUnknown, Executable: "/Users/ada/my tools/it's/vf"},
			goos:        "darwin",
			wantCommand: `curl -fsSL https://raw.githubusercontent.com/voiceflow/cli/HEAD/scripts/install.sh | VF_INSTALL_DIR='/Users/ada/my tools/it'\''s' VF_VERSION=v0.368.0 bash`,
			wantNote:    "could not tell how this copy was installed",
		},
		{
			name:        "unknown install on Windows",
			install:     Install{Method: MethodUnknown, Executable: `C:\Users\Ada\AppData\Local\Programs\vf\vf.exe`},
			goos:        "windows",
			wantCommand: `$env:VF_INSTALL_DIR='C:\Users\Ada\AppData\Local\Programs\vf'; $env:VF_VERSION='v0.368.0'; iwr -useb https://raw.githubusercontent.com/voiceflow/cli/HEAD/scripts/install.ps1 | iex`,
		},
		{
			name:        "Homebrew",
			install:     Install{Method: MethodHomebrew, Formula: "vf"},
			wantCommand: "brew upgrade vf",
		},
		{
			name:        "go install",
			install:     Install{Method: MethodGo},
			wantCommand: "go install github.com/voiceflow/cli/cmd/vf@v0.368.0",
		},
		{
			name:        "npm global",
			install:     Install{Method: MethodNpmGlobal, PackageManager: PackageManagerNpm},
			wantCommand: "npm install -g @voiceflow/cli@0.368.0",
		},
		{
			name:        "pnpm global",
			install:     Install{Method: MethodNpmGlobal, PackageManager: PackageManagerPnpm},
			wantCommand: "pnpm add -g @voiceflow/cli@0.368.0",
		},
		{
			name:        "yarn global",
			install:     Install{Method: MethodNpmGlobal, PackageManager: PackageManagerYarn},
			wantCommand: "yarn global add @voiceflow/cli@0.368.0",
		},
		{
			name:        "bun global",
			install:     Install{Method: MethodNpmGlobal, PackageManager: PackageManagerBun},
			wantCommand: "bun add -g @voiceflow/cli@0.368.0",
		},
		{
			name:        "Volta",
			install:     Install{Method: MethodNpmGlobal, PackageManager: PackageManagerVolta},
			wantCommand: "volta install @voiceflow/cli@0.368.0",
		},
		{
			name:        "npm project dependency",
			install:     Install{Method: MethodNpmLocal, PackageManager: PackageManagerNpm, ProjectDir: "/Users/ada/code/bot"},
			wantCommand: "npm install @voiceflow/cli@0.368.0",
			wantNote:    "project in /Users/ada/code/bot",
		},
		{
			name:        "pnpm project dependency",
			install:     Install{Method: MethodNpmLocal, PackageManager: PackageManagerPnpm, ProjectDir: "/p"},
			wantCommand: "pnpm update -r @voiceflow/cli@0.368.0",
		},
		{
			name:        "pnpm workspace",
			install:     Install{Method: MethodNpmLocal, PackageManager: PackageManagerPnpm, ProjectDir: "/p", Workspace: true},
			wantCommand: "pnpm update -r @voiceflow/cli@0.368.0",
			wantNote:    "updates every workspace package that depends on vf",
		},
		{
			name:        "yarn berry workspace",
			install:     Install{Method: MethodNpmLocal, PackageManager: PackageManagerYarnBerry, ProjectDir: "/p", Workspace: true},
			wantCommand: "yarn up @voiceflow/cli@0.368.0",
			wantNote:    "updates every workspace package that depends on vf",
		},
		{
			name:        "npm workspace",
			install:     Install{Method: MethodNpmLocal, PackageManager: PackageManagerNpm, ProjectDir: "/p", Workspace: true},
			wantCommand: "npm install @voiceflow/cli@0.368.0",
			wantNote:    "in the workspace package that depends on vf",
		},
		{
			name:        "yarn classic project dependency",
			install:     Install{Method: MethodNpmLocal, PackageManager: PackageManagerYarn, ProjectDir: "/p"},
			wantCommand: "yarn upgrade @voiceflow/cli@0.368.0",
		},
		{
			name:        "yarn berry project dependency",
			install:     Install{Method: MethodNpmLocal, PackageManager: PackageManagerYarnBerry, ProjectDir: "/p"},
			wantCommand: "yarn up @voiceflow/cli@0.368.0",
		},
		{
			name:        "bun project dependency",
			install:     Install{Method: MethodNpmLocal, PackageManager: PackageManagerBun, ProjectDir: "/p"},
			wantCommand: "bun add @voiceflow/cli@0.368.0",
		},
		{
			name:        "npx",
			install:     Install{Method: MethodNpx, PackageManager: PackageManagerNpm},
			wantCommand: "npx -y @voiceflow/cli@0.368.0",
			wantNote:    "cache",
		},
		{
			name:        "bunx",
			install:     Install{Method: MethodNpx, PackageManager: PackageManagerBun},
			wantCommand: "bunx @voiceflow/cli@0.368.0",
		},
		{
			name:        "pnpm dlx",
			install:     Install{Method: MethodNpx, PackageManager: PackageManagerPnpm},
			wantCommand: "pnpm dlx @voiceflow/cli@0.368.0",
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			command, note := instructions(tc.install, "0.368.0", tc.goos)
			if command != tc.wantCommand {
				t.Errorf("command = %q\nwant      %q", command, tc.wantCommand)
			}
			if !strings.Contains(note, tc.wantNote) {
				t.Errorf("note = %q, want it to contain %q", note, tc.wantNote)
			}
		})
	}
}

func TestCheckReportsAnUpdateFromTheChannelsSource(t *testing.T) {
	checker := testChecker(t, releaseServer("v0.368.0", "0.331.0", "v0.368.0"))

	report, err := Check(context.Background(), checker, Install{Method: MethodScript, Version: "0.360.0", Executable: "/usr/local/bin/vf"}, "linux")
	if err != nil {
		t.Fatal(err)
	}
	if !report.UpdateAvailable || report.LatestVersion != "0.368.0" || report.Source != SourceGitHub || report.Command == "" {
		t.Fatalf("script report = %+v, want an update to 0.368.0 from GitHub with a command", report)
	}

	// npm lags GitHub here, so an npm install is not offered 0.368.0.
	report, err = Check(context.Background(), checker, Install{Method: MethodNpmGlobal, PackageManager: PackageManagerNpm, Version: "0.360.0"}, "linux")
	if err != nil {
		t.Fatal(err)
	}
	if report.UpdateAvailable || report.LatestVersion != "0.331.0" || report.Command != "" {
		t.Fatalf("npm report = %+v, want no update and no command", report)
	}
}

func TestCheckDoesNotContactAnythingForADevBuild(t *testing.T) {
	checker := testChecker(t, func(w http.ResponseWriter, r *http.Request) {
		t.Errorf("unexpected request to %s", r.URL)
	})
	report, err := Check(context.Background(), checker, Install{Method: MethodDev, Version: "0.2.367"}, "darwin")
	if err != nil {
		t.Fatal(err)
	}
	if report.UpdateAvailable || report.Command != "" || report.Note == "" {
		t.Fatalf("dev report = %+v, want no update, no command and a note", report)
	}
}

func TestCheckReturnsTheLookupError(t *testing.T) {
	checker := testChecker(t, func(w http.ResponseWriter, r *http.Request) {
		http.Error(w, "unavailable", http.StatusServiceUnavailable)
	})
	if _, err := Check(context.Background(), checker, Install{Method: MethodGo, Version: "0.360.0"}, "linux"); err == nil {
		t.Fatal("Check succeeded, want the lookup error")
	}
}

func TestTargetPinsTheVersionForEveryChannel(t *testing.T) {
	for _, install := range []Install{
		{Method: MethodScript, Executable: "/usr/local/bin/vf"},
		{Method: MethodNpmGlobal, PackageManager: PackageManagerNpm},
		{Method: MethodNpmLocal, PackageManager: PackageManagerPnpm, ProjectDir: "/p"},
		{Method: MethodNpx, PackageManager: PackageManagerNpm},
		{Method: MethodNpx, PackageManager: PackageManagerBun},
		{Method: MethodGo},
		{Method: MethodUnknown, Executable: "/opt/tools/vf"},
	} {
		install.Version = "0.368.0"
		report := Target(install, "0.360.0", "linux")
		if !strings.Contains(report.Command, "0.360.0") {
			t.Errorf("%s/%s: command %q does not install 0.360.0", install.Method, install.PackageManager, report.Command)
		}
	}
}

func TestTargetExplainsThatHomebrewCannotPin(t *testing.T) {
	report := Target(Install{Method: MethodHomebrew, Formula: "vf", Version: "0.368.0"}, "0.360.0", "darwin")
	if report.Command != "" || !strings.Contains(report.Note, "brew upgrade vf") {
		t.Fatalf("report = %+v, want no command and a note", report)
	}
}
