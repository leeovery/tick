package scripts_test

import (
	"bytes"
	"errors"
	"io/fs"
	"maps"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/leeovery/tick/internal/testutil"
)

// scriptPath returns the absolute path to install.sh.
func scriptPath(t *testing.T) string {
	t.Helper()
	return filepath.Join(testutil.FindRepoRoot(t), "scripts", "install.sh")
}

// loadScript reads install.sh and returns its contents as a string.
func loadScript(t *testing.T) string {
	t.Helper()
	data, err := os.ReadFile(scriptPath(t))
	if err != nil {
		t.Fatalf("cannot read install.sh: %v", err)
	}
	return string(data)
}

// runScript executes install.sh with the given environment variables and returns
// combined output plus the exit error (nil on success).
func runScript(t *testing.T, env map[string]string) (string, error) {
	t.Helper()
	script := scriptPath(t)
	cmd := exec.CommandContext(t.Context(), "bash", script)
	cmd.Env = cmd.Environ()
	for k, v := range env {
		cmd.Env = append(cmd.Env, k+"="+v)
	}
	out, err := cmd.CombinedOutput()
	return string(out), err
}

// extractTmpDir parses script output to find the TICK_TMPDIR= line and returns
// the path. Fatals if not found.
func extractTmpDir(t *testing.T, output string) string {
	t.Helper()
	for line := range strings.SplitSeq(output, "\n") {
		if after, ok := strings.CutPrefix(line, "TICK_TMPDIR="); ok {
			return after
		}
	}
	t.Fatal("could not find TICK_TMPDIR in output")
	return ""
}

// noBrewMessage is what install.sh prints when macOS has no brew.
const noBrewMessage = "Error: Homebrew is not installed, and tick installs on macOS through it\n" +
	"Install Homebrew, then run brew install leeovery/tools/tick.\n"

// unsupportedOS is install.sh's refusal of the operating system uname names.
func unsupportedOS(uname string) string {
	return "Error: unsupported operating system " + uname + ": this installer supports Linux and macOS only\n"
}

// lastLine returns output's last line, its line break kept.
func lastLine(output string) string {
	trimmed := strings.TrimSuffix(output, "\n")
	return trimmed[strings.LastIndex(trimmed, "\n")+1:] + "\n"
}

// assertRefused checks that the script, run as call, failed and printed want.
func assertRefused(t *testing.T, call, output string, err error, want string) {
	t.Helper()
	if err == nil {
		t.Errorf("%s succeeded, want a refusal; output: %q", call, output)
	}
	if output != want {
		t.Errorf("%s output = %q, want %q", call, output, want)
	}
}

// versionUnresolved is resolve_version's refusal when it finds no release tag.
const versionUnresolved = "Error: could not resolve the latest version from the GitHub API\n"

// assertVersionUnresolved checks that resolve_version failed, printing
// nothing to stdout and versionUnresolved to stderr.
func assertVersionUnresolved(t *testing.T, stdout, stderr string, err error) {
	t.Helper()
	assertRefused(t, "resolve_version()", stderr, err, versionUnresolved)
	if stdout != "" {
		t.Errorf("resolve_version() stdout = %q, want empty", stdout)
	}
}

// resolveVersionFrom runs resolve_version against a GitHub API answering body,
// with env set over the test's own environment.
func resolveVersionFrom(t *testing.T, body string, env map[string]string) (stdout, stderr string, err error) {
	t.Helper()
	release := filepath.Join(t.TempDir(), "latest.json")
	if err := os.WriteFile(release, []byte(body), 0o644); err != nil {
		t.Fatalf("write the release: %v", err)
	}
	all := map[string]string{
		"TICK_TEST_MODE": "resolve_version",
		"GITHUB_API":     "file://" + release,
	}
	maps.Copy(all, env)
	return runScriptSeparateOutputs(t, all)
}

func TestInstallScript(t *testing.T) {
	t.Run("script file exists", func(t *testing.T) {
		path := scriptPath(t)
		info, err := os.Stat(path)
		if err != nil {
			t.Fatalf("install.sh not found: %v", err)
		}
		if info.IsDir() {
			t.Fatalf("os.Stat(%q) is a directory, want a file", path)
		}
	})

	t.Run("script is executable", func(t *testing.T) {
		path := scriptPath(t)
		info, err := os.Stat(path)
		if err != nil {
			t.Fatalf("install.sh not found: %v", err)
		}
		if info.Mode()&0111 == 0 {
			t.Fatal("install.sh is not executable")
		}
	})

	t.Run("script has correct shebang", func(t *testing.T) {
		content := loadScript(t)
		firstLine, _, _ := strings.Cut(content, "\n")
		if firstLine != "#!/usr/bin/env bash" {
			t.Errorf("install.sh's first line = %q, want %q", firstLine, "#!/usr/bin/env bash")
		}
	})

	t.Run("script uses set -euo pipefail", func(t *testing.T) {
		content := loadScript(t)
		if !strings.Contains(content, "set -euo pipefail") {
			t.Error("install.sh must contain 'set -euo pipefail'")
		}
	})
}

