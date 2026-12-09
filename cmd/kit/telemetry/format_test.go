package telemetry

import (
	"bytes"
	"encoding/json"
	"strings"
	"testing"

	"github.com/spf13/cobra"
)

// runFormatted runs sub under a root carrying the global --format
// flag, the way kit mounts it, and returns stdout and stderr.
func runFormatted(t *testing.T, sub *cobra.Command, args ...string) (string, string) {
	t.Helper()
	root := &cobra.Command{Use: "kit", SilenceUsage: true, SilenceErrors: true}
	root.PersistentFlags().String("format", "table", "")
	root.PersistentFlags().Bool("dry-run", false, "")
	root.AddCommand(sub)
	var out, errb bytes.Buffer
	root.SetOut(&out)
	root.SetErr(&errb)
	root.SetArgs(append([]string{sub.Name()}, args...))
	if err := root.Execute(); err != nil {
		t.Fatalf("execute: %v\nstderr: %s", err, errb.String())
	}
	return out.String(), errb.String()
}

func decode(t *testing.T, s string) map[string]any {
	t.Helper()
	var doc map[string]any
	if err := json.Unmarshal([]byte(s), &doc); err != nil {
		t.Fatalf("stdout is not one JSON document: %v\n%q", err, s)
	}
	return doc
}

func TestEnable_FormatJSON(t *testing.T) {
	freshXDGForEnable(t)
	out, _ := runFormatted(t, enableCmd(), "--format", "json")
	doc := decode(t, out)
	if doc["action"] != "enable" {
		t.Errorf("action = %v", doc["action"])
	}
	if c, _ := doc["consent"].(map[string]any); c["state"] != "granted" {
		t.Errorf("consent = %v", doc["consent"])
	}
	if d := readBackDecision(t); d.State != "granted" {
		t.Errorf("not persisted: %v", d.State)
	}
}

func TestEnable_TableUnchanged(t *testing.T) {
	freshXDGForEnable(t)
	out, _ := runFormatted(t, enableCmd())
	if out != "Telemetry enabled. Run `kit telemetry status` to verify.\n" {
		t.Errorf("table output changed: %q", out)
	}
}

func TestDisable_FormatJSON(t *testing.T) {
	freshXDGForEnable(t)
	out, _ := runFormatted(t, disableCmd(), "--format", "json")
	doc := decode(t, out)
	if doc["action"] != "disable" {
		t.Errorf("action = %v", doc["action"])
	}
	if c, _ := doc["consent"].(map[string]any); c["state"] != "denied" {
		t.Errorf("consent = %v", doc["consent"])
	}
}

func TestReset_FormatJSON(t *testing.T) {
	withFreshXDG(t)
	out, errOut := runFormatted(t, resetCmd(), "--yes", "--format", "json")
	doc := decode(t, out)
	if doc["action"] != "reset" {
		t.Errorf("action = %v", doc["action"])
	}
	id, _ := doc["identity"].(map[string]any)
	if s, _ := id["installation_id"].(string); len(s) != 64 {
		t.Errorf("identity = %v", doc["identity"])
	}
	if strings.Contains(out, "[y/N]") || errOut != "" {
		t.Errorf("unexpected prompt output: %q / %q", out, errOut)
	}
}

func TestInspect_EmptySpool_FormatJSON_KeepsStdoutEmpty(t *testing.T) {
	withFreshXDGInspect(t)
	out, errOut := runFormatted(t, inspectCmd(), "--format", "json")
	if out != "" {
		t.Errorf("stdout must stay empty, got %q", out)
	}
	if !strings.Contains(errOut, "No spooled telemetry events") {
		t.Errorf("notice missing on stderr: %q", errOut)
	}
}
