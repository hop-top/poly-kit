package mcpsdk

import (
	"encoding/json"
	"reflect"
	"testing"

	"github.com/modelcontextprotocol/go-sdk/mcp"
	"github.com/spf13/cobra"
	"github.com/spf13/viper"

	"hop.top/kit/go/console/output"
	"hop.top/kit/go/transport/cmdsurface"
)

type structuredRow struct {
	ID   int    `json:"id" table:"ID"`
	Name string `json:"name" table:"NAME"`
}

// newStructuredTree builds a kit-style root whose "list" leaf declares
// an output schema and renders rows through output.Dispatch, so the
// runner selects --format=json and clears Stdout.
func newStructuredTree() *cobra.Command {
	root := &cobra.Command{Use: "root"}
	v := viper.New()
	output.RegisterFlags(root, v)
	rows := []structuredRow{{1, "bolt"}, {2, "nut"}}
	root.AddCommand(&cobra.Command{
		Use: "list",
		RunE: func(cmd *cobra.Command, _ []string) error {
			return output.Dispatch(cmd, v, rows)
		},
		Annotations: map[string]string{
			"kit/side-effect":           "read",
			"kit/output-schema":         `{"type":"array"}`,
			"kit/output-schema-version": "1.0",
		},
	})
	return root
}

// A structured result's first text block carries the JSON of
// structuredContent, so a host that reads only content still gets the
// data (MCP 2025-06-18, Tools: Structured Content).
func TestStructuredResultTextCarriesJSON(t *testing.T) {
	srv, _ := newHarness(t, func(*cobra.Command) *cmdsurface.Bridge {
		return cmdsurface.New(newStructuredTree())
	})
	sess := connect(t, srv.URL+"/mcp", nil)

	res, err := sess.CallTool(t.Context(), &mcp.CallToolParams{Name: "list"})
	if err != nil {
		t.Fatalf("CallTool: %v", err)
	}
	if res.IsError {
		t.Fatalf("IsError = true: %s", textOf(res))
	}
	if res.StructuredContent == nil {
		t.Fatal("StructuredContent is nil")
	}
	if len(res.Content) == 0 {
		t.Fatal("no content blocks")
	}
	tc, ok := res.Content[0].(*mcp.TextContent)
	if !ok {
		t.Fatalf("content[0] type = %T, want *mcp.TextContent", res.Content[0])
	}
	if tc.Text == "" {
		t.Fatal("content[0].text is empty; structured data only in structuredContent")
	}
	var got any
	if err := json.Unmarshal([]byte(tc.Text), &got); err != nil {
		t.Fatalf("content[0].text is not JSON: %v: %q", err, tc.Text)
	}
	if !reflect.DeepEqual(got, res.StructuredContent) {
		t.Errorf("content[0].text JSON = %v, want structuredContent %v", got, res.StructuredContent)
	}
}

func TestRenderResultStructuredText(t *testing.T) {
	data := map[string]any{"id": "w-1"}
	tests := []struct {
		name string
		res  cmdsurface.Result
		want string
	}{
		{"data, empty stdout", cmdsurface.Result{Data: data}, `{"id":"w-1"}`},
		{"data, stdout kept", cmdsurface.Result{Stdout: "ok", Data: data}, "ok"},
		{"no data", cmdsurface.Result{Stdout: "plain"}, "plain"},
		{"no data, empty stdout", cmdsurface.Result{}, ""},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			out := renderResult(tt.res)
			if got := out.Content[0].(*mcp.TextContent).Text; got != tt.want {
				t.Errorf("content[0].text = %q, want %q", got, tt.want)
			}
			if len(out.Content) != 1 {
				t.Errorf("content blocks = %d, want 1", len(out.Content))
			}
		})
	}
}

func TestRenderResultStructuredKeepsStderr(t *testing.T) {
	out := renderResult(cmdsurface.Result{
		Stderr: "warn", ExitCode: 1, Data: map[string]any{"a": 1},
	})
	if !out.IsError {
		t.Error("IsError = false, want true")
	}
	if len(out.Content) != 2 {
		t.Fatalf("content blocks = %d, want 2", len(out.Content))
	}
	if got := out.Content[0].(*mcp.TextContent).Text; got != `{"a":1}` {
		t.Errorf("content[0] = %q", got)
	}
	if got := out.Content[1].(*mcp.TextContent).Text; got != "[stderr] warn" {
		t.Errorf("content[1] = %q", got)
	}
}