func TestOSDetection(t *testing.T) {
	t.Run("detects macOS via uname -s returning Darwin", func(t *testing.T) {
		out, err := runScript(t, map[string]string{
			"TICK_TEST_UNAME_S": "Darwin",
			"TICK_TEST_MODE":    "detect_os",
		})
		if err != nil {
			t.Fatalf("detect_os(Darwin) error = %v; output: %s", err, out)
		}
		if out != "darwin\n" {
			t.Errorf("detect_os(Darwin) = %q, want %q", out, "darwin\n")
		}
	})

	t.Run("rejects unsupported OS with clear error", func(t *testing.T) {
		out, err := runScript(t, map[string]string{
			"TICK_TEST_UNAME_S": "Windows_NT",
			"TICK_TEST_MODE":    "detect_os",
		})
		assertRefused(t, "detect_os(Windows_NT)", out, err, unsupportedOS("Windows_NT"))
	})

	t.Run("accepts Linux OS", func(t *testing.T) {
		out, err := runScript(t, map[string]string{
			"TICK_TEST_UNAME_S": "Linux",
			"TICK_TEST_MODE":    "detect_os",
		})
		if err != nil {
			t.Fatalf("detect_os(Linux) error = %v; output: %s", err, out)
		}
		if out != "linux\n" {
			t.Errorf("detect_os(Linux) = %q, want %q", out, "linux\n")
		}
	})

	t.Run("rejects FreeBSD with clear error", func(t *testing.T) {
		out, err := runScript(t, map[string]string{
			"TICK_TEST_UNAME_S": "FreeBSD",
			"TICK_TEST_MODE":    "detect_os",
		})
		assertRefused(t, "detect_os(FreeBSD)", out, err, unsupportedOS("FreeBSD"))
	})
}

// detectArch runs install.sh's detect_arch on Linux with uname -m giving unameM.
func detectArch(t *testing.T, unameM string) (string, error) {
	t.Helper()
	return runScript(t, map[string]string{
		"TICK_TEST_UNAME_S": "Linux",
		"TICK_TEST_UNAME_M": unameM,
		"TICK_TEST_MODE":    "detect_arch",
	})
}

func TestArchDetection(t *testing.T) {
	tests := []struct {
		name   string
		unameM string
		want   string
	}{
		{"maps x86_64 to amd64", "x86_64", "amd64\n"},
		{"maps aarch64 to arm64", "aarch64", "arm64\n"},
		{"maps arm64 to arm64", "arm64", "arm64\n"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := detectArch(t, tt.unameM)
			if err != nil {
				t.Fatalf("detect_arch(%s) error = %v; output: %s", tt.unameM, err, got)
			}
			if got != tt.want {
				t.Errorf("detect_arch(%s) = %q, want %q", tt.unameM, got, tt.want)
			}
		})
	}
}

func TestArchDetectionRefusesAnUnsupportedArch(t *testing.T) {
	tests := []struct {
		name   string
		unameM string
	}{
		{"rejects i686 with error", "i686"},
		{"rejects ppc64le with error", "ppc64le"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			out, err := detectArch(t, tt.unameM)

			want := "Error: unsupported architecture " + tt.unameM + ": this installer supports x86_64, aarch64 and arm64\n"
			assertRefused(t, "detect_arch("+tt.unameM+")", out, err, want)
		})
	}
}

func TestURLConstruction(t *testing.T) {
	t.Run("constructs correct download URL from version os and arch", func(t *testing.T) {
		out, err := runScript(t, map[string]string{
			"TICK_TEST_UNAME_S": "Linux",
			"TICK_TEST_UNAME_M": "x86_64",
			"TICK_TEST_MODE":    "construct_url",
			"TICK_TEST_VERSION": "v1.2.3",
		})
		if err != nil {
			t.Fatalf("construct_url(v1.2.3, linux, amd64) error = %v; output: %s", err, out)
		}
		want := "https://github.com/leeovery/tick/releases/download/v1.2.3/tick_1.2.3_linux_amd64.tar.gz\n"
		if out != want {
			t.Errorf("construct_url(v1.2.3, linux, amd64) = %q, want %q", out, want)
		}
	})

	t.Run("constructs correct URL for arm64", func(t *testing.T) {
		out, err := runScript(t, map[string]string{
			"TICK_TEST_UNAME_S": "Linux",
			"TICK_TEST_UNAME_M": "aarch64",
			"TICK_TEST_MODE":    "construct_url",
			"TICK_TEST_VERSION": "v0.5.0",
		})
		if err != nil {
			t.Fatalf("construct_url(v0.5.0, linux, arm64) error = %v; output: %s", err, out)
		}
		want := "https://github.com/leeovery/tick/releases/download/v0.5.0/tick_0.5.0_linux_arm64.tar.gz\n"
		if out != want {
			t.Errorf("construct_url(v0.5.0, linux, arm64) = %q, want %q", out, want)
		}
	})

	t.Run("version without v prefix in filename", func(t *testing.T) {
		out, err := runScript(t, map[string]string{
			"TICK_TEST_UNAME_S": "Linux",
			"TICK_TEST_UNAME_M": "x86_64",
			"TICK_TEST_MODE":    "construct_url",
			"TICK_TEST_VERSION": "v10.20.30",
		})
		if err != nil {
			t.Fatalf("construct_url(v10.20.30, linux, amd64) error = %v; output: %s", err, out)
		}
		want := "https://github.com/leeovery/tick/releases/download/v10.20.30/tick_10.20.30_linux_amd64.tar.gz\n"
		if out != want {
			t.Errorf("construct_url(v10.20.30, linux, amd64) = %q, want %q", out, want)
		}
	})
}

