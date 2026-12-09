package kitinit

import (
	"io"
	"os"
	"strings"
	"testing"
)

// TestPromptWizard_PromptsOnStderr guards stdout staying free of
// prompt text, so a structured --format summary parses as one document.
func TestPromptWizard_PromptsOnStderr(t *testing.T) {
	inR, inW, _ := os.Pipe()
	outR, outW, _ := os.Pipe()
	errR, errW, _ := os.Pipe()
	origIn, origOut, origErr := os.Stdin, os.Stdout, os.Stderr
	os.Stdin, os.Stdout, os.Stderr = inR, outW, errW
	t.Cleanup(func() { os.Stdin, os.Stdout, os.Stderr = origIn, origOut, origErr })

	_, _ = inW.WriteString("me@example.com\n")
	got, err := newPromptWizard().Ask("email", "Author email", "", nil)
	if err != nil || got != "me@example.com" {
		t.Fatalf("Ask = %q, %v", got, err)
	}
	_ = outW.Close()
	_ = errW.Close()
	stdout, _ := io.ReadAll(outR)
	stderr, _ := io.ReadAll(errR)
	if len(stdout) != 0 {
		t.Errorf("prompt leaked to stdout: %q", stdout)
	}
	if !strings.Contains(string(stderr), "Author email") {
		t.Errorf("prompt missing on stderr: %q", stderr)
	}
}
