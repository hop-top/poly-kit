package template

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"

	"github.com/spf13/cobra"
	"hop.top/kit/go/console/cli"
	"hop.top/kit/go/console/output"
)

// CommandSpec is the input of GenerateCommand.
type CommandSpec struct {
	// Path is the command's place in the tree: one word for a
	// top-level command, two for a leaf under a group.
	Path []string
	// Summary is the one-line description (cobra Short).
	Summary string
	// SideEffect is the kit/side-effect tier. Required, no default:
	// it decides which served surfaces may call the command.
	SideEffect string
	// Idempotency is yes, no or conditional. Empty derives it from
	// SideEffect: yes for a read, no for anything else.
	Idempotency string
	// Dir is the project root. Empty means the working directory.
	Dir string
}

// CommandResult is what GenerateCommand did, or with dryRun would do.
type CommandResult struct {
	File    string `json:"file"    yaml:"file"    table:"File,priority=9"`
	Command string `json:"command" yaml:"command" table:"Command,priority=8"`
	// Registered is true when the file mounts itself on the project's
	// root. When false nothing is mounted and RegistrationHint holds
	// the line to add.
	Registered       bool   `json:"registered"                  yaml:"registered"                  table:"Registered,priority=7"`
	RegistrationHint string `json:"registration_hint,omitempty" yaml:"registration_hint,omitempty" table:"Hint,priority=6"`
	DryRun           bool   `json:"dry_run"                     yaml:"dry_run"                     table:"-"`
}

var (
	segmentRe = regexp.MustCompile(`^[a-z][a-z0-9]*(-[a-z0-9]+)*$`)
	// reservedVerbs are the names a kit root owns at depth 1.
	reservedVerbs = map[string]bool{
		"status": true, "spec": true, "service": true, "help": true, "completion": true,
	}
	// buildSuffixes are file-name suffixes Go reads as build
	// constraints; a command file named with one would silently drop
	// out of the build.
	buildSuffixes = map[string]bool{
		"test": true, "aix": true, "android": true, "darwin": true, "dragonfly": true,
		"freebsd": true, "hurd": true, "illumos": true, "ios": true, "js": true,
		"linux": true, "nacl": true, "netbsd": true, "openbsd": true, "plan9": true,
		"solaris": true, "wasip1": true, "windows": true, "zos": true,
		"386": true, "amd64": true, "arm": true, "arm64": true, "loong64": true,
		"mips": true, "mips64": true, "mips64le": true, "mipsle": true, "ppc64": true,
		"ppc64le": true, "riscv64": true, "s390x": true, "sparc64": true, "wasm": true,
	}
	sideEffects = []cli.SideEffect{
		cli.SideEffectRead, cli.SideEffectWrite, cli.SideEffectWriteLocal,
		cli.SideEffectWriteShared, cli.SideEffectDestructive,
		cli.SideEffectDestructiveLocal, cli.SideEffectDestructiveShared,
		cli.SideEffectInteractive,
	}
)

func sideEffectNames() string {
	names := make([]string, len(sideEffects))
	for i, s := range sideEffects {
		names[i] = string(s)
	}
	return strings.Join(names, ", ")
}

func sideEffectConst(s cli.SideEffect) string {
	return "SideEffect" + pascal(strings.Split(string(s), "-"))
}

func pascal(words []string) string {
	var b strings.Builder
	for _, w := range words {
		if w != "" {
			b.WriteString(strings.ToUpper(w[:1]) + w[1:])
		}
	}
	return b.String()
}

func camel(words []string) string {
	p := pascal(words)
	return strings.ToLower(p[:1]) + p[1:]
}

func fileWords(path []string) []string {
	var out []string
	for _, seg := range path {
		out = append(out, strings.Split(seg, "-")...)
	}
	return out
}

func usage(format string, a ...any) error {
	return output.UsageError(fmt.Sprintf(format, a...))
}