func TestVersionResolution(t *testing.T) {
	const release = "{\n  \"url\": \"https://api.github.com/repos/leeovery/tick/releases/1\",\n  \"tag_name\": \"v1.2.3\",\n  \"name\": \"v1.2.3\"\n}\n"

	t.Run("reads the tag from the GitHub API's release through the first sed on PATH", func(t *testing.T) {
		out, stderr, err := resolveVersionFrom(t, release, nil)
		if err != nil || out != "v1.2.3\n" {
			t.Errorf("resolve_version() = %q, %v; want %q, nil; stderr: %s", out, err, "v1.2.3\n", stderr)
		}
	})

	t.Run("reads the tag from the GitHub API's release through the system sed, /usr/bin/sed", func(t *testing.T) {
		if _, err := os.Stat("/usr/bin/sed"); err != nil {
			t.Skipf("no system sed: %v", err)
		}

		out, stderr, err := resolveVersionFrom(t, release, map[string]string{"PATH": "/usr/bin:/bin"})
		if err != nil || out != "v1.2.3\n" {
			t.Errorf("resolve_version() with PATH /usr/bin:/bin = %q, %v; want %q, nil; stderr: %s", out, err, "v1.2.3\n", stderr)
		}
	})

	t.Run("fails with error when GitHub API is unreachable", func(t *testing.T) {
		stdout, stderr, err := runScriptSeparateOutputs(t, map[string]string{
			"TICK_TEST_MODE": "resolve_version",
			"GITHUB_API":     "file:///nonexistent",
		})

		// curl's own complaint, whose wording varies by version, comes first.
		assertVersionUnresolved(t, stdout, lastLine(stderr), err)
	})

	t.Run("fails with error when the GitHub API names no release", func(t *testing.T) {
		stdout, stderr, err := runScriptSeparateOutputs(t, map[string]string{
			"TICK_TEST_MODE": "resolve_version",
			"GITHUB_API":     "file:///dev/null",
		})

		assertVersionUnresolved(t, stdout, stderr, err)
	})

	t.Run("fails with error when the GitHub API's release has a null tag", func(t *testing.T) {
		stdout, stderr, err := resolveVersionFrom(t, "{\n  \"tag_name\": null\n}\n", nil)

		assertVersionUnresolved(t, stdout, stderr, err)
	})
}

func TestInstallDirectorySelection(t *testing.T) {
	t.Run("installs to custom dir when writable", func(t *testing.T) {
		tmpDir := t.TempDir()
		installDir := filepath.Join(tmpDir, "bin")
		if err := os.MkdirAll(installDir, 0755); err != nil {
			t.Fatalf("cannot create install dir: %v", err)
		}

		out, err := runScript(t, map[string]string{
			"TICK_TEST_UNAME_S": "Linux",
			"TICK_TEST_UNAME_M": "x86_64",
			"TICK_TEST_MODE":    "select_install_dir",
			"TICK_INSTALL_DIR":  installDir,
			"TICK_FALLBACK_DIR": filepath.Join(tmpDir, "fallback"),
		})
		if err != nil {
			t.Fatalf("select_install_dir() error = %v; output: %s", err, out)
		}
		if out != installDir+"\n" {
			t.Errorf("select_install_dir() = %q, want %q", out, installDir+"\n")
		}
	})

	t.Run("falls back when primary dir is not writable", func(t *testing.T) {
		tmpDir := t.TempDir()
		primaryDir := filepath.Join(tmpDir, "readonly")
		fallbackDir := filepath.Join(tmpDir, "fallback", "bin")

		// Create a non-writable primary dir.
		if err := os.MkdirAll(primaryDir, 0555); err != nil {
			t.Fatalf("cannot create primary dir: %v", err)
		}

		out, err := runScript(t, map[string]string{
			"TICK_TEST_UNAME_S": "Linux",
			"TICK_TEST_UNAME_M": "x86_64",
			"TICK_TEST_MODE":    "select_install_dir",
			"TICK_INSTALL_DIR":  primaryDir,
			"TICK_FALLBACK_DIR": fallbackDir,
		})
		if err != nil {
			t.Fatalf("select_install_dir() error = %v; output: %s", err, out)
		}
		if !strings.HasPrefix(out, fallbackDir+"\n") {
			t.Errorf("select_install_dir() = %q, want it to start with %q", out, fallbackDir+"\n")
		}
	})

	t.Run("creates fallback dir via mkdir -p if it does not exist", func(t *testing.T) {
		tmpDir := t.TempDir()
		primaryDir := filepath.Join(tmpDir, "readonly")
		fallbackDir := filepath.Join(tmpDir, "new", "nested", "bin")

		if err := os.MkdirAll(primaryDir, 0555); err != nil {
			t.Fatalf("cannot create primary dir: %v", err)
		}

		_, err := runScript(t, map[string]string{
			"TICK_TEST_UNAME_S": "Linux",
			"TICK_TEST_UNAME_M": "x86_64",
			"TICK_TEST_MODE":    "select_install_dir",
			"TICK_INSTALL_DIR":  primaryDir,
			"TICK_FALLBACK_DIR": fallbackDir,
		})
		if err != nil {
			t.Fatalf("select_install_dir() error = %v", err)
		}

		info, err := os.Stat(fallbackDir)
		if err != nil {
			t.Fatalf("fallback dir %q was not created: %v", fallbackDir, err)
		}
		if !info.IsDir() {
			t.Fatalf("fallback dir %q is not a directory", fallbackDir)
		}
	})
}

