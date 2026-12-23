package update

import (
	"errors"
	"os"
	"strings"
	"testing"
)

// detectCase describes one install to detect. Release builds are the
// default; set dev for a binary without goreleaser's ldflags.
type detectCase struct {
	name          string
	goos          string
	executable    string
	home          string
	env           map[string]string
	files         []string
	fileContents  map[string]string
	symlinks      map[string]string
	receipt       *Receipt
	dev           bool
	moduleVersion string
	// goEnv is what go env GOBIN GOPATH prints, as "gobin\ngopath"; empty
	// means go is not installed.
	goEnv string

	wantMethod         Method
	wantPackageManager string
	wantProjectDir     string
	wantWorkspace      bool
	wantFormula        string
	wantVersion        string
}

func (tc detectCase) environment() Environment {
	files := make(map[string]bool, len(tc.files))
	for _, f := range tc.files {
		files[f] = true
	}
	env := Environment{
		GOOS:       tc.goos,
		Executable: tc.executable,
		Home:       tc.home,
		Getenv:     func(name string) string { return tc.env[name] },
		FileExists: func(name string) bool { return files[name] || tc.fileContents[name] != "" },
		ReadFile: func(name string) ([]byte, error) {
			if contents, ok := tc.fileContents[name]; ok {
				return []byte(contents), nil
			}
			return nil, os.ErrNotExist
		},
		EvalSymlinks: func(name string) (string, error) {
			if target, ok := tc.symlinks[name]; ok {
				return target, nil
			}
			return name, nil
		},
		Version:       "0.360.0",
		BuildTime:     "2026-12-01T00:00:00Z",
		ModuleVersion: tc.moduleVersion,
		Receipt:       tc.receipt,
	}
	if env.GOOS == "" {
		env.GOOS = "darwin"
	}
	if tc.dev {
		env.BuildTime = ""
	}
	env.GoEnv = func() (string, string, error) {
		gobin, gopath, ok := strings.Cut(tc.goEnv, "\n")
		if !ok {
			return "", "", errors.New("go: not found")
		}
		return gobin, gopath, nil
	}
	return env
}

