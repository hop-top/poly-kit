package template_test

import (
	"bytes"
	"context"
	"encoding/json"
	"go/format"
	"go/parser"
	"go/token"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"hop.top/kit/cmd/kit/template"
)

// scaffoldFixture lays out the registration point the cli-go
// scaffold produces: package cmd with a package-level root built by
// newRoot, whose cli.Config names the tool.
func scaffoldFixture(t *testing.T) string {
	t.Helper()
	dir := t.TempDir()
	if err := os.MkdirAll(filepath.Join(dir, "cmd"), 0o755); err != nil {
		t.Fatal(err)
	}
	src := `package cmd

import "hop.top/kit/go/console/cli"

var root = newRoot()

func newRoot() *cli.Root {
	return cli.New(cli.Config{Name: "demo", Short: "demo"})
}
`
	if err := os.WriteFile(filepath.Join(dir, "cmd", "root.go"), []byte(src), 0o644); err != nil {
		t.Fatal(err)
	}
	return dir
}

func gen(t *testing.T, dir string, dry bool, effect string, path ...string) (template.CommandResult, error) {
	t.Helper()
	return template.GenerateCommand(template.CommandSpec{
		Path: path, Summary: "Do the thing", SideEffect: effect, Dir: dir,
	}, dry)
}

func mustRead(t *testing.T, path string) string {
	t.Helper()
	b, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}

func TestGenerateCommand_TopLevelRead(t *testing.T) {
	dir := scaffoldFixture(t)
	res, err := gen(t, dir, false, "read", "ghost")
	if err != nil {
		t.Fatal(err)
	}
	file := filepath.Join(dir, "cmd", "ghost.go")
	if res.File != file || !res.Registered || res.RegistrationHint != "" {
		t.Fatalf("result = %+v", res)
	}
	src := mustRead(t, file)
	if _, err := parser.ParseFile(token.NewFileSet(), file, src, parser.AllErrors); err != nil {
		t.Fatalf("generated file does not parse: %v\n%s", err, src)
	}
	if fm, err := format.Source([]byte(src)); err != nil || string(fm) != src {
		t.Fatalf("generated file is not gofmt-clean (err=%v)", err)
	}
	for _, want := range []string{
		"package cmd",
		"cli.SetSideEffect(cmd, cli.SideEffectRead)",
		"cli.SetIdempotency(cmd, cli.IdempotencyYes)",
		"cli.SetTopLevelVerb(cmd)",
		"cli.SetOutputSchema(",
		"cli.SetExamples(",
		`Command: "demo ghost"`,
		`Short: "Do the thing"`,
		"root.Cmd.AddCommand(ghostCmd())",
		"output.Dispatch(cmd, root.Viper,",
	} {
		if !strings.Contains(src, want) {
			t.Errorf("generated file lacks %q:\n%s", want, src)
		}
	}
	if strings.Contains(src, "cli.IsDryRun") || strings.Contains(src, "SetNextSteps") {
		t.Errorf("a read command needs neither a dry-run branch nor next steps:\n%s", src)
	}
}

func TestGenerateCommand_NestedWrite(t *testing.T) {
	dir := scaffoldFixture(t)
	res, err := gen(t, dir, false, "write-local", "db", "migrate-up")
	if err != nil {
		t.Fatal(err)
	}
	if want := filepath.Join(dir, "cmd", "db_migrate_up.go"); res.File != want || !res.Registered {
		t.Fatalf("result = %+v", res)
	}
	src := mustRead(t, res.File)
	for _, want := range []string{
		"cli.SetSideEffect(cmd, cli.SideEffectWriteLocal)",
		"cli.SetIdempotency(cmd, cli.IdempotencyNo)",
		"cli.IsDryRun(cmd)",
		"cli.RenderPlan(",
		"cli.SetNextSteps(",
		"cli.SetExamples(",
		"registerDbMigrateUp(root.Cmd)",
		`Use:   "migrate-up"`,
		`demo db migrate-up`,
	} {
		if !strings.Contains(src, want) {
			t.Errorf("generated file lacks %q:\n%s", want, src)
		}
	}
	if strings.Contains(src, "SetTopLevelVerb") {
		t.Errorf("a depth-2 leaf must not claim kit/top-level-verb:\n%s", src)
	}
}