func TestPATHWarning(t *testing.T) {
	t.Run("no PATH warning when primary dir is writable", func(t *testing.T) {
		tmpDir := t.TempDir()
		installDir := filepath.Join(tmpDir, "bin")
		if err := os.MkdirAll(installDir, 0755); err != nil {
			t.Fatalf("cannot create install dir: %v", err)
		}

		out, err := runScript(t, map[string]string{
			"TICK_TEST_MODE":   "select_install_dir",
			"TICK_INSTALL_DIR": installDir,
		})
		if err != nil {
			t.Fatalf("select_install_dir() error = %v; output: %s", err, out)
		}
		if out != installDir+"\n" {
			t.Errorf("select_install_dir() = %q, want %q and no PATH warning", out, installDir+"\n")
		}
	})

	t.Run("prints PATH warning when fallback dir not in PATH", func(t *testing.T) {
		tmpDir := t.TempDir()
		primaryDir := filepath.Join(tmpDir, "readonly")
		fallbackDir := filepath.Join(tmpDir, "fallback", "bin")

		if err := os.MkdirAll(primaryDir, 0555); err != nil {
			t.Fatalf("cannot create primary dir: %v", err)
		}

		out, err := runScript(t, map[string]string{
			"TICK_TEST_UNAME_S": "Linux",
			"TICK_TEST_UNAME_M": "x86_64",
			"TICK_TEST_MODE":    "select_install_dir",
			"TICK_INSTALL_DIR":  primaryDir,
			"TICK_FALLBACK_DIR": fallbackDir,
			"TICK_TEST_PATH":    "/usr/bin:/usr/local/bin",
		})
		if err != nil {
			t.Fatalf("select_install_dir() error = %v; output: %s", err, out)
		}
		want := fallbackDir + "\n\n" +
			"warning: " + fallbackDir + " is not in your PATH\n" +
			"Add it to your PATH by adding this to your shell profile:\n" +
			"  export PATH=\"" + fallbackDir + ":$PATH\"\n"
		if out != want {
			t.Errorf("select_install_dir() = %q, want %q", out, want)
		}
	})

	t.Run("no PATH warning when fallback dir is in PATH", func(t *testing.T) {
		tmpDir := t.TempDir()
		primaryDir := filepath.Join(tmpDir, "readonly")
		fallbackDir := filepath.Join(tmpDir, "fallback", "bin")

		if err := os.MkdirAll(primaryDir, 0555); err != nil {
			t.Fatalf("cannot create primary dir: %v", err)
		}

		out, err := runScript(t, map[string]string{
			"TICK_TEST_UNAME_S": "Linux",
			"TICK_TEST_UNAME_M": "x86_64",
			"TICK_TEST_MODE":    "select_install_dir",
			"TICK_INSTALL_DIR":  primaryDir,
			"TICK_FALLBACK_DIR": fallbackDir,
			"TICK_TEST_PATH":    "/usr/bin:" + fallbackDir,
		})
		if err != nil {
			t.Fatalf("select_install_dir() error = %v; output: %s", err, out)
		}
		if out != fallbackDir+"\n" {
			t.Errorf("select_install_dir() = %q, want %q and no PATH warning", out, fallbackDir+"\n")
		}
	})
}

func TestTrapCleanup(t *testing.T) {
	t.Run("script contains trap for cleanup", func(t *testing.T) {
		content := loadScript(t)
		if !strings.Contains(content, "trap") {
			t.Error("install.sh must contain a trap for cleanup")
		}
	})
}

// createFakeBrew creates a fake brew script in a temp dir and returns the
// directory (to prepend to PATH) and a log file path where invocations are
// recorded. The behavior parameter controls exit codes:
//
//	"success"          — all commands succeed
//	"install-fail"     — brew install exits 1
//	"already-installed" — brew install prints "already installed" warning and exits 0
func createFakeBrew(t *testing.T, behavior string) (binDir, logFile string) {
	t.Helper()
	tmpDir := t.TempDir()
	binDir = filepath.Join(tmpDir, "bin")
	if err := os.MkdirAll(binDir, 0755); err != nil {
		t.Fatalf("cannot create fake brew bin dir: %v", err)
	}
	logFile = filepath.Join(tmpDir, "brew.log")

	var script string
	switch behavior {
	case "success":
		script = `#!/usr/bin/env bash
echo "$@" >> "` + logFile + `"
echo "brew $@"
exit 0
`
	case "install-fail":
		script = `#!/usr/bin/env bash
echo "$@" >> "` + logFile + `"
if [[ "$1" == "install" ]]; then
    echo "Error: install failed" >&2
    exit 1
fi
echo "brew $@"
exit 0
`
	case "already-installed":
		script = `#!/usr/bin/env bash
echo "$@" >> "` + logFile + `"
if [[ "$1" == "install" ]]; then
    echo "Warning: tick is already installed" >&2
fi
echo "brew $@"
exit 0
`
	default:
		t.Fatalf("unknown fake brew behavior: %s", behavior)
	}

	brewPath := filepath.Join(binDir, "brew")
	if err := os.WriteFile(brewPath, []byte(script), 0755); err != nil {
		t.Fatalf("cannot write fake brew: %v", err)
	}
	return binDir, logFile
}

