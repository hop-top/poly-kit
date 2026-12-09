package template_test

import (
	"bytes"
	"context"
	"encoding/json"
	"testing"

	"hop.top/kit/cmd/kit/template"
)

// runUnderRoot mounts the group under a kit root, so the global
// --format flag is the one in play.
func runUnderRoot(t *testing.T, args ...string) string {
	t.Helper()
	root := newRoot(t)
	root.Cmd.AddCommand(template.GroupCmd(root))
	buf := &bytes.Buffer{}
	root.Cmd.SetOut(buf)
	root.Cmd.SetErr(&bytes.Buffer{})
	root.Cmd.SetArgs(append([]string{"template"}, args...))
	root.Cmd.SetContext(context.Background())
	if err := root.Cmd.Execute(); err != nil {
		t.Fatalf("%v: %v", args, err)
	}
	return buf.String()
}

func TestList_FormatJSON(t *testing.T) {
	var rows []map[string]string
	if err := json.Unmarshal([]byte(runUnderRoot(t, "list", "--format", "json")), &rows); err != nil {
		t.Fatalf("not JSON: %v", err)
	}
	if len(rows) == 0 || rows[0]["name"] == "" {
		t.Fatalf("rows = %v", rows)
	}
}

func TestShow_FormatJSON(t *testing.T) {
	var m map[string]any
	if err := json.Unmarshal([]byte(runUnderRoot(t, "show", "cli-go", "--format", "json")), &m); err != nil {
		t.Fatalf("not JSON: %v", err)
	}
	if m["Name"] != "cli-go" {
		t.Errorf("manifest = %v", m["Name"])
	}
}
