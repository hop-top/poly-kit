package template

import (
	"bytes"
	"fmt"
	"go/format"
	"strings"
	"text/template"
)

// commandSource is the file `kit template command` writes. It follows
// the layout of the cli-go scaffold's hello.go: one file, an output
// type, a constructor, the annotations kit validates at startup, and
// (when the project has a root to register on) an init that mounts it.
// "~" stands for a backtick so struct tags can sit in a Go raw string.
const commandSource = `package {{.Pkg}}

import (
	"github.com/spf13/cobra"

	"hop.top/kit/go/console/cli"
	"hop.top/kit/go/console/output"
)

// {{.Type}} is what {{.Path}} prints. The json tags name the fields of
// the structured output (--format json on the CLI, ~data~ over REST and
// the socket); the table tags name the columns of the default
// rendering.
type {{.Type}} struct {
	Command string ~json:"command" table:"COMMAND"~
	Message string ~json:"message" table:"MESSAGE"~
}
{{if .Registered}}
func init() {
{{- if .Nested}}
	{{.Reg}}(root.Cmd)
{{- else}}
	root.Cmd.AddCommand({{.Fn}}())
{{- end}}
}
{{end}}
{{- if .Nested}}
// {{.Reg}} mounts {{.Path}} on parent, creating the {{.Parent}} group
// when no other command file has yet.
func {{.Reg}}(parent *cobra.Command) {
	var group *cobra.Command
	for _, c := range parent.Commands() {
		if c.Name() == {{.ParentQ}} {
			group = c
			break
		}
	}
	if group == nil {
		group = &cobra.Command{Use: {{.ParentQ}}, Short: {{.GroupShortQ}}}
		parent.AddCommand(group)
	}
	group.AddCommand({{.Fn}}())
}
{{end}}
// {{.Fn}} builds {{.Path}}. The annotations at the bottom are what
// kit validates at startup and what decides how the command is served:
// a read is a GET, a write is a POST, a destructive command is withheld
// until you permit it. Replace the RunE body; keep the annotations true
// to what it does.
func {{.Fn}}() *cobra.Command {
	cmd := &cobra.Command{
		Use:   {{.LeafQ}},
		Short: {{.SummaryQ}},
		Long:  {{.SummaryQ}},
		Args:  cobra.NoArgs,
		RunE: func(cmd *cobra.Command, args []string) error {
{{- if .DryRun}}
			if cli.IsDryRun(cmd) {
				return cli.RenderPlan(cmd, cli.Plan{Effects: []cli.Effect{
					{Kind: "update", Target: {{.PathQ}}, Detail: "describe what this command would change"},
				}})
			}
{{- end}}
			result := {{.Type}}{Command: {{.PathQ}}, Message: "not implemented yet"}
			return output.Dispatch(cmd, {{.Viper}}, []{{.Type}}{result})
		},
	}
	cli.SetSideEffect(cmd, cli.{{.SideEffectConst}})
	cli.SetIdempotency(cmd, cli.{{.IdempotencyConst}})
{{- if not .Nested}}
	cli.SetTopLevelVerb(cmd)
{{- end}}
	// The schema is what makes ~data~ real on every served surface.
	if err := cli.SetOutputSchema(cmd, cli.OutputSchema{Type: &[]{{.Type}}{}, Version: "1.0"}); err != nil {
		panic(err)
	}
	_ = cli.SetExamples(cmd, []cli.Example{
		{Title: "Run {{.Path}}", Command: {{.ExampleQ}}},
		{Title: "Run {{.Path}}, as data", Command: {{.ExampleJSONQ}}},
{{- if .DryRun}}
		{Title: "Preview {{.Path}} without changing anything", Command: {{.ExampleDryQ}}},
{{- end}}
	})
{{- if .NextSteps}}
	_ = cli.SetNextSteps(cmd, []cli.NextStep{
		{When: "on success", Suggest: {{.StatusQ}}, Reason: "confirm the change took effect"},
	})
{{- end}}
	return cmd
}
`

var commandTmpl = template.Must(template.New("command").Parse(strings.ReplaceAll(commandSource, "~", "`")))

// commandData is what commandTmpl renders.
type commandData struct {
	Pkg, Type, Fn, Reg, Path, Parent, Viper string
	Registered, Nested, DryRun, NextSteps   bool
	SideEffectConst, IdempotencyConst       string
	// Pre-quoted Go string literals.
	ParentQ, GroupShortQ, LeafQ, SummaryQ, PathQ string
	ExampleQ, ExampleJSONQ, ExampleDryQ, StatusQ string
}

// renderCommand renders and gofmts the command file.
func renderCommand(d commandData) ([]byte, error) {
	var buf bytes.Buffer
	if err := commandTmpl.Execute(&buf, d); err != nil {
		return nil, fmt.Errorf("render command: %w", err)
	}
	src, err := format.Source(buf.Bytes())
	if err != nil {
		return nil, fmt.Errorf("format generated command: %w\n%s", err, buf.String())
	}
	return src, nil
}
