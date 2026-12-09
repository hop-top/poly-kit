package upgrade

import (
	"context"
	"net/http"
	"net/http/httptest"
	"runtime"
	"strings"
	"testing"
	"time"
)

func assetsOf(names ...string) []ghAsset {
	out := make([]ghAsset, len(names))
	for i, n := range names {
		out[i] = ghAsset{Name: n, BrowserDownloadURL: "http://x/" + n}
	}
	return out
}

func TestSelectAssetBinaryName(t *testing.T) {
	// daemon archives listed first so a name-blind pick returns them.
	multi := assetsOf(
		"foo-daemon_1.2.3_linux_amd64.tar.gz",
		"foo-daemon_1.2.3_linux_arm64.tar.gz",
		"foo-daemon_1.2.3_darwin_arm64.tar.gz",
		"foo_1.2.3_linux_amd64.tar.gz",
		"foo_1.2.3_linux_arm64.tar.gz",
		"foo_1.2.3_darwin_arm64.tar.gz",
		"checksums.txt",
		"foo_1.2.3_linux_amd64.tar.gz.sig",
	)
	cases := []struct {
		name    string
		assets  []ghAsset
		binary  string
		os      string
		arch    string
		want    string
		wantErr string
	}{
		{"cli picks its own", multi, "foo", "linux", "amd64", "foo_1.2.3_linux_amd64.tar.gz", ""},
		{"daemon picks its own", multi, "foo-daemon", "linux", "arm64", "foo-daemon_1.2.3_linux_arm64.tar.gz", ""},
		{"darwin cli", multi, "foo", "darwin", "arm64", "foo_1.2.3_darwin_arm64.tar.gz", ""},
		{"unversioned goreleaser names", assetsOf(
			"foo-daemon_linux_amd64.tar.gz", "foo_linux_amd64.tar.gz"),
			"foo", "linux", "amd64", "foo_linux_amd64.tar.gz", ""},
		{"x86_64 alias", assetsOf("foo-daemon_Linux_x86_64.tar.gz", "foo_Linux_x86_64.tar.gz"),
			"foo", "linux", "amd64", "foo_Linux_x86_64.tar.gz", ""},
		{"unknown binary among several is an error", multi, "bar", "linux", "amd64", "", `no release asset for binary "bar"`},
		{"single binary, matching name", assetsOf("foo_linux_amd64.tar.gz", "foo_darwin_arm64.tar.gz"),
			"foo", "linux", "amd64", "foo_linux_amd64.tar.gz", ""},
		{"single binary, project-named archive", assetsOf("kit_linux_amd64.tar.gz", "kit_darwin_arm64.tar.gz"),
			"foo", "linux", "amd64", "kit_linux_amd64.tar.gz", ""},
		{"no binary configured keeps first match", multi, "", "linux", "amd64", "foo-daemon_1.2.3_linux_amd64.tar.gz", ""},
		{"os-only fallback", assetsOf("foo-daemon_linux.tar.gz", "foo_linux.tar.gz"),
			"foo", "linux", "riscv64", "foo_linux.tar.gz", ""},
		{"nothing for os", multi, "foo", "windows", "amd64", "", ""},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			got, err := selectAssetFor(c.assets, c.binary, c.os, c.arch)
			if c.wantErr != "" {
				if err == nil || !strings.Contains(err.Error(), c.wantErr) {
					t.Fatalf("err = %v; want containing %q", err, c.wantErr)
				}
				if got != "" {
					t.Fatalf("got %q with error", got)
				}
				return
			}
			if err != nil {
				t.Fatal(err)
			}
			if want := "http://x/" + c.want; c.want != "" && got != want {
				t.Fatalf("got %q; want %q", got, want)
			} else if c.want == "" && got != "" {
				t.Fatalf("got %q; want none", got)
			}
		})
	}
}

func TestFetchGitHubPicksBinaryAsset(t *testing.T) {
	osArch := runtime.GOOS + "_" + runtime.GOARCH
	body := `{"tag_name":"v1.2.3","assets":[` +
		`{"name":"foo-daemon_` + osArch + `.tar.gz","browser_download_url":"http://x/daemon"},` +
		`{"name":"foo_` + osArch + `.tar.gz","browser_download_url":"http://x/foo"}]}`
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		_, _ = w.Write([]byte(body))
	}))
	defer srv.Close()
	old := githubAPI
	githubAPI = srv.URL
	defer func() { githubAPI = old }()

	rel, err := fetchGitHub(context.Background(), Config{BinaryName: "foo", GitHubRepo: "o/r", Timeout: 5 * time.Second})
	if err != nil {
		t.Fatal(err)
	}
	if rel.URL != "http://x/foo" {
		t.Fatalf("URL = %q; want http://x/foo", rel.URL)
	}
	if _, err := fetchGitHub(context.Background(), Config{BinaryName: "bar", GitHubRepo: "o/r", Timeout: 5 * time.Second}); err == nil {
		t.Fatal("want error for unknown binary among several assets")
	}
}