// validateSpec checks spec and returns its parsed side-effect tier and
// idempotency class.
func validateSpec(spec CommandSpec) (cli.SideEffect, cli.Idempotency, error) {
	var se cli.SideEffect
	for _, s := range sideEffects {
		if string(s) == spec.SideEffect {
			se = s
		}
	}
	switch {
	case spec.SideEffect == "":
		return "", "", usage("--side-effect is required (one of: %s); it decides which served surfaces may call the command", sideEffectNames())
	case se == "":
		return "", "", usage("--side-effect %q is not a tier (one of: %s)", spec.SideEffect, sideEffectNames())
	}
	if n := len(spec.Path); n < 1 || n > 2 {
		return "", "", usage("command path takes one or two words (a command, or a group and its command); got %d", n)
	}
	for i, seg := range spec.Path {
		if !segmentRe.MatchString(seg) {
			return "", "", usage("%q is not a command name: lowercase letters, digits and single hyphens, starting with a letter", seg)
		}
		if i == 0 && reservedVerbs[seg] {
			return "", "", usage("%q is reserved by the kit root", seg)
		}
	}
	words := fileWords(spec.Path)
	if len(words) > 1 && buildSuffixes[words[len(words)-1]] {
		return "", "", usage("%q ends the file name in a Go build-constraint suffix and would drop out of the build; choose another name", words[len(words)-1])
	}
	if strings.TrimSpace(spec.Summary) == "" || strings.ContainsAny(spec.Summary, "\r\n") {
		return "", "", usage("--summary is required and must be one line")
	}
	idem := cli.IdempotencyNo
	if se == cli.SideEffectRead {
		idem = cli.IdempotencyYes
	}
	switch spec.Idempotency {
	case "":
	case "yes", "no", "conditional":
		idem = cli.Idempotency(spec.Idempotency)
	default:
		return "", "", usage("--idempotency %q is not one of: yes, no, conditional", spec.Idempotency)
	}
	return se, idem, nil
}

// GenerateCommand writes one Go command file into the project at
// spec.Dir, following the layout of the cli-go scaffold. With dryRun
// it validates and plans exactly the same way but writes nothing.
//
// The file registers itself from an init, the scaffold's convention,
// when the project has the scaffold's registration point (a
// package-level `var root = newRoot()` in <dir>/cmd). Otherwise the
// file is written without that init, nothing else is touched, and the
// result carries the line to add. An existing file is never replaced.
func GenerateCommand(spec CommandSpec, dryRun bool) (CommandResult, error) {
	se, idem, err := validateSpec(spec)
	if err != nil {
		return CommandResult{}, err
	}
	dir := spec.Dir
	if dir == "" {
		dir = "."
	}
	proj := detectProject(dir)

	words := fileWords(spec.Path)
	fn := camel(words) + "Cmd"
	typ := pascal(words) + "Result"
	reg := "register" + pascal(words)
	nested := len(spec.Path) == 2
	for _, id := range []string{fn, typ} {
		if proj.Decls[id] {
			return CommandResult{}, output.ConflictError(fmt.Sprintf("%s already declares %s; choose another command name", proj.CmdDir, id))
		}
	}
	if nested && proj.Decls[reg] {
		return CommandResult{}, output.ConflictError(fmt.Sprintf("%s already declares %s; choose another command name", proj.CmdDir, reg))
	}

	file := filepath.Join(proj.CmdDir, strings.Join(words, "_")+".go")
	if _, err := os.Lstat(file); err == nil {
		return CommandResult{}, output.ConflictError(fmt.Sprintf("%s already exists; kit never overwrites a command file", file))
	} else if !errors.Is(err, fs.ErrNotExist) {
		return CommandResult{}, err
	}

	path := strings.Join(spec.Path, " ")
	leaf := spec.Path[len(spec.Path)-1]
	d := commandData{
		Pkg: proj.Pkg, Type: typ, Fn: fn, Reg: reg, Path: path, Viper: "nil",
		Registered: proj.HasRoot, Nested: nested,
		DryRun:           isWriteLike(se) || isDestructiveLike(se),
		NextSteps:        se != cli.SideEffectRead,
		SideEffectConst:  sideEffectConst(se),
		IdempotencyConst: "Idempotency" + pascal([]string{string(idem)}),
		LeafQ:            strconv.Quote(leaf), SummaryQ: strconv.Quote(spec.Summary), PathQ: strconv.Quote(path),
		ExampleQ:     strconv.Quote(proj.Tool + " " + path),
		ExampleJSONQ: strconv.Quote(proj.Tool + " " + path + " --format json"),
		ExampleDryQ:  strconv.Quote(proj.Tool + " " + path + " --dry-run"),
		StatusQ:      strconv.Quote(proj.Tool + " status"),
	}
	if proj.HasRoot {
		d.Viper = "root.Viper"
	}
	if nested {
		d.Parent = spec.Path[0]
		d.ParentQ = strconv.Quote(spec.Path[0])
		d.GroupShortQ = strconv.Quote("Manage " + spec.Path[0] + " commands")
	}
	src, err := renderCommand(d)
	if err != nil {
		return CommandResult{}, err
	}

	res := CommandResult{File: file, Command: proj.Tool + " " + path, Registered: proj.HasRoot, DryRun: dryRun}
	if !proj.HasRoot {
		res.RegistrationHint = "root.Cmd.AddCommand(" + fn + "())"
		if nested {
			res.RegistrationHint = reg + "(root.Cmd)"
		}
	}
	if dryRun {
		return res, nil
	}
	if err := os.MkdirAll(proj.CmdDir, 0o755); err != nil {
		return CommandResult{}, err
	}
	// O_EXCL closes the window between the check above and the write.
	f, err := os.OpenFile(file, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o644)
	if err != nil {
		if errors.Is(err, fs.ErrExist) {
			return CommandResult{}, output.ConflictError(fmt.Sprintf("%s already exists; kit never overwrites a command file", file))
		}
		return CommandResult{}, err
	}
	if _, err := f.Write(src); err != nil {
		_ = f.Close()
		_ = os.Remove(file)
		return CommandResult{}, err
	}
	return res, f.Close()
}