func TestGenerateCommand_RefusesToOverwrite(t *testing.T) {
	dir := scaffoldFixture(t)
	if _, err := gen(t, dir, false, "read", "ghost"); err != nil {
		t.Fatal(err)
	}
	file := filepath.Join(dir, "cmd", "ghost.go")
	before := mustRead(t, file)
	if _, err := gen(t, dir, false, "write", "ghost"); err == nil {
		t.Fatal("second generate over an existing file must fail")
	}
	if mustRead(t, file) != before {
		t.Fatal("existing file was modified")
	}
}

func TestGenerateCommand_DryRunWritesNothing(t *testing.T) {
	dir := scaffoldFixture(t)
	res, err := gen(t, dir, true, "read", "ghost")
	if err != nil {
		t.Fatal(err)
	}
	if !res.DryRun || !res.Registered {
		t.Fatalf("result = %+v", res)
	}
	if _, err := os.Stat(filepath.Join(dir, "cmd", "ghost.go")); !os.IsNotExist(err) {
		t.Fatalf("dry run created the file (stat err=%v)", err)
	}
}

func TestGenerateCommand_DryRunStillRefusesOverwrite(t *testing.T) {
	dir := scaffoldFixture(t)
	if _, err := gen(t, dir, false, "read", "ghost"); err != nil {
		t.Fatal(err)
	}
	if _, err := gen(t, dir, true, "read", "ghost"); err == nil {
		t.Fatal("a preview must report the refusal the real run would hit")
	}
}

func TestGenerateCommand_NoRegistrationPoint(t *testing.T) {
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "main.go"), []byte("package main\n\nfunc main() {}\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	res, err := gen(t, dir, false, "read", "ghost")
	if err != nil {
		t.Fatal(err)
	}
	if res.Registered {
		t.Fatal("nothing was registered; Registered must be false")
	}
	if res.RegistrationHint != "root.Cmd.AddCommand(ghostCmd())" {
		t.Fatalf("hint = %q", res.RegistrationHint)
	}
	src := mustRead(t, res.File)
	if strings.Contains(src, "root.") || strings.Contains(src, "func init()") {
		t.Fatalf("with no root to reference the file must not touch one:\n%s", src)
	}
	if _, err := parser.ParseFile(token.NewFileSet(), res.File, src, parser.AllErrors); err != nil {
		t.Fatalf("fallback file does not parse: %v", err)
	}
	if got := mustRead(t, filepath.Join(dir, "main.go")); got != "package main\n\nfunc main() {}\n" {
		t.Fatalf("existing file changed: %q", got)
	}
}

func TestGenerateCommand_NestedHintNamesTheRegisterFunc(t *testing.T) {
	res, err := gen(t, t.TempDir(), false, "write", "db", "migrate")
	if err != nil {
		t.Fatal(err)
	}
	if res.RegistrationHint != "registerDbMigrate(root.Cmd)" {
		t.Fatalf("hint = %q", res.RegistrationHint)
	}
}

func TestGenerateCommand_RefusesUnknownRoot(t *testing.T) {
	// A cmd package whose root is not the scaffold's shape: no edits,
	// no guesses; the file is written with a hint.
	dir := t.TempDir()
	_ = os.MkdirAll(filepath.Join(dir, "cmd"), 0o755)
	other := "package cmd\n\nvar rootCmd = build()\n\nfunc build() int { return 1 }\n"
	if err := os.WriteFile(filepath.Join(dir, "cmd", "root.go"), []byte(other), 0o644); err != nil {
		t.Fatal(err)
	}
	res, err := gen(t, dir, false, "read", "ghost")
	if err != nil {
		t.Fatal(err)
	}
	if res.Registered || res.RegistrationHint == "" {
		t.Fatalf("result = %+v", res)
	}
	if mustRead(t, filepath.Join(dir, "cmd", "root.go")) != other {
		t.Fatal("root.go was edited")
	}
}