// runScriptWithFakeBrew runs install.sh with a fake brew on PATH and Darwin uname.
func runScriptWithFakeBrew(t *testing.T, brewBehavior string, extraEnv map[string]string) (string, string, error) {
	t.Helper()
	brewDir, logFile := createFakeBrew(t, brewBehavior)

	env := map[string]string{
		"TICK_TEST_UNAME_S": "Darwin",
		"TICK_TEST_MODE":    "install_macos",
		"PATH":              brewDir + ":/usr/bin:/bin",
	}
	maps.Copy(env, extraEnv)

	out, err := runScript(t, env)
	return out, logFile, err
}

// createFakeTarball creates a tar.gz containing a fake tick binary with the
// given content. Returns the path to the tarball.
func createFakeTarball(t *testing.T, dir string, content string) string {
	t.Helper()
	fakeDir := filepath.Join(dir, "fake")
	if err := os.MkdirAll(fakeDir, 0755); err != nil {
		t.Fatalf("cannot create fake dir: %v", err)
	}
	if err := os.WriteFile(filepath.Join(fakeDir, "tick"), []byte(content), 0755); err != nil {
		t.Fatalf("cannot write fake binary: %v", err)
	}
	tarball := filepath.Join(dir, "tick.tar.gz")
	tarCmd := exec.CommandContext(t.Context(), "tar", "czf", tarball, "-C", fakeDir, "tick")
	if out, err := tarCmd.CombinedOutput(); err != nil {
		t.Fatalf("cannot create fake tarball: %v\n%s", err, out)
	}
	return tarball
}

func TestFullInstallFlow(t *testing.T) {
	t.Run("full install with mocked download succeeds", func(t *testing.T) {
		tmpDir := t.TempDir()
		installDir := filepath.Join(tmpDir, "bin")
		if err := os.MkdirAll(installDir, 0755); err != nil {
			t.Fatalf("cannot create install dir: %v", err)
		}

		tarball := createFakeTarball(t, tmpDir, "#!/bin/sh\necho fake-tick")

		out, err := runScript(t, map[string]string{
			"TICK_TEST_UNAME_S": "Linux",
			"TICK_TEST_UNAME_M": "x86_64",
			"TICK_TEST_MODE":    "full_install",
			"TICK_TEST_VERSION": "v1.0.0",
			"TICK_TEST_TARBALL": tarball,
			"TICK_INSTALL_DIR":  installDir,
			"TICK_FALLBACK_DIR": filepath.Join(tmpDir, "fallback"),
		})
		if err != nil {
			t.Fatalf("full install failed: %v\noutput: %s", err, out)
		}

		// Verify the binary was installed.
		installed := filepath.Join(installDir, "tick")
		info, err := os.Stat(installed)
		if err != nil {
			t.Fatalf("installed binary not found: %v", err)
		}
		if info.Mode()&0111 == 0 {
			t.Fatal("installed binary is not executable")
		}
	})

	t.Run("overwrites existing binary without prompting", func(t *testing.T) {
		tmpDir := t.TempDir()
		installDir := filepath.Join(tmpDir, "bin")
		if err := os.MkdirAll(installDir, 0755); err != nil {
			t.Fatalf("cannot create install dir: %v", err)
		}

		// Write an "existing" tick binary.
		existingBinary := filepath.Join(installDir, "tick")
		if err := os.WriteFile(existingBinary, []byte("old-version"), 0755); err != nil {
			t.Fatalf("cannot write existing binary: %v", err)
		}

		tarball := createFakeTarball(t, tmpDir, "new-version")

		_, err := runScript(t, map[string]string{
			"TICK_TEST_UNAME_S": "Linux",
			"TICK_TEST_UNAME_M": "x86_64",
			"TICK_TEST_MODE":    "full_install",
			"TICK_TEST_VERSION": "v2.0.0",
			"TICK_TEST_TARBALL": tarball,
			"TICK_INSTALL_DIR":  installDir,
			"TICK_FALLBACK_DIR": filepath.Join(tmpDir, "fallback"),
		})
		if err != nil {
			t.Fatalf("overwrite install failed: %v", err)
		}

		// Verify the binary was overwritten.
		data, err := os.ReadFile(existingBinary)
		if err != nil {
			t.Fatalf("cannot read installed binary: %v", err)
		}
		if string(data) == "old-version" {
			t.Error("binary was not overwritten — still contains old content")
		}
	})

	t.Run("cleans up temp directory on failure", func(t *testing.T) {
		tmpDir := t.TempDir()
		installDir := filepath.Join(tmpDir, "bin")
		if err := os.MkdirAll(installDir, 0755); err != nil {
			t.Fatalf("cannot create install dir: %v", err)
		}

		// Point to a nonexistent tarball so extraction fails.
		out, err := runScript(t, map[string]string{
			"TICK_TEST_UNAME_S":     "Linux",
			"TICK_TEST_UNAME_M":     "x86_64",
			"TICK_TEST_MODE":        "full_install",
			"TICK_TEST_VERSION":     "v1.0.0",
			"TICK_TEST_TARBALL":     filepath.Join(tmpDir, "nonexistent.tar.gz"),
			"TICK_INSTALL_DIR":      installDir,
			"TICK_FALLBACK_DIR":     filepath.Join(tmpDir, "fallback"),
			"TICK_TEST_ECHO_TMPDIR": "1",
		})
		if err == nil {
			t.Fatalf("install with a missing tarball succeeded, want a failure; output: %s", out)
		}

		tmpDirPath := extractTmpDir(t, out)

		// Verify the temp directory was cleaned up even on failure.
		if _, err := os.Stat(tmpDirPath); !errors.Is(err, fs.ErrNotExist) {
			t.Errorf("temp directory %q was not cleaned up after failure", tmpDirPath)
		}
	})

	t.Run("cleans up temp directory on success", func(t *testing.T) {
		tmpDir := t.TempDir()
		installDir := filepath.Join(tmpDir, "bin")
		if err := os.MkdirAll(installDir, 0755); err != nil {
			t.Fatalf("cannot create install dir: %v", err)
		}

		tarball := createFakeTarball(t, tmpDir, "#!/bin/sh\necho tick")

		out, err := runScript(t, map[string]string{
			"TICK_TEST_UNAME_S":     "Linux",
			"TICK_TEST_UNAME_M":     "x86_64",
			"TICK_TEST_MODE":        "full_install",
			"TICK_TEST_VERSION":     "v1.0.0",
			"TICK_TEST_TARBALL":     tarball,
			"TICK_INSTALL_DIR":      installDir,
			"TICK_FALLBACK_DIR":     filepath.Join(tmpDir, "fallback"),
			"TICK_TEST_ECHO_TMPDIR": "1",
		})
		if err != nil {
			t.Fatalf("install failed: %v\noutput: %s", err, out)
		}

		tmpDirPath := extractTmpDir(t, out)

		// Verify the temp directory was cleaned up.
		if _, err := os.Stat(tmpDirPath); !errors.Is(err, fs.ErrNotExist) {
			t.Errorf("temp directory %q was not cleaned up", tmpDirPath)
		}
	})
}