func isWriteLike(s cli.SideEffect) bool {
	return s == cli.SideEffectWrite || s == cli.SideEffectWriteLocal || s == cli.SideEffectWriteShared
}

func isDestructiveLike(s cli.SideEffect) bool {
	return s == cli.SideEffectDestructive || s == cli.SideEffectDestructiveLocal || s == cli.SideEffectDestructiveShared
}

func commandCmd(_ *cli.Root) *cobra.Command {
	var spec CommandSpec
	cmd := &cobra.Command{
		Use:   "command <name> [<name>]",
		Short: "Generate a command file in a Go kit project",
		Long: "Write one Go command file into the project's cmd package, " +
			"stamped with every annotation kit validates at startup " +
			"(side effect, idempotency, examples, output schema, and the " +
			"top-level-verb marker or group wiring its depth needs).\n\n" +
			"With one name the command is top-level; with two the first " +
			"names its group. When the project has the cli-go scaffold's " +
			"registration point the file registers itself from an init; " +
			"otherwise it is written alone and the result names the line " +
			"to add. An existing file is never overwritten.",
		Args: cobra.RangeArgs(1, 2),
		RunE: func(cmd *cobra.Command, args []string) error {
			spec.Path = args
			dry := cli.IsDryRun(cmd)
			res, err := GenerateCommand(spec, dry)
			if err != nil {
				return err
			}
			if dry {
				plan := cli.Plan{Effects: []cli.Effect{{
					Kind: "create", Target: res.File, Reversible: true,
					Detail: "new command " + res.Command,
				}}}
				if res.Registered {
					plan.Effects[0].Detail += "; registers itself from init"
				} else {
					plan.Warnings = []string{"no registration point found; add: " + res.RegistrationHint}
				}
				return cli.RenderPlan(cmd, plan)
			}
			return output.Dispatch(cmd, nil, res)
		},
	}
	f := cmd.Flags()
	f.StringVar(&spec.Summary, "summary", "", "One-line description of the command (required)")
	f.StringVar(&spec.SideEffect, "side-effect", "", "kit/side-effect tier, no default: "+sideEffectNames()+" (required)")
	f.StringVar(&spec.Idempotency, "idempotency", "", "yes, no or conditional (default: yes for read, otherwise no)")
	f.StringVar(&spec.Dir, "dir", "", "Project root (default: working directory)")
	_ = cmd.MarkFlagRequired("summary")
	_ = cmd.MarkFlagRequired("side-effect")
	_ = cmd.MarkFlagDirname("dir")
	cli.SetSideEffect(cmd, cli.SideEffectWriteLocal)
	cli.SetIdempotency(cmd, cli.IdempotencyNo)
	if err := cli.SetOutputSchema(cmd, cli.OutputSchema{Type: &CommandResult{}, Version: "1.0"}); err != nil {
		panic(err)
	}
	_ = cli.SetExamples(cmd, []cli.Example{
		{Title: "A top-level read command", Command: "kit template command ghost --summary \"List ghosts\" --side-effect read"},
		{Title: "A write command under a group", Command: "kit template command db migrate --summary \"Run migrations\" --side-effect write-local"},
		{Title: "Preview without writing", Command: "kit template command ghost --summary \"List ghosts\" --side-effect read --dry-run"},
	})
	_ = cli.SetNextSteps(cmd, []cli.NextStep{
		{When: "on success", Suggest: "<tool> spec coverage --min 100", Reason: "confirm the new command carries every annotation"},
	})
	return cmd
}
