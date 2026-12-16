package update

import (
	"context"
	"fmt"
	"path"
	"strings"
)

const (
	npmPackage     = "@voiceflow/cli"
	goPackage      = "github.com/voiceflow/cli/cmd/vf"
	installShURL   = "https://raw.githubusercontent.com/voiceflow/cli/HEAD/scripts/install.sh"
	installPs1URL  = "https://raw.githubusercontent.com/voiceflow/cli/HEAD/scripts/install.ps1"
	releasesURL    = "https://github.com/voiceflow/cli/releases"
	installDocsURL = "https://github.com/voiceflow/cli#cli-installation"
)

// Report is the outcome of an update check.
type Report struct {
	CurrentVersion string `json:"currentVersion"`
	LatestVersion  string `json:"latestVersion,omitempty"`
	// TargetVersion is the version asked for with --version, in place of the latest.
	TargetVersion   string `json:"targetVersion,omitempty"`
	UpdateAvailable bool   `json:"updateAvailable"`
	// Updated is set when vf update replaced the binary.
	Updated        bool   `json:"updated,omitempty"`
	InstallMethod  Method `json:"installMethod"`
	PackageManager string `json:"packageManager,omitempty"`
	Executable     string `json:"executable,omitempty"`
	ProjectDir     string `json:"projectDir,omitempty"`
	Source         Source `json:"source,omitempty"`
	// Command updates vf when run by the user; empty when there is nothing to run.
	Command string `json:"command,omitempty"`
	// Note explains anything about the channel the command alone does not.
	Note string `json:"note,omitempty"`
}

// Check builds the report for install. It contacts the channel's version
// source, except for a dev build, which has no release to compare with.
func Check(ctx context.Context, checker *Checker, install Install, goos string) (Report, error) {
	report := Report{
		CurrentVersion: install.Version,
		InstallMethod:  install.Method,
		PackageManager: install.PackageManager,
		Executable:     install.Executable,
		ProjectDir:     install.ProjectDir,
	}
	if install.Method == MethodDev {
		return devReport(install), nil
	}

	report.Source = SourceFor(install.Method)
	latest, err := checker.Latest(ctx, report.Source)
	if err != nil {
		return report, err
	}
	report.LatestVersion = latest
	report.UpdateAvailable = newerThan(latest, install.Version)
	if report.UpdateAvailable {
		report.Command, report.Note = instructions(install, latest, goos)
	}
	return report, nil
}

// devReport is the report for a source build, which has no release to update to.
func devReport(install Install) Report {
	return Report{
		CurrentVersion: install.Version,
		InstallMethod:  install.Method,
		Executable:     install.Executable,
		Note:           "This is a development build, so there is no release to update to. Build from the latest source, or install a release: " + installDocsURL,
	}
}

// Target builds the report for moving install to a version the user named,
// which may be older than the running one. Nothing is contacted: whether the
// release exists is found out when it is downloaded.
func Target(install Install, version, goos string) Report {
	version = strings.TrimPrefix(version, "v")
	if install.Method == MethodDev {
		return devReport(install)
	}
	report := Report{
		CurrentVersion:  install.Version,
		TargetVersion:   version,
		UpdateAvailable: version != install.Version,
		InstallMethod:   install.Method,
		PackageManager:  install.PackageManager,
		Executable:      install.Executable,
		ProjectDir:      install.ProjectDir,
	}
	if report.UpdateAvailable {
		report.Command, report.Note = instructions(install, version, goos)
		if install.Method == MethodHomebrew {
			// brew upgrade installs the formula's current version, whatever
			// was asked for, so it is no answer to a request for another one.
			report.Command = ""
			report.Note = "Homebrew installs only the formula's current version, so vf cannot move a Homebrew install to " + version + ". To get the latest, run: brew upgrade " + install.Formula
		}
	}
	return report
}

