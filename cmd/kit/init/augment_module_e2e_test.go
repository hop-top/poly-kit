package kitinit_test

// augment_module_e2e_test.go — runs the built kit binary against throwaway
// projects to pin where the augment module path comes from.

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

func buildKit(t *testing.T) string {
	t.Helper()
	if testing.Short() {
		t.Skip("builds and runs the kit binary; skip under -short")
	}
	for _, bin := range []string{"git", "go"} {
		if _, err := exec.LookPath(bin); err != nil {
			t.Skipf("%s not on PATH", bin)
		}
	}
	out := filepath.Join(t.TempDir(), "kit")
	b := exec.Command("go", "build", "-o", out, "./cmd/kit")
	b.Dir = findRepoRoot(t)
	if msg, err := b.CombinedOutput(); err != nil {
		t.Fatalf("go build: %v\n%s", err, msg)
	}
	return out
}

// runAugment runs `kit init` in a fresh project dir named dirName with
// every config dir isolated; goMod (when non-empty) is written first.
func runKitAugment(t *testing.T, kit, dirName, goMod string) (string, string) {
	t.Helper()
	root := t.TempDir()
	home := filepath.Join(root, "home")
	if err := os.MkdirAll(home, 0o755); err != nil {
		t.Fatal(err)
	}
	proj := filepath.Join(root, dirName)
	if err := os.MkdirAll(proj, 0o755); err != nil {
		t.Fatal(err)
	}
	if goMod != "" {
		if err := os.WriteFile(filepath.Join(proj, "go.mod"), []byte(goMod), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.WriteFile(filepath.Join(proj, "main.go"), []byte("package main\n\nfunc main() {}\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	git := func(args ...string) {
		c := exec.Command("git", append([]string{"-c", "user.email=a@b.c", "-c", "user.name=t"}, args...)...)
		c.Dir = proj
		c.Env = append(os.Environ(), "HOME="+home)
		if msg, err := c.CombinedOutput(); err != nil {
			t.Fatalf("git %v: %v\n%s", args, err, msg)
		}
	}
	git("init", "-q")
	git("add", "-A")
	git("commit", "-qm", "init")

	cmd := exec.Command(kit, "init", "--yes", "--offline", "--no-github", "--no-push",
		"--hop=false", "--email", "a@b.c", "--description", "d", "--org", "acme")
	cmd.Dir = proj
	cmd.Env = []string{
		"HOME=" + home,
		"PATH=" + os.Getenv("PATH"),
		"XDG_CONFIG_HOME=" + filepath.Join(root, "xc"),
		"XDG_DATA_HOME=" + filepath.Join(root, "xd"),
		"XDG_CACHE_HOME=" + filepath.Join(root, "xk"),
		"XDG_STATE_HOME=" + filepath.Join(root, "xs"),
	}
	out, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("kit init: %v\n%s", err, out)
	}
	return proj, string(out)
}

func TestAugment_ModulePathFromGoMod(t *testing.T) {
	kit := buildKit(t)
	proj, out := runKitAugment(t, kit, "differently-named-dir",
		"module example.com/real/name\n\ngo 1.22\n")

	sug, err := os.ReadFile(filepath.Join(proj, "go.mod.kit-suggested"))
	if err != nil {
		t.Fatalf("read go.mod.kit-suggested: %v\n%s", err, out)
	}
	if !strings.Contains(string(sug), "module example.com/real/name") {
		t.Errorf("suggested go.mod lacks project module:\n%s", sug)
	}
	if strings.Contains(out, "no go.mod found") {
		t.Errorf("unexpected derivation note with go.mod present:\n%s", out)
	}
	readme, err := os.ReadFile(filepath.Join(proj, "README.md"))
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(readme), "go install example.com/real/name@latest") {
		t.Errorf("README does not use project module:\n%s", readme)
	}
	// Module-position references only: repo URLs legitimately use org/name.
	for _, phantom := range []string{
		"pkg.go.dev/github.com/acme/differently-named-dir",
		"go install github.com/acme/differently-named-dir",
		"module github.com/acme/differently-named-dir",
	} {
		err = filepath.Walk(proj, func(p string, fi os.FileInfo, werr error) error {
			if werr != nil {
				return werr
			}
			if fi.IsDir() {
				if fi.Name() == ".git" {
					return filepath.SkipDir
				}
				return nil
			}
			b, rerr := os.ReadFile(p)
			if rerr != nil {
				return rerr
			}
			if strings.Contains(string(b), phantom) {
				t.Errorf("%s contains phantom %q", p, phantom)
			}
			return nil
		})
		if err != nil {
			t.Fatal(err)
		}
	}
}

func TestAugment_NoGoModDerivesAndSaysSo(t *testing.T) {
	kit := buildKit(t)
	proj, out := runKitAugment(t, kit, "plain-dir", "")

	if !strings.Contains(out, "no go.mod found") ||
		!strings.Contains(out, "github.com/acme/plain-dir") {
		t.Errorf("output lacks derivation note:\n%s", out)
	}
	if _, err := os.Stat(filepath.Join(proj, "go.mod")); err != nil {
		t.Fatalf("go.mod missing after augment: %v", err)
	}
}
