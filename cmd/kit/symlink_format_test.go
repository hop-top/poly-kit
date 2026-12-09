package main

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"runtime"
	"testing"

	"hop.top/kit/go/console/cli"
)

func TestSymlinkCmd_FormatJSON(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("Unix symlink semantics")
	}
	target := filepath.Join(t.TempDir(), "demo")
	touch(t, target)
	dir := t.TempDir()

	root := cli.New(cli.Config{Name: "kit", Version: "test", DisableValidate: true})
	root.Cmd.AddCommand(symlinkCmd(root))
	var out bytes.Buffer
	root.Cmd.SetOut(&out)
	root.Cmd.SetErr(&bytes.Buffer{})
	root.Cmd.SetArgs([]string{"symlink", "--target", target, "--name", "demo",
		"--dir", dir, "--format", "json"})
	if err := root.Cmd.Execute(); err != nil {
		t.Fatalf("symlink: %v", err)
	}
	var doc map[string]any
	if err := json.Unmarshal(out.Bytes(), &doc); err != nil {
		t.Fatalf("stdout is not one JSON document: %v\n%q", err, out.String())
	}
	if doc["result"] != "created" || doc["target"] != target {
		t.Errorf("doc = %v", doc)
	}
	if _, err := os.Lstat(filepath.Join(dir, "demo")); err != nil {
		t.Errorf("link missing: %v", err)
	}
}