// instructions returns the command that installs version through the
// install's channel, and a note on anything the command does not say.
func instructions(install Install, version, goos string) (command, note string) {
	pinned := npmPackage + "@" + version
	switch install.Method {
	case MethodHomebrew:
		return "brew upgrade " + install.Formula, ""

	case MethodGo:
		return "go install " + goPackage + "@v" + version, ""

	case MethodNpmGlobal:
		switch install.PackageManager {
		case PackageManagerPnpm:
			return "pnpm add -g " + pinned, ""
		case PackageManagerYarn:
			return "yarn global add " + pinned, ""
		case PackageManagerBun:
			return "bun add -g " + pinned, ""
		case PackageManagerVolta:
			return "volta install " + pinned, ""
		}
		return "npm install -g " + pinned, ""

	case MethodNpmLocal:
		return localInstructions(install, pinned)

	case MethodNpx:
		note = "This copy was run from a package runner's cache, which can hold an old version. Ask for the version explicitly."
		switch install.PackageManager {
		case PackageManagerBun:
			return "bunx " + pinned, note
		case PackageManagerPnpm:
			return "pnpm dlx " + pinned, note
		}
		return "npx -y " + pinned, note

	case MethodScript:
		// vf replaces a script install itself. The command names this binary
		// by path: a bare vf could be another copy earlier on PATH, or none.
		return VFCommand(goos, install.Executable, "update --version "+version), ""
	}

	// An unknown install reinstalls with the install script, into the
	// directory the binary is in now, so no second copy appears earlier on PATH.
	note = "vf could not tell how this copy was installed. If you installed it with a package manager, update it there instead. To replace this binary in place, run: " +
		VFCommand(goos, install.Executable, "update --force --version "+version) + ". Releases: " + releasesURL
	return scriptCommand(goos, executableDir(goos, install.Executable), version), note
}

// localInstructions returns the command and note for a project dependency.
// pnpm update -r and yarn up update every workspace package that depends on
// vf; the other package managers update the package they are run in, so in a
// workspace the note sends the user to the package that depends on vf.
func localInstructions(install Install, pinned string) (command, note string) {
	note = fmt.Sprintf("vf is a dependency of the project in %s, so its version is set there. Run the command in that directory.", install.ProjectDir)
	switch install.PackageManager {
	case PackageManagerPnpm:
		if install.Workspace {
			note = fmt.Sprintf("vf is a dependency in the workspace at %s. Run the command in that directory; it updates every workspace package that depends on vf.", install.ProjectDir)
		}
		return "pnpm update -r " + pinned, note
	case PackageManagerYarnBerry:
		if install.Workspace {
			note = fmt.Sprintf("vf is a dependency in the workspace at %s. Run the command in that directory; it updates every workspace package that depends on vf.", install.ProjectDir)
		}
		return "yarn up " + pinned, note
	}
	if install.Workspace {
		note = fmt.Sprintf("vf is installed in the workspace at %s. Run the command in the workspace package that depends on vf.", install.ProjectDir)
	}
	switch install.PackageManager {
	case PackageManagerYarn:
		return "yarn upgrade " + pinned, note
	case PackageManagerBun:
		return "bun add " + pinned, note
	}
	return "npm install " + pinned, note
}

// scriptCommand returns the install script invocation that installs version
// into dir.
func scriptCommand(goos, dir, version string) string {
	if goos == "windows" {
		return fmt.Sprintf("$env:VF_INSTALL_DIR=%s; $env:VF_VERSION='v%s'; iwr -useb %s | iex", powershellQuote(dir), version, installPs1URL)
	}
	return fmt.Sprintf("curl -fsSL %s | VF_INSTALL_DIR=%s VF_VERSION=v%s bash", installShURL, shellQuote(dir), version)
}

// executableDir returns the directory of executable, a path on goos.
func executableDir(goos, executable string) string {
	if goos == "windows" {
		if i := strings.LastIndexAny(executable, `\/`); i >= 0 {
			return executable[:i]
		}
		return "."
	}
	return path.Dir(executable)
}

// VFCommand returns a command line that runs the vf at executable with args,
// for a POSIX shell or, on Windows, for PowerShell like the install command.
func VFCommand(goos, executable, args string) string {
	if goos == "windows" {
		return "& " + powershellQuote(executable) + " " + args
	}
	return shellQuote(executable) + " " + args
}

// shellQuote quotes s for a POSIX shell when it holds anything but safe characters.
func shellQuote(s string) string {
	if s != "" && strings.Trim(s, "abcdefghijklmnopqrstuvwxyzABCDEFGHIJKLMNOPQRSTUVWXYZ0123456789/._-+") == "" {
		return s
	}
	return "'" + strings.ReplaceAll(s, "'", `'\''`) + "'"
}

// powershellQuote returns s as a PowerShell single-quoted string.
func powershellQuote(s string) string {
	return "'" + strings.ReplaceAll(s, "'", "''") + "'"
}