func TestMacOSInstall(t *testing.T) {
	t.Run("it runs brew install leeovery/tools/tick when brew is available on macOS", func(t *testing.T) {
		out, logFile, err := runScriptWithFakeBrew(t, "success", nil)
		if err != nil {
			t.Fatalf("install_macos() error = %v; output: %s", err, out)
		}

		logData, readErr := os.ReadFile(logFile)
		if readErr != nil {
			t.Fatalf("cannot read brew log: %v", readErr)
		}
		log := string(logData)
		if log != "install leeovery/tools/tick\n" {
			t.Errorf("brew's calls = %q, want %q", log, "install leeovery/tools/tick\n")
		}
	})

	t.Run("it exits 0 on successful Homebrew install", func(t *testing.T) {
		_, _, err := runScriptWithFakeBrew(t, "success", nil)
		if err != nil {
			t.Fatalf("install_macos() error = %v, want exit 0", err)
		}
	})

	t.Run("it prints a success message after Homebrew install", func(t *testing.T) {
		out, _, err := runScriptWithFakeBrew(t, "success", nil)
		if err != nil {
			t.Fatalf("install_macos() error = %v; output: %s", err, out)
		}
		want := "brew install leeovery/tools/tick\nSuccessfully installed tick via Homebrew.\n"
		if out != want {
			t.Errorf("install_macos() = %q, want %q", out, want)
		}
	})

	t.Run("it propagates exit code when brew install fails", func(t *testing.T) {
		out, _, err := runScriptWithFakeBrew(t, "install-fail", nil)
		assertRefused(t, "install_macos() with a failing brew", out, err, "Error: install failed\n")
	})

	t.Run("it does not run Linux download logic on macOS", func(t *testing.T) {
		out, _, err := runScriptWithFakeBrew(t, "success", nil)
		if err != nil {
			t.Fatalf("install_macos() error = %v; output: %s", err, out)
		}
		// Linux flow prints "Downloading" — macOS should not.
		if strings.Contains(out, "Downloading") {
			t.Errorf("install_macos() = %q, want no Linux download", out)
		}
	})

	t.Run("it does not suppress brew output", func(t *testing.T) {
		out, _, err := runScriptWithFakeBrew(t, "success", nil)
		if err != nil {
			t.Fatalf("install_macos() error = %v; output: %s", err, out)
		}
		if !strings.HasPrefix(out, "brew install leeovery/tools/tick\n") {
			t.Errorf("install_macos() = %q, want brew's own output first", out)
		}
	})

	t.Run("it handles tick already installed via Homebrew (idempotent)", func(t *testing.T) {
		out, _, err := runScriptWithFakeBrew(t, "already-installed", nil)
		if err != nil {
			t.Fatalf("install_macos() with tick already installed error = %v; output: %s", err, out)
		}
	})
}

// runScriptSeparateOutputs executes install.sh and returns stdout and stderr
// as separate strings, plus the exit error.
func runScriptSeparateOutputs(t *testing.T, env map[string]string) (stdout, stderr string, err error) {
	t.Helper()
	script := scriptPath(t)
	cmd := exec.CommandContext(t.Context(), "bash", script)
	cmd.Env = cmd.Environ()
	for k, v := range env {
		cmd.Env = append(cmd.Env, k+"="+v)
	}
	var stdoutBuf, stderrBuf bytes.Buffer
	cmd.Stdout = &stdoutBuf
	cmd.Stderr = &stderrBuf
	err = cmd.Run()
	return stdoutBuf.String(), stderrBuf.String(), err
}

