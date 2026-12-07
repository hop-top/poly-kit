package harness

import (
	"fmt"
	"io"
	"strings"
	"testing"

	"github.com/spf13/cobra"
	"hop.top/kit/go/console/cli"
)

type keyedTB struct {
	errs []string
}

func (k *keyedTB) Helper() {}
func (k *keyedTB) Errorf(f string, a ...any) {
	k.errs = append(k.errs, fmt.Sprintf(f, a...))
}
func (k *keyedTB) Fatalf(f string, a ...any) {
	k.errs = append(k.errs, fmt.Sprintf(f, a...))
}
func (k *keyedTB) Logf(string, ...any) {}
func (k *keyedTB) TempDir() string     { return "" }

func (k *keyedTB) joined() string { return strings.Join(k.errs, "\n") }

const keyedQ = "This is a destructive operation (htool eat). Continue? [y/N]"

func keyedRoot(t *testing.T, got *[]byte) *cobra.Command {
	t.Helper()
	leaf := &cobra.Command{
		Use: "eat", Short: "eat", Long: "Eat stdin.",
		RunE: func(cmd *cobra.Command, _ []string) error {
			b, err := io.ReadAll(cmd.InOrStdin())
			if got != nil {
				*got = b
			}
			return err
		},
	}
	cli.SetSideEffect(leaf, cli.SideEffectDestructive)
	cli.SetIdempotency(leaf, cli.IdempotencyYes)
	r := cli.New(cli.Config{Name: "htool", Version: "0.0.0", Short: "h"})
	r.Cmd.AddCommand(leaf)
	r.AutoRegisterFlags()
	r.WrapRunE()
	return r.Cmd
}

func keyedRun(t *testing.T, opts ...Option) (*keyedTB, *runResult) {
	t.Helper()
	cmd := keyedRoot(t, nil)
	base := []Option{
		Args("eat", "--confirm", "prompt"),
		WithStdin(strings.NewReader("payload")),
	}
	c := apply(append(base, opts...))
	res := runCaptured(c, cmd)
	tb := &keyedTB{}
	res.reportPromptErrs(tb)
	return tb, res
}

func TestKeyedPromptAnswers_MatchProceeds(t *testing.T) {
	var got []byte
	cmd := keyedRoot(t, &got)
	c := apply([]Option{
		Args("eat", "--confirm", "prompt"),
		WithStdin(strings.NewReader("payload")),
		// Surrounding whitespace is not significant.
		WithKeyedPromptAnswers(PromptAnswer{"  " + keyedQ + " \n", "y"}),
	})
	res := runCaptured(c, cmd)
	tb := &keyedTB{}
	res.reportPromptErrs(tb)
	if len(tb.errs) != 0 {
		t.Fatalf("unexpected violations: %s", tb.joined())
	}
	if res.exitCode != 0 {
		t.Fatalf("matched y must proceed, exit=%d err=%v", res.exitCode, res.runErr)
	}
	if string(got) != "payload" {
		t.Fatalf("payload = %q", got)
	}
}

func TestKeyedPromptAnswers_WrongQuestionFails(t *testing.T) {
	tb, res := keyedRun(t,
		WithKeyedPromptAnswers(PromptAnswer{"Delete everything?", "y"}))
	out := tb.joined()
	for _, want := range []string{"Delete everything?", keyedQ, "expected", "got"} {
		if !strings.Contains(out, want) {
			t.Errorf("message lacks %q:\n%s", want, out)
		}
	}
	if res.exitCode == 0 {
		t.Error("a mismatched question must not be answered")
	}
}

func TestKeyedPromptAnswers_HintIsPartOfQuestion(t *testing.T) {
	tb, _ := keyedRun(t, WithKeyedPromptAnswers(PromptAnswer{
		strings.TrimSuffix(keyedQ, " [y/N]"), "y"}))
	if len(tb.errs) == 0 {
		t.Fatal("question without its [y/N] hint must not match")
	}
}

func TestKeyedPromptAnswers_UnusedAnswerFails(t *testing.T) {
	tb, _ := keyedRun(t, WithKeyedPromptAnswers(
		PromptAnswer{keyedQ, "y"},
		PromptAnswer{"Second question?", "n"}))
	out := tb.joined()
	if !strings.Contains(out, "unused") || !strings.Contains(out, "Second question?") {
		t.Fatalf("want unused-answer failure naming the question:\n%s", out)
	}
}

func TestKeyedPromptAnswers_NoAnswerLeftFails(t *testing.T) {
	s := newPromptScript(nil)
	_, _ = s.Write([]byte("Anything?"))
	errs := s.finish()
	if len(errs) != 1 || !strings.Contains(errs[0], "Anything?") ||
		!strings.Contains(errs[0], "no answer left") {
		t.Fatalf("errs = %v", errs)
	}
}

func TestKeyedPromptAnswers_OutOfOrderFails(t *testing.T) {
	s := newPromptScript([]PromptAnswer{{"A?", "1"}, {"B?", "2"}})
	_, _ = s.Write([]byte("B? "))
	errs := s.finish()
	if len(errs) != 1 ||
		!strings.Contains(errs[0], `expected question "A?"`) ||
		!strings.Contains(errs[0], `got "B?"`) ||
		!strings.Contains(errs[0], "out of order") {
		t.Fatalf("errs = %v", errs)
	}
	// A mismatched prompt gets no answer.
	if n, err := s.Read(make([]byte, 8)); n != 0 || err != io.EOF {
		t.Fatalf("mismatch answered: n=%d err=%v", n, err)
	}
}

func TestKeyedPromptAnswers_InOrderTwoPrompts(t *testing.T) {
	s := newPromptScript([]PromptAnswer{{"A?", "1"}, {"B?", "2"}})
	for _, q := range []string{"A? ", "B?\n"} {
		_, _ = s.Write([]byte(q))
		b, _ := io.ReadAll(s)
		if len(b) != 2 {
			t.Fatalf("answer for %q = %q", q, b)
		}
	}
	if errs := s.finish(); len(errs) != 0 {
		t.Fatalf("errs = %v", errs)
	}
}

func TestWithPromptAnswers_UnchangedByKeyedVariant(t *testing.T) {
	c := apply([]Option{WithPromptAnswers(strings.NewReader("y\n"))})
	if c.keyedPromptsSet || !c.withTTY {
		t.Fatal("reader form must stay anonymous and imply a TTY")
	}
}
