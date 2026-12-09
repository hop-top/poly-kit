package upgrade

import (
	"fmt"
	"runtime"
	"strings"
)

var archAliases = map[string][]string{
	"amd64": {"amd64", "x86_64"},
	"arm64": {"arm64", "aarch64"},
}

// sidecarSuffixes mark release files that accompany an archive (signatures,
// checksums, SBOMs); they are never candidates.
var sidecarSuffixes = []string{
	".sig", ".asc", ".pem", ".sbom", ".json", ".txt", ".sha256", ".sha512", ".intoto.jsonl",
}

// selectAsset picks the release asset for the current OS and arch. When
// binary is set, the asset must also belong to that binary: names follow
// <binary>[_<version>]_<os>_<arch>, so "foo" does not match
// "foo-daemon_linux_amd64". A release with a single OS/arch candidate keeps
// it even if the name differs (archive named after the project). Several
// candidates and none for binary is an error, not the first match. No
// candidate returns "" and no error.
func selectAsset(assets []ghAsset, binary string) (string, error) {
	return selectAssetFor(assets, binary, runtime.GOOS, runtime.GOARCH)
}

func selectAssetFor(assets []ghAsset, binary, goos, goarch string) (string, error) {
	aliases := archAliases[goarch]
	if aliases == nil {
		aliases = []string{goarch}
	}

	var withOS, withArch []ghAsset
	for _, a := range assets {
		name := strings.ToLower(a.Name)
		if isSidecar(name) || !strings.Contains(name, goos) {
			continue
		}
		withOS = append(withOS, a)
		for _, arch := range aliases {
			if strings.Contains(name, arch) {
				withArch = append(withArch, a)
				break
			}
		}
	}
	cands := withArch
	if len(cands) == 0 {
		cands = withOS
	}
	if len(cands) == 0 {
		return "", nil
	}
	if binary == "" {
		return cands[0].BrowserDownloadURL, nil
	}
	for _, a := range cands {
		if assetNamesBinary(strings.ToLower(a.Name), strings.ToLower(binary), goos, aliases) {
			return a.BrowserDownloadURL, nil
		}
	}
	if len(cands) == 1 {
		return cands[0].BrowserDownloadURL, nil
	}
	names := make([]string, len(cands))
	for i, a := range cands {
		names[i] = a.Name
	}
	return "", fmt.Errorf("upgrade: no release asset for binary %q on %s/%s among: %s",
		binary, goos, goarch, strings.Join(names, ", "))
}

func isSidecar(name string) bool {
	for _, s := range sidecarSuffixes {
		if strings.HasSuffix(name, s) {
			return true
		}
	}
	return false
}

// assetNamesBinary reports whether name starts with binary followed by a
// separator and then a version, OS or arch token. A longer binary name that
// merely shares the prefix ("foo-daemon" for "foo") fails the token test.
func assetNamesBinary(name, binary, goos string, archs []string) bool {
	rest, ok := strings.CutPrefix(name, binary)
	if !ok || rest == "" || !strings.ContainsAny(rest[:1], "_-.") {
		return false
	}
	tok := rest[1:]
	if i := strings.IndexAny(tok, "_-."); i >= 0 {
		tok = tok[:i]
	}
	if tok == goos {
		return true
	}
	for _, a := range archs {
		if tok == a {
			return true
		}
	}
	// version: 1.2.3 or v1.2.3; "." splits at the major, so test the digit.
	t := strings.TrimPrefix(tok, "v")
	return t != "" && t[0] >= '0' && t[0] <= '9'
}