func TestMacOSNoBrewError(t *testing.T) {
	// Environment that simulates macOS with no brew on PATH.
	// PATH is set to a minimal value that excludes any real brew.
	noBrew := map[string]string{
		"TICK_TEST_UNAME_S": "Darwin",
		"TICK_TEST_MODE":    "install_macos",
		"PATH":              "/usr/bin:/bin",
	}

	t.Run("it exits with code 1 on macOS when brew is not found", func(t *testing.T) {
		_, err := runScript(t, noBrew)
		exitErr, ok := errors.AsType[*exec.ExitError](err)
		if !ok {
			t.Fatalf("install_macos() without brew error = %T %v, want an *exec.ExitError", err, err)
		}
		if exitErr.ExitCode() != 1 {
			t.Errorf("install_macos() without brew exit code = %d, want 1", exitErr.ExitCode())
		}
	})

	t.Run("it prints the Homebrew install instructions on macOS without brew", func(t *testing.T) {
		out, err := runScript(t, noBrew)

		assertRefused(t, "install_macos() without brew", out, err, noBrewMessage)
	})

	t.Run("it says Homebrew is missing, with the command that installs tick through it", func(t *testing.T) {
		out, err := runScript(t, noBrew)

		assertRefused(t, "install_macos() without brew", out, err, noBrewMessage)
	})

	t.Run("it does not attempt a binary download on macOS without brew", func(t *testing.T) {
		out, err := runScript(t, noBrew)
		if err == nil {
			t.Fatalf("install_macos() without brew succeeded, want a refusal; output: %s", out)
		}
		if strings.Contains(out, "Downloading") || strings.Contains(out, "curl") {
			t.Errorf("install_macos() without brew = %q, want no download", out)
		}
	})

	t.Run("it does not create a temporary directory on macOS without brew", func(t *testing.T) {
		out, err := runScript(t, noBrew)
		if err == nil {
			t.Fatalf("install_macos() without brew succeeded, want a refusal; output: %s", out)
		}
		if strings.Contains(out, "TICK_TMPDIR=") || strings.Contains(out, "mktemp") {
			t.Errorf("install_macos() without brew = %q, want no temporary directory", out)
		}
	})

	t.Run("it outputs the error message to stderr not stdout", func(t *testing.T) {
		stdout, stderr, err := runScriptSeparateOutputs(t, noBrew)

		assertRefused(t, "install_macos() without brew", stderr, err, noBrewMessage)
		if stdout != "" {
			t.Errorf("install_macos() without brew stdout = %q, want empty", stdout)
		}
	})
}

