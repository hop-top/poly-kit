package harness

import (
	"fmt"
	"io"
	"strings"
	"sync"
)

// PromptAnswer is one scripted exchange: the question a prompt must
// render and the answer the harness gives it.
type PromptAnswer struct {
	Question string
	Answer   string
}

// WithKeyedPromptAnswers scripts the interactive prompts as ordered
// (question, answer) pairs and verifies the exchange. Use it instead
// of [WithPromptAnswers] when the test must prove WHICH question each
// answer went to.
//
// Like WithPromptAnswers it implies [WithTTY], and the answers travel
// on the prompt terminal, never on the command's stdin. When both
// options are given the keyed script wins.
//
// The primitive fails, naming the expected and the actual question,
// when:
//   - a prompt's text differs from the next expected question;
//   - prompts arrive out of order;
//   - a prompt appears with no answer left;
//   - answers remain unused when the invocation ends.
//
// A prompt that fails to match gets no answer (EOF, which prompts
// read as a decline), so the command cannot proceed on a wrong
// question.
//
// Matching: a question matches when it equals the expected text after
// strings.TrimSpace on both sides, so the trailing space a prompt
// leaves before the cursor, and any leading or trailing newline, do
// not matter. Everything else is compared exactly and case
// sensitively, including the hint a prompt appends (for example
// "Delete 3 files? [y/N]"): write the expected question as the
// prompt renders it. The Answer is given verbatim; the harness adds
// the line terminator. An Answer must not contain a newline.
//
// Each invocation starts from the full script, so a primitive that
// invokes the command more than once replays it every time.
func WithKeyedPromptAnswers(pairs ...PromptAnswer) Option {
	cp := append([]PromptAnswer{}, pairs...)
	return func(c *config) {
		c.keyedPrompts = cp
		c.keyedPromptsSet = true
		c.withTTY = true
	}
}

// promptScript is the per-invocation state of a keyed script. It is
// both the sink the prompt writes its question to and the reader the
// prompt reads its answer from: each question is checked on Write and
// the matching answer, if any, is released to the next Read.
type promptScript struct {
	mu      sync.Mutex
	pairs   []PromptAnswer
	next    int
	pending string
	errs    []string
}

func newPromptScript(pairs []PromptAnswer) *promptScript {
	return &promptScript{pairs: pairs}
}

func normQuestion(s string) string { return strings.TrimSpace(s) }

// Write receives one rendered question.
func (s *promptScript) Write(p []byte) (int, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	got := normQuestion(string(p))
	s.pending = ""
	if s.next >= len(s.pairs) {
		s.errs = append(s.errs, fmt.Sprintf(
			"prompt with no answer left: got question %q, but all %d scripted answer(s) were already used",
			got, len(s.pairs)))
		return len(p), nil
	}
	want := normQuestion(s.pairs[s.next].Question)
	if got != want {
		msg := fmt.Sprintf(
			"prompt %d: expected question %q, got %q",
			s.next+1, want, got)
		for i := s.next + 1; i < len(s.pairs); i++ {
			if normQuestion(s.pairs[i].Question) == got {
				msg += fmt.Sprintf(
					" (out of order: that question is scripted as prompt %d)", i+1)
				break
			}
		}
		s.errs = append(s.errs, msg)
		return len(p), nil
	}
	s.pending = s.pairs[s.next].Answer + "\n"
	s.next++
	return len(p), nil
}

// Read releases the answer for the question just written, then EOF.
func (s *promptScript) Read(p []byte) (int, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.pending == "" {
		return 0, io.EOF
	}
	n := copy(p, s.pending)
	s.pending = s.pending[n:]
	return n, nil
}

// finish returns every violation, adding unused answers.
func (s *promptScript) finish() []string {
	s.mu.Lock()
	defer s.mu.Unlock()
	errs := append([]string{}, s.errs...)
	if len(errs) == 0 && s.next < len(s.pairs) {
		errs = append(errs, fmt.Sprintf(
			"%d scripted answer(s) unused: next expected question %q was never asked",
			len(s.pairs)-s.next, normQuestion(s.pairs[s.next].Question)))
	}
	return errs
}

// installKeyed installs the keyed script as the prompt terminal for
// one invocation and records its verdict on res when restored.
func (c *config) installKeyed(res *runResult) func() {
	s := newPromptScript(c.keyedPrompts)
	if installPromptSourceFn == nil {
		return func() {}
	}
	restore := installPromptSourceFn(s, s)
	return func() {
		restore()
		res.promptErrs = s.finish()
	}
}

// reportPromptErrs fails t once per keyed-prompt violation.
func (r *runResult) reportPromptErrs(t TB) {
	for _, e := range r.promptErrs {
		t.Errorf("keyed prompt answers: %s", e)
	}
}