func TestGenerateCommand_IdentifierCollision(t *testing.T) {
	dir := scaffoldFixture(t)
	other := "package cmd\n\nfunc ghostCmd() {}\n"
	if err := os.WriteFile(filepath.Join(dir, "cmd", "other.go"), []byte(other), 0o644); err != nil {
		t.Fatal(err)
	}
	if _, err := gen(t, dir, false, "read", "ghost"); err == nil {
		t.Fatal("a name already declared in the package must be refused")
	}
	if _, err := os.Stat(filepath.Join(dir, "cmd", "ghost.go")); !os.IsNotExist(err) {
		t.Fatal("file written despite collision")
	}
}

func TestGenerateCommand_RejectsBadInput(t *testing.T) {
	dir := scaffoldFixture(t)
	for name, tc := range map[string]struct {
		effect string
		path   []string
		sum    string
	}{
		"no side effect":      {"", []string{"ghost"}, "x"},
		"unknown side effect": {"mutating", []string{"ghost"}, "x"},
		"no path":             {"read", nil, "x"},
		"three levels":        {"read", []string{"a", "b", "c"}, "x"},
		"uppercase":           {"read", []string{"Ghost"}, "x"},
		"reserved":            {"read", []string{"status"}, "x"},
		"os suffix":           {"read", []string{"db", "linux"}, "x"},
		"test suffix":         {"read", []string{"db", "test"}, "x"},
		"no summary":          {"read", []string{"ghost"}, ""},
		"newline summary":     {"read", []string{"ghost"}, "a\nb"},
	} {
		t.Run(name, func(t *testing.T) {
			_, err := template.GenerateCommand(template.CommandSpec{
				Path: tc.path, Summary: tc.sum, SideEffect: tc.effect, Dir: dir,
			}, false)
			if err == nil {
				t.Fatal("expected an error")
			}
		})
	}
	entries, _ := os.ReadDir(filepath.Join(dir, "cmd"))
	if len(entries) != 1 {
		t.Fatalf("bad input wrote files: %v", entries)
	}
}

func TestGenerateCommand_QuotesTheSummary(t *testing.T) {
	dir := scaffoldFixture(t)
	res, err := template.GenerateCommand(template.CommandSpec{
		Path: []string{"ghost"}, Summary: `Say "hi" \ there`, SideEffect: "read", Dir: dir,
	}, false)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := parser.ParseFile(token.NewFileSet(), res.File, mustRead(t, res.File), parser.AllErrors); err != nil {
		t.Fatalf("summary broke the generated file: %v", err)
	}
}

func TestCommandCmd_RequiresSideEffectFlag(t *testing.T) {
	dir := scaffoldFixture(t)
	out, err := runGroup(t, "command", "ghost", "--summary", "x", "--dir", dir)
	if err == nil {
		t.Fatalf("missing --side-effect must fail; out=%s", out)
	}
	if !strings.Contains(err.Error()+out, "side-effect") {
		t.Fatalf("error does not name the flag: %v / %s", err, out)
	}
	if _, serr := os.Stat(filepath.Join(dir, "cmd", "ghost.go")); !os.IsNotExist(serr) {
		t.Fatal("file written without a side-effect class")
	}
}

func TestCommandCmd_JSONOutput(t *testing.T) {
	dir := scaffoldFixture(t)
	buf := &bytes.Buffer{}
	root := newRoot(t)
	root.Cmd.AddCommand(template.GroupCmd(root))
	root.Cmd.SetOut(buf)
	root.Cmd.SetErr(buf)
	root.Cmd.SetArgs([]string{"template", "command", "db", "migrate", "--summary", "Run migrations",
		"--side-effect", "write-local", "--dir", dir, "--format", "json"})
	if err := root.Execute(context.Background()); err != nil {
		t.Fatalf("%v\n%s", err, buf.String())
	}
	var got map[string]any
	if err := json.Unmarshal(buf.Bytes(), &got); err != nil {
		t.Fatalf("not JSON: %v\n%s", err, buf.String())
	}
	if got["registered"] != true || got["command"] != "demo db migrate" {
		t.Fatalf("result = %v", got)
	}
	if _, err := os.Stat(filepath.Join(dir, "cmd", "db_migrate.go")); err != nil {
		t.Fatal(err)
	}
}
