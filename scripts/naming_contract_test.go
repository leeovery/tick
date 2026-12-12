package scripts_test

import (
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"

	"github.com/leeovery/tick/internal/testutil"
)

var tomlNameRe = regexp.MustCompile(`^name\s*=\s*"([^"]+)"`)

// extractPressFilename reads the name pattern under .press.toml's [package]
// table and returns the archive filename press builds for a given version,
// os, and arch.
func extractPressFilename(t *testing.T, root, version, goos, arch string) string {
	t.Helper()

	data, err := os.ReadFile(filepath.Join(root, ".press.toml"))
	if err != nil {
		t.Fatalf("cannot read .press.toml: %v", err)
	}

	inPackage := false
	for line := range strings.Lines(string(data)) {
		line = strings.TrimSpace(line)
		if strings.HasPrefix(line, "[") {
			inPackage = line == "[package]"
			continue
		}
		if m := tomlNameRe.FindStringSubmatch(line); inPackage && m != nil {
			return strings.NewReplacer("{version}", version, "{os}", goos, "{arch}", arch).Replace(m[1])
		}
	}

	t.Fatal("cannot find [package] name in .press.toml")
	return ""
}

// extractInstallScriptFilename parses install.sh's construct_url function and
// returns the asset filename for a given version, os, and arch.
func extractInstallScriptFilename(t *testing.T, root, version, goos, arch string) string {
	t.Helper()

	data, err := os.ReadFile(filepath.Join(root, "scripts", "install.sh"))
	if err != nil {
		t.Fatalf("cannot read install.sh: %v", err)
	}

	content := string(data)

	// Find the construct_url function and extract the filename pattern from the
	// echo statement. The line looks like:
	//   echo "https://github.com/${REPO}/releases/download/${version}/${BINARY_NAME}_${version_no_v}_${os}_${arch}.tar.gz"
	re := regexp.MustCompile(`(?s)construct_url\(\)\s*\{.*?echo\s+"[^"]*/([\$\{A-Za-z_\}]+\.tar\.gz)"`)
	matches := re.FindStringSubmatch(content)
	if matches == nil {
		t.Fatal("cannot find construct_url filename pattern in install.sh")
	}

	pattern := matches[1]

	// The script uses BINARY_NAME="tick" and version_no_v="${version#v}"
	// Extract BINARY_NAME value from the script.
	binaryRe := regexp.MustCompile(`BINARY_NAME="([^"]+)"`)
	binaryMatches := binaryRe.FindStringSubmatch(content)
	if binaryMatches == nil {
		t.Fatal("cannot find BINARY_NAME in install.sh")
	}
	binaryName := binaryMatches[1]

	// Substitute variables.
	result := pattern
	result = strings.ReplaceAll(result, "${BINARY_NAME}", binaryName)
	result = strings.ReplaceAll(result, "${version_no_v}", version)
	result = strings.ReplaceAll(result, "${os}", goos)
	result = strings.ReplaceAll(result, "${arch}", arch)

	return result
}

func TestAssetNamingContract(t *testing.T) {
	root := testutil.FindRepoRoot(t)

	tests := []struct {
		name    string
		version string
		goos    string
		arch    string
		want    string
	}{
		{"darwin arm64", "1.2.3", "darwin", "arm64", "tick_1.2.3_darwin_arm64.tar.gz"},
		{"darwin amd64", "1.2.3", "darwin", "amd64", "tick_1.2.3_darwin_amd64.tar.gz"},
		{"linux amd64", "0.5.0", "linux", "amd64", "tick_0.5.0_linux_amd64.tar.gz"},
		{"linux arm64", "10.20.30", "linux", "arm64", "tick_10.20.30_linux_arm64.tar.gz"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			press := extractPressFilename(t, root, tt.version, tt.goos, tt.arch)
			installScript := extractInstallScriptFilename(t, root, tt.version, tt.goos, tt.arch)

			if press != tt.want {
				t.Errorf("press builds %q, want %q", press, tt.want)
			}
			if installScript != tt.want {
				t.Errorf("install script produces %q, want %q", installScript, tt.want)
			}
		})
	}
}