func TestErrorHandlingHardening(t *testing.T) {
	t.Run("script body is wrapped in a main function", func(t *testing.T) {
		content := loadScript(t)
		// Check for main() or main () function declaration
		hasMainFunc := strings.Contains(content, "main()") || strings.Contains(content, "main ()")
		if !hasMainFunc {
			t.Error("install.sh must define a main() function")
		}
	})

	t.Run("main function call is the last line", func(t *testing.T) {
		content := loadScript(t)
		lines := strings.Split(strings.TrimRight(content, "\n"), "\n")
		lastLine := strings.TrimSpace(lines[len(lines)-1])
		if lastLine != `main "$@"` {
			t.Errorf("install.sh's last line = %q, want %q", lastLine, `main "$@"`)
		}
	})

	t.Run("curl uses -f flag for version resolution API call", func(t *testing.T) {
		content := loadScript(t)
		// Find the curl call in resolve_version
		lines := strings.SplitSeq(content, "\n")
		for line := range lines {
			if strings.Contains(line, "curl") && strings.Contains(line, "GITHUB_API") {
				if !strings.Contains(line, "-f") {
					t.Errorf("curl call for version resolution must use -f flag: %q", line)
				}
				return
			}
		}
		t.Error("could not find curl call for version resolution")
	})

	t.Run("curl uses -f flag for archive download", func(t *testing.T) {
		content := loadScript(t)
		lines := strings.SplitSeq(content, "\n")
		for line := range lines {
			if strings.Contains(line, "curl") && strings.Contains(line, "BINARY_NAME") && strings.Contains(line, "tar.gz") {
				if !strings.Contains(line, "-f") {
					t.Errorf("curl call for archive download must use -f flag: %q", line)
				}
				return
			}
		}
		t.Error("could not find curl call for archive download")
	})

	t.Run("script exits with error for empty downloaded archive", func(t *testing.T) {
		tmpDir := t.TempDir()
		installDir := filepath.Join(tmpDir, "bin")
		if err := os.MkdirAll(installDir, 0755); err != nil {
			t.Fatalf("cannot create install dir: %v", err)
		}

		// Create a zero-byte tarball
		emptyTarball := filepath.Join(tmpDir, "empty.tar.gz")
		if err := os.WriteFile(emptyTarball, []byte{}, 0644); err != nil {
			t.Fatalf("cannot create empty tarball: %v", err)
		}

		_, stderr, err := runScriptSeparateOutputs(t, map[string]string{
			"TICK_TEST_UNAME_S": "Linux",
			"TICK_TEST_UNAME_M": "x86_64",
			"TICK_TEST_MODE":    "full_install",
			"TICK_TEST_VERSION": "v1.0.0",
			"TICK_TEST_TARBALL": emptyTarball,
			"TICK_INSTALL_DIR":  installDir,
			"TICK_FALLBACK_DIR": filepath.Join(tmpDir, "fallback"),
		})

		assertRefused(t, "install with an empty archive", stderr, err, "Error: the downloaded archive is empty or missing\n")
	})

	t.Run("script exits with error for corrupt archive", func(t *testing.T) {
		tmpDir := t.TempDir()
		installDir := filepath.Join(tmpDir, "bin")
		if err := os.MkdirAll(installDir, 0755); err != nil {
			t.Fatalf("cannot create install dir: %v", err)
		}

		// Create a non-gzip file that looks like content but isn't valid
		corruptTarball := filepath.Join(tmpDir, "corrupt.tar.gz")
		if err := os.WriteFile(corruptTarball, []byte("this is not a gzip file"), 0644); err != nil {
			t.Fatalf("cannot create corrupt tarball: %v", err)
		}

		_, stderr, err := runScriptSeparateOutputs(t, map[string]string{
			"TICK_TEST_UNAME_S": "Linux",
			"TICK_TEST_UNAME_M": "x86_64",
			"TICK_TEST_MODE":    "full_install",
			"TICK_TEST_VERSION": "v1.0.0",
			"TICK_TEST_TARBALL": corruptTarball,
			"TICK_INSTALL_DIR":  installDir,
			"TICK_FALLBACK_DIR": filepath.Join(tmpDir, "fallback"),
		})

		// tar's own complaint, whose wording varies by platform, comes first.
		assertRefused(t, "install with a corrupt archive", lastLine(stderr), err, "Error: could not extract the archive: the download may be corrupt\n")
	})

	t.Run("script exits with error when binary not found in archive", func(t *testing.T) {
		tmpDir := t.TempDir()
		installDir := filepath.Join(tmpDir, "bin")
		if err := os.MkdirAll(installDir, 0755); err != nil {
			t.Fatalf("cannot create install dir: %v", err)
		}

		// Create a valid tar.gz that does NOT contain a "tick" binary
		fakeDir := filepath.Join(tmpDir, "fakearchive")
		if err := os.MkdirAll(fakeDir, 0755); err != nil {
			t.Fatalf("cannot create fake dir: %v", err)
		}
		if err := os.WriteFile(filepath.Join(fakeDir, "notick"), []byte("wrong binary"), 0755); err != nil {
			t.Fatalf("cannot write fake file: %v", err)
		}
		tarball := filepath.Join(tmpDir, "notick.tar.gz")
		tarCmd := exec.CommandContext(t.Context(), "tar", "czf", tarball, "-C", fakeDir, "notick")
		if out, err := tarCmd.CombinedOutput(); err != nil {
			t.Fatalf("cannot create tarball: %v\n%s", err, out)
		}

		_, stderr, err := runScriptSeparateOutputs(t, map[string]string{
			"TICK_TEST_UNAME_S": "Linux",
			"TICK_TEST_UNAME_M": "x86_64",
			"TICK_TEST_MODE":    "full_install",
			"TICK_TEST_VERSION": "v1.0.0",
			"TICK_TEST_TARBALL": tarball,
			"TICK_INSTALL_DIR":  installDir,
			"TICK_FALLBACK_DIR": filepath.Join(tmpDir, "fallback"),
		})

		assertRefused(t, "install with no tick in the archive", stderr, err, "Error: the archive holds no tick binary\n")
	})

	t.Run("script exits with error for FreeBSD", func(t *testing.T) {
		out, err := runScript(t, map[string]string{
			"TICK_TEST_UNAME_S": "FreeBSD",
			"TICK_TEST_MODE":    "detect_os",
		})
		assertRefused(t, "detect_os(FreeBSD)", out, err, unsupportedOS("FreeBSD"))
	})

	t.Run("script exits with error for CYGWIN", func(t *testing.T) {
		out, err := runScript(t, map[string]string{
			"TICK_TEST_UNAME_S": "CYGWIN_NT-10.0",
			"TICK_TEST_MODE":    "detect_os",
		})
		assertRefused(t, "detect_os(CYGWIN_NT-10.0)", out, err, unsupportedOS("CYGWIN_NT-10.0"))
	})

	t.Run("script exits with error for unknown OS", func(t *testing.T) {
		out, err := runScript(t, map[string]string{
			"TICK_TEST_UNAME_S": "SomeFutureOS",
			"TICK_TEST_MODE":    "detect_os",
		})
		assertRefused(t, "detect_os(SomeFutureOS)", out, err, unsupportedOS("SomeFutureOS"))
	})

	t.Run("unsupported OS error message includes the detected OS name", func(t *testing.T) {
		out, err := runScript(t, map[string]string{
			"TICK_TEST_UNAME_S": "HaikuOS",
			"TICK_TEST_MODE":    "detect_os",
		})
		want := "Error: unsupported operating system HaikuOS: this installer supports Linux and macOS only\n"
		assertRefused(t, "detect_os(HaikuOS)", out, err, want)
	})

	t.Run("script does not contain read or select commands", func(t *testing.T) {
		content := loadScript(t)
		lines := strings.Split(content, "\n")
		for i, line := range lines {
			trimmed := strings.TrimSpace(line)
			// Skip comments and empty lines
			if trimmed == "" || strings.HasPrefix(trimmed, "#") {
				continue
			}
			// Check for interactive 'read' commands (not 'read' inside variable names or strings)
			// Look for 'read ' at the start of a statement
			if strings.HasPrefix(trimmed, "read ") || trimmed == "read" {
				t.Errorf("line %d contains interactive 'read' command: %q", i+1, trimmed)
			}
			// Check for 'select' keyword used for interactive menus
			if strings.HasPrefix(trimmed, "select ") {
				t.Errorf("line %d contains interactive 'select' command: %q", i+1, trimmed)
			}
		}
	})
}