func TestDetect(t *testing.T) {
	for _, tc := range []detectCase{
		{
			name:       "install script in /usr/local/bin",
			executable: "/usr/local/bin/vf",
			home:       "/Users/ada",
			wantMethod: MethodScript,
		},
		{
			name:       "install script fallback in ~/.local/bin",
			goos:       "linux",
			executable: "/home/ada/.local/bin/vf",
			home:       "/home/ada",
			wantMethod: MethodScript,
		},
		{
			name:       "install script on Windows",
			goos:       "windows",
			executable: `C:\Users\Ada\AppData\Local\Programs\vf\vf.exe`,
			env:        map[string]string{"LOCALAPPDATA": `C:\Users\ada\AppData\Local`},
			wantMethod: MethodScript,
		},
		{
			name:       "install script in a custom VF_INSTALL_DIR, from the receipt",
			executable: "/opt/tools/vf",
			receipt:    &Receipt{Method: MethodScript, Path: "/opt/tools/vf", Version: "0.360.0"},
			wantMethod: MethodScript,
		},
		{
			name:       "receipt written through a symlinked directory",
			goos:       "linux",
			executable: "/data/tools/vf",
			receipt:    &Receipt{Method: MethodScript, Path: "/home/ada/tools/vf"},
			symlinks:   map[string]string{"/home/ada/tools/vf": "/data/tools/vf"},
			wantMethod: MethodScript,
		},
		{
			name:       "receipt on Windows ignores case",
			goos:       "windows",
			executable: `D:\Tools\vf.exe`,
			receipt:    &Receipt{Method: MethodScript, Path: `d:\tools\VF.EXE`},
			wantMethod: MethodScript,
		},
		{
			name:       "receipt for another copy",
			executable: "/opt/tools/vf",
			receipt:    &Receipt{Method: MethodScript, Path: "/usr/local/opt/vf"},
			wantMethod: MethodUnknown,
		},
		{
			name:               "receipt does not override an npm install",
			executable:         "/opt/homebrew/lib/node_modules/@voiceflow/cli-darwin-arm64/bin/vf",
			receipt:            &Receipt{Method: MethodScript, Path: "/opt/homebrew/lib/node_modules/@voiceflow/cli-darwin-arm64/bin/vf"},
			wantMethod:         MethodNpmGlobal,
			wantPackageManager: PackageManagerNpm,
		},
		{
			name:       "release binary in a custom directory",
			executable: "/opt/tools/vf",
			home:       "/Users/ada",
			wantMethod: MethodUnknown,
		},
		{
			name:        "Homebrew on Apple silicon",
			executable:  "/opt/homebrew/Cellar/vf/0.360.0/bin/vf",
			wantMethod:  MethodHomebrew,
			wantFormula: "vf",
		},
		{
			name:        "Homebrew on Linux, from a tap",
			goos:        "linux",
			executable:  "/home/linuxbrew/.linuxbrew/Cellar/voiceflow-cli/0.360.0/bin/vf",
			wantMethod:  MethodHomebrew,
			wantFormula: "voiceflow-cli",
		},
		{
			name:               "npm global under nvm",
			executable:         "/Users/ada/.nvm/versions/node/v20.19.6/lib/node_modules/@voiceflow/cli-darwin-arm64/bin/vf",
			wantMethod:         MethodNpmGlobal,
			wantPackageManager: PackageManagerNpm,
		},
		{
			name:               "npm global under Homebrew node",
			executable:         "/opt/homebrew/lib/node_modules/@voiceflow/cli-darwin-arm64/bin/vf",
			wantMethod:         MethodNpmGlobal,
			wantPackageManager: PackageManagerNpm,
		},
		{
			name:               "npm global on Windows",
			goos:               "windows",
			executable:         `C:\Users\Ada\AppData\Roaming\npm\node_modules\@voiceflow\cli-win32-x64\bin\vf.exe`,
			wantMethod:         MethodNpmGlobal,
			wantPackageManager: PackageManagerNpm,
		},
		{
			name:               "pnpm global",
			executable:         "/Users/ada/Library/pnpm/global/5/node_modules/.pnpm/@voiceflow+cli-darwin-arm64@0.360.0/node_modules/@voiceflow/cli-darwin-arm64/bin/vf",
			wantMethod:         MethodNpmGlobal,
			wantPackageManager: PackageManagerPnpm,
		},
		{
			name:               "yarn classic global",
			goos:               "linux",
			executable:         "/home/ada/.config/yarn/global/node_modules/@voiceflow/cli-linux-x64/bin/vf",
			wantMethod:         MethodNpmGlobal,
			wantPackageManager: PackageManagerYarn,
		},
		{
			name:               "yarn classic global on Windows",
			goos:               "windows",
			executable:         `C:\Users\Ada\AppData\Local\Yarn\Data\global\node_modules\@voiceflow\cli-win32-x64\bin\vf.exe`,
			wantMethod:         MethodNpmGlobal,
			wantPackageManager: PackageManagerYarn,
		},
		{
			name:               "bun global",
			executable:         "/Users/ada/.bun/install/global/node_modules/@voiceflow/cli-darwin-arm64/bin/vf",
			wantMethod:         MethodNpmGlobal,
			wantPackageManager: PackageManagerBun,
		},
		{
			name:               "Volta",
			executable:         "/Users/ada/.volta/tools/image/packages/@voiceflow/cli/lib/node_modules/@voiceflow/cli-darwin-arm64/bin/vf",
			wantMethod:         MethodNpmGlobal,
			wantPackageManager: PackageManagerVolta,
		},
		{
			name:               "Volta on Windows",
			goos:               "windows",
			executable:         `C:\Users\Ada\AppData\Local\Volta\tools\image\packages\@voiceflow\cli\node_modules\@voiceflow\cli-win32-x64\bin\vf.exe`,
			wantMethod:         MethodNpmGlobal,
			wantPackageManager: PackageManagerVolta,
		},
		{
			name:               "npm global under Homebrew node's keg",
			executable:         "/opt/homebrew/Cellar/node/24.0.0/lib/node_modules/@voiceflow/cli-darwin-arm64/bin/vf",
			wantMethod:         MethodNpmGlobal,
			wantPackageManager: PackageManagerNpm,
		},
		{
			name:               "yarn berry Plug'n'Play project dependency",
			executable:         "/Users/ada/code/bot/.yarn/unplugged/@voiceflow-cli-darwin-arm64-npm-0.360.0-1a2b3c4d5e/node_modules/@voiceflow/cli-darwin-arm64/bin/vf",
			files:              []string{"/Users/ada/code/bot/package.json", "/Users/ada/code/bot/yarn.lock", "/Users/ada/code/bot/.yarnrc.yml"},
			wantMethod:         MethodNpmLocal,
			wantPackageManager: PackageManagerYarnBerry,
			wantProjectDir:     "/Users/ada/code/bot",
		},
		{
			name:               "npx",
			executable:         "/Users/ada/.npm/_npx/2b1c3d/node_modules/@voiceflow/cli-darwin-arm64/bin/vf",
			wantMethod:         MethodNpx,
			wantPackageManager: PackageManagerNpm,
		},
		{
			name:               "npx on Windows",
			goos:               "windows",
			executable:         `C:\Users\Ada\AppData\Local\npm-cache\_npx\2b1c3d\node_modules\@voiceflow\cli-win32-x64\bin\vf.exe`,
			wantMethod:         MethodNpx,
			wantPackageManager: PackageManagerNpm,
		},
		{
			name:               "bunx",
			goos:               "linux",
			executable:         "/tmp/bunx-1000-@voiceflow/cli@latest/node_modules/@voiceflow/cli-linux-x64/bin/vf",
			wantMethod:         MethodNpx,
			wantPackageManager: PackageManagerBun,
		},
		{
			name:               "pnpm dlx",
			executable:         "/Users/ada/Library/Caches/pnpm/dlx/abc123/node_modules/.pnpm/@voiceflow+cli-darwin-arm64@0.360.0/node_modules/@voiceflow/cli-darwin-arm64/bin/vf",
			wantMethod:         MethodNpx,
			wantPackageManager: PackageManagerPnpm,
		},
		{
			name:               "npm project dependency",
			executable:         "/Users/ada/code/bot/node_modules/@voiceflow/cli-darwin-arm64/bin/vf",
			files:              []string{"/Users/ada/code/bot/package.json", "/Users/ada/code/bot/package-lock.json"},
			wantMethod:         MethodNpmLocal,
			wantPackageManager: PackageManagerNpm,
			wantProjectDir:     "/Users/ada/code/bot",
		},
		{
			name:               "project dependency in a directory named lib",
			executable:         "/Users/ada/lib/node_modules/@voiceflow/cli-darwin-arm64/bin/vf",
			files:              []string{"/Users/ada/lib/package.json"},
			wantMethod:         MethodNpmLocal,
			wantPackageManager: PackageManagerNpm,
			wantProjectDir:     "/Users/ada/lib",
		},
		{
			name:               "pnpm project dependency",
			executable:         "/Users/ada/code/bot/node_modules/.pnpm/@voiceflow+cli-darwin-arm64@0.360.0/node_modules/@voiceflow/cli-darwin-arm64/bin/vf",
			files:              []string{"/Users/ada/code/bot/package.json"},
			wantMethod:         MethodNpmLocal,
			wantPackageManager: PackageManagerPnpm,
			wantProjectDir:     "/Users/ada/code/bot",
		},
		{
			name:               "yarn berry project dependency",
			executable:         "/Users/ada/code/bot/node_modules/@voiceflow/cli-darwin-arm64/bin/vf",
			files:              []string{"/Users/ada/code/bot/package.json", "/Users/ada/code/bot/yarn.lock", "/Users/ada/code/bot/.yarnrc.yml"},
			wantMethod:         MethodNpmLocal,
			wantPackageManager: PackageManagerYarnBerry,
			wantProjectDir:     "/Users/ada/code/bot",
		},
		{
			name:               "yarn classic project dependency",
			executable:         "/Users/ada/code/bot/node_modules/@voiceflow/cli-darwin-arm64/bin/vf",
			files:              []string{"/Users/ada/code/bot/package.json", "/Users/ada/code/bot/yarn.lock"},
			wantMethod:         MethodNpmLocal,
			wantPackageManager: PackageManagerYarn,
			wantProjectDir:     "/Users/ada/code/bot",
		},
		{
			name:               "bun project dependency",
			executable:         "/Users/ada/code/bot/node_modules/@voiceflow/cli-darwin-arm64/bin/vf",
			files:              []string{"/Users/ada/code/bot/package.json", "/Users/ada/code/bot/bun.lock"},
			wantMethod:         MethodNpmLocal,
			wantPackageManager: PackageManagerBun,
			wantProjectDir:     "/Users/ada/code/bot",
		},
		{
			name:               "project dependency on Windows keeps the path's case",
			goos:               "windows",
			executable:         `C:\Code\Bot\node_modules\@voiceflow\cli-win32-x64\bin\vf.exe`,
			files:              []string{`C:\Code\Bot\package.json`, `C:\Code\Bot\pnpm-lock.yaml`},
			wantMethod:         MethodNpmLocal,
			wantPackageManager: PackageManagerPnpm,
			wantProjectDir:     `C:\Code\Bot`,
		},
		{
			name:          "go install into ~/go/bin",
			executable:    "/Users/ada/go/bin/vf",
			home:          "/Users/ada",
			dev:           true,
			moduleVersion: "v0.368.0",
			wantMethod:    MethodGo,
			wantVersion:   "0.368.0",
		},
		{
			name:               "pnpm workspace",
			executable:         "/Users/ada/code/mono/node_modules/.pnpm/@voiceflow+cli-darwin-arm64@0.360.0/node_modules/@voiceflow/cli-darwin-arm64/bin/vf",
			files:              []string{"/Users/ada/code/mono/package.json", "/Users/ada/code/mono/pnpm-workspace.yaml"},
			wantMethod:         MethodNpmLocal,
			wantPackageManager: PackageManagerPnpm,
			wantProjectDir:     "/Users/ada/code/mono",
			wantWorkspace:      true,
		},
		{
			name:               "npm workspace",
			executable:         "/Users/ada/code/mono/node_modules/@voiceflow/cli-darwin-arm64/bin/vf",
			fileContents:       map[string]string{"/Users/ada/code/mono/package.json": `{"private":true,"workspaces":["packages/*"]}`},
			wantMethod:         MethodNpmLocal,
			wantPackageManager: PackageManagerNpm,
			wantProjectDir:     "/Users/ada/code/mono",
			wantWorkspace:      true,
		},
		{
			name:               "npm project that is not a workspace",
			executable:         "/Users/ada/code/bot/node_modules/@voiceflow/cli-darwin-arm64/bin/vf",
			fileContents:       map[string]string{"/Users/ada/code/bot/package.json": `{"name":"bot","workspaces":null}`},
			wantMethod:         MethodNpmLocal,
			wantPackageManager: PackageManagerNpm,
			wantProjectDir:     "/Users/ada/code/bot",
		},
		{
			name:          "go install into a symlinked GOBIN",
			goos:          "linux",
			executable:    "/data/gobin/vf",
			env:           map[string]string{"GOBIN": "/home/ada/bin"},
			symlinks:      map[string]string{"/home/ada/bin": "/data/gobin"},
			dev:           true,
			moduleVersion: "v0.368.0",
			wantMethod:    MethodGo,
			wantVersion:   "0.368.0",
		},
		{
			name:          "go install into GOBIN",
			goos:          "linux",
			executable:    "/opt/gobin/vf",
			env:           map[string]string{"GOBIN": "/opt/gobin/"},
			dev:           true,
			moduleVersion: "v0.368.0",
			wantMethod:    MethodGo,
			wantVersion:   "0.368.0",
		},
		{
			name:          "go install into a GOPATH entry on Windows",
			goos:          "windows",
			executable:    `D:\go\bin\vf.exe`,
			env:           map[string]string{"GOPATH": `C:\other;D:\go`},
			dev:           true,
			moduleVersion: "v0.368.0",
			wantMethod:    MethodGo,
			wantVersion:   "0.368.0",
		},
		{
			name:          "go install into a GOBIN set with go env -w",
			goos:          "linux",
			executable:    "/home/ada/tools/vf",
			home:          "/home/ada",
			goEnv:         "/home/ada/tools\n/home/ada/go",
			dev:           true,
			moduleVersion: "v0.368.0",
			wantMethod:    MethodGo,
			wantVersion:   "0.368.0",
		},
		{
			name:          "go install into a GOPATH set with go env -w on Windows",
			goos:          "windows",
			executable:    `E:\gopath\bin\vf.exe`,
			goEnv:         "\nC:\\Users\\ada\\go;E:\\gopath",
			dev:           true,
			moduleVersion: "v0.368.0",
			wantMethod:    MethodGo,
			wantVersion:   "0.368.0",
		},
		{
			name:          "source build at a tag outside the Go bin directory",
			executable:    "/Users/ada/code/cli/vf",
			home:          "/Users/ada",
			dev:           true,
			moduleVersion: "v0.368.0",
			wantMethod:    MethodDev,
			wantVersion:   "0.368.0",
		},
		{
			name:          "source build with uncommitted changes",
			executable:    "/Users/ada/go/bin/vf",
			home:          "/Users/ada",
			dev:           true,
			moduleVersion: "v0.368.1-0.20261216120000-1f1abf0aaa69+dirty",
			wantMethod:    MethodDev,
			wantVersion:   "0.368.1-0.20261216120000-1f1abf0aaa69+dirty",
		},
		{
			name:          "source build without VCS information",
			executable:    "/Users/ada/code/cli/vf",
			dev:           true,
			moduleVersion: "(devel)",
			wantMethod:    MethodDev,
			wantVersion:   "0.360.0",
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			got := Detect(tc.environment())
			wantVersion := tc.wantVersion
			if wantVersion == "" {
				wantVersion = "0.360.0"
			}
			if got.Method != tc.wantMethod ||
				got.PackageManager != tc.wantPackageManager ||
				got.ProjectDir != tc.wantProjectDir ||
				got.Workspace != tc.wantWorkspace ||
				got.Formula != tc.wantFormula ||
				got.Version != wantVersion {
				t.Fatalf("Detect() = %+v\nwant method %q, package manager %q, project %q, formula %q, version %q",
					got, tc.wantMethod, tc.wantPackageManager, tc.wantProjectDir, tc.wantFormula, wantVersion)
			}
		})
	}
}
