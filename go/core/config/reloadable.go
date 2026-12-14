package config

import (
	"context"
	"errors"
	"fmt"
	"reflect"
	"strings"
	"sync"
	"sync/atomic"

	"hop.top/kit/go/runtime/bus"
	"hop.top/kit/go/runtime/domain"
)

// Reloadable is a generic wrapper around a typed config snapshot that
// supports atomic, in-process hot reload. Consumers hold the *Reloadable
// (not the inner *T) and read the current snapshot via Snapshot. Each
// successful Reload swaps the held pointer atomically; readers see either
// the old fully-formed snapshot or the new one — never a torn write.
//
// T is expected to be a struct shape (a pointer-to-struct in the
// wrapper). Field-level mutability is opt-in via the `reload:"true"`
// struct tag; immutable changes are vetoed at reload time. See Partition
// (added in a follow-up subtask) for the partitioning contract.
//
// Reload events name changed fields but carry their values only for
// fields tagged `reload:"true,public"`; see ReloadedPayload.
//
// A Reloadable holds the live Options used to re-run Load. Callers may
// pass a fresh Options to Reload — typically only ExtraConfigPaths varies
// across reloads — and the new Options replaces the held one on success.
//
// Zero-value Reloadable is not useful; construct via New.
type Reloadable[T any] struct {
	cur    atomic.Pointer[T]
	mu     sync.Mutex // serializes Reload; readers never block
	opts   Options
	pub    domain.EventPublisher
	topics ReloadTopics
	source string
	// validate, when set, vets each candidate snapshot before the swap.
	validate func(*T) error
}

// ReloadTopics holds the per-action topic strings emitted by Reloadable.
//
// Reloadable publishes one event per reload outcome:
//   - Reloaded     — Reload swapped the snapshot atomically
//   - ReloadFailed — Reload was refused (immutable diff, load error or
//     validation error)
//
// Adopters override individual actions with WithReloadTopics or replace
// both with WithReloadTopicPrefix.
type ReloadTopics struct {
	Reloaded     bus.Topic
	ReloadFailed bus.Topic
}

// DefaultReloadTopics is the kit baseline used when no override is supplied.
// Each topic conforms to the kit 4-segment past-tense convention and
// passes bus.ValidateTopic.
var DefaultReloadTopics = ReloadTopics{
	Reloaded:     "kit.config.snapshot.reloaded",
	ReloadFailed: "kit.config.snapshot.reload_failed",
}

// reloadActions is the canonical action list passed to bus.PrefixTopics
// when expanding a 3-segment prefix.
var reloadActions = []string{"reloaded", "reload_failed"}

// defaultReloadSource is the Source field set on every published event.
const defaultReloadSource = "core.config"

// ReloadOption customizes a Reloadable at construction.
type ReloadOption func(*reloadConfig)

type reloadConfig struct {
	pub    domain.EventPublisher
	topics ReloadTopics
	source string
	// validate is the last WithReloadValidate; New checks its T.
	validate *validatorSpec
}

// validatorSpec records a WithReloadValidate call: the validator (nil
// clears) and the type it was written for, so New can refuse a
// mismatched one even when fn is a typed nil.
type validatorSpec struct {
	fn   any
	want reflect.Type
}

// WithReloadPublisher attaches an EventPublisher used to emit reload
// lifecycle events. Bus emission is opt-in: a nil publisher (the default)
// preserves the historical behavior — Reload swaps silently.
//
// Publishing is best-effort, fire-and-forget on a goroutine: it must not
// block or fail the reload flow. Errors from the publisher are dropped.
func WithReloadPublisher(p domain.EventPublisher) ReloadOption {
	return func(c *reloadConfig) { c.pub = p }
}

// WithReloadTopics replaces individual reload topics. Empty bus.Topic
// fields keep the corresponding DefaultReloadTopics value, so callers can
// override one action without restating the other.
func WithReloadTopics(t ReloadTopics) ReloadOption {
	return func(c *reloadConfig) {
		if t.Reloaded == "" {
			t.Reloaded = DefaultReloadTopics.Reloaded
		}
		if t.ReloadFailed == "" {
			t.ReloadFailed = DefaultReloadTopics.ReloadFailed
		}
		c.topics = t
	}
}

// WithReloadTopicPrefix sets both reload topics from a 3-segment prefix
// of the form "source.category.object". Composed topics are
// "<prefix>.reloaded" and "<prefix>.reload_failed".
//
// Panics if prefix fails bus.PrefixTopics validation. Constructors are
// wired at boot, so a misconfigured prefix is a programmer error.
func WithReloadTopicPrefix(prefix string) ReloadOption {
	tm, err := bus.PrefixTopics(prefix, reloadActions)
	if err != nil {
		panic(fmt.Sprintf("config.WithReloadTopicPrefix(%q): %v", prefix, err))
	}
	return func(c *reloadConfig) {
		c.topics = ReloadTopics{
			Reloaded:     tm["reloaded"],
			ReloadFailed: tm["reload_failed"],
		}
	}
}

// WithReloadSource overrides the Source string published with every event.
// Defaults to "core.config".
func WithReloadSource(src string) ReloadOption {
	return func(c *reloadConfig) { c.source = src }
}

// WithReloadValidate installs a validator. New runs it on the initial
// snapshot, and Reload on every candidate it loads (after
// Options.Finalize), before the immutable-field check and the swap. So it
// also sees candidates the immutable check would refuse, and its error
// then wins: a candidate that is invalid and changes an immutable field
// fails with the validator's error, not ErrImmutableChanged.
//
// A non-nil error refuses the reload: the held snapshot and Options stay,
// Reload returns the error wrapped (errors.Is and errors.As see it), and
// a reload_failed event with reason validation_error is published. The
// validator must not keep or mutate the candidate, and must not call
// Reload or Options on the Reloadable: Reload holds its lock while the
// validator runs, so either deadlocks. Snapshot is safe.
//
// T must match the Reloadable's type parameter; New panics otherwise,
// a typed nil included. The last WithReloadValidate wins; a nil fn
// clears an earlier one.
func WithReloadValidate[T any](fn func(*T) error) ReloadOption {
	spec := &validatorSpec{want: reflect.TypeFor[T]()}
	if fn != nil {
		spec.fn = fn
	}
	return func(c *reloadConfig) { c.validate = spec }
}

// New constructs a Reloadable seeded with initial. opts is the live
// Options re-used by Reload when no fresh Options is supplied. Caller
// keeps ownership of initial after the call; Reloadable does not mutate
// it. Pass options to attach a publisher and customize topics.
//
// initial must be non-nil. Pass a freshly Load()-ed pointer. New panics
// when a WithReloadValidate validator takes a type other than *T. With a
// validator, New runs it on initial and returns its error wrapped
// ("config: validate initial snapshot: ...") and no Reloadable, so the
// live snapshot is always one the validator accepted.
func New[T any](initial *T, opts Options, options ...ReloadOption) (*Reloadable[T], error) {
	if initial == nil {
		panic("config.New: initial *T is nil")
	}
	cfg := reloadConfig{
		topics: DefaultReloadTopics,
		source: defaultReloadSource,
	}
	for _, o := range options {
		o(&cfg)
	}
	r := &Reloadable[T]{
		opts:   opts,
		pub:    cfg.pub,
		topics: cfg.topics,
		source: cfg.source,
	}
	if v := cfg.validate; v != nil {
		if v.want != reflect.TypeFor[T]() {
			panic(fmt.Sprintf(
				"config.New: WithReloadValidate validator is func(*%s) error, want func(*%s) error",
				v.want, reflect.TypeFor[T](),
			))
		}
		if v.fn != nil {
			r.validate = v.fn.(func(*T) error)
			if err := r.validate(initial); err != nil {
				return nil, fmt.Errorf("config: validate initial snapshot: %w", err)
			}
		}
	}
	r.cur.Store(initial)
	return r, nil
}

// Snapshot returns the current snapshot pointer. Readers must treat the
// returned value as immutable: future reloads atomically swap to a new
// pointer rather than mutating the old one. A typical reader caches the
// pointer for a single operation and re-calls Snapshot for the next.
func (r *Reloadable[T]) Snapshot() *T {
	return r.cur.Load()
}

// Options returns a copy of the live Options used by the next Reload
// when invoked without an explicit Options argument. The returned value
// is safe to mutate (e.g. to add an ExtraConfigPath) before passing back
// to Reload.
func (r *Reloadable[T]) Options() Options {
	r.mu.Lock()
	defer r.mu.Unlock()
	return r.opts
}

// ErrImmutableChanged is returned by Reload when one or more fields not
// tagged `reload:"true"` differ between the old and new snapshots. The
// snapshot held by the Reloadable is unchanged.
//
// The Paths slice lists the dotted field paths whose values differ. The
// failure event published to the bus carries the same list. Neither the
// error text nor the event carries the fields' values.
type ErrImmutableChanged struct {
	Paths []string
}

func (e *ErrImmutableChanged) Error() string {
	return fmt.Sprintf(
		"config reload vetoed: immutable field(s) changed: %s",
		strings.Join(e.Paths, ", "),
	)
}

// Is reports whether target is an *ErrImmutableChanged so callers can use
// errors.Is for sentinel-style matching.
func (e *ErrImmutableChanged) Is(target error) bool {
	_, ok := target.(*ErrImmutableChanged)
	return ok
}

// Reload re-runs Load against newOpts (files, env, overrides, then
// Options.Finalize), partitions the result, and:
//
//   - returns the wrapped error from Load if loading or Finalize fails —
//     emitting a reload_failed event with a fixed summary (never the
//     error text)
//   - returns the wrapped validator error (without swapping) if the
//     WithReloadValidate validator rejects the new snapshot — emitting a
//     reload_failed event with reason validation_error
//   - returns ErrImmutableChanged (without swapping) if any non-tagged
//     field differs from the held snapshot — emitting a reload_failed
//     event with the offending paths
//   - otherwise atomically swaps the held snapshot to the new pointer,
//     replaces the held Options with newOpts, and emits a reloaded event
//     naming the changed reloadable paths (values for public ones only)
//
// Reload serializes concurrent calls via an internal mutex. Readers using
// Snapshot() are not blocked by an in-flight reload; they observe either
// the pre-reload pointer or the post-reload pointer, never a partial state.
func (r *Reloadable[T]) Reload(newOpts Options) error {
	r.mu.Lock()
	defer r.mu.Unlock()

	old := r.cur.Load()
	var fresh T
	if err := Load(&fresh, newOpts); err != nil {
		reason := ReloadFailReasonLoadError
		var fe *finalizeError
		if errors.As(err, &fe) {
			reason = ReloadFailReasonFinalizeError
		}
		r.publishFailed(newOpts, reason, nil, err)
		return fmt.Errorf("config reload: %w", err)
	}

	if r.validate != nil {
		if err := r.validate(&fresh); err != nil {
			r.publishFailed(newOpts, ReloadFailReasonValidationError, nil, err)
			return fmt.Errorf("config reload: validate: %w", err)
		}
	}

	mutablePaths, immutablePaths, err := Partition(&fresh)
	if err != nil {
		r.publishFailed(newOpts, ReloadFailReasonLoadError, nil, err)
		return fmt.Errorf("config reload: partition new snapshot: %w", err)
	}

	immDiff, err := diffPaths(old, &fresh, immutablePaths)
	if err != nil {
		r.publishFailed(newOpts, ReloadFailReasonLoadError, nil, err)
		return fmt.Errorf("config reload: diff immutable: %w", err)
	}
	if len(immDiff) > 0 {
		offending := make([]string, 0, len(immDiff))
		for path := range immDiff {
			offending = append(offending, path)
		}
		sortStrings(offending)
		errOut := &ErrImmutableChanged{Paths: offending}
		r.publishFailed(newOpts, ReloadFailReasonImmutableChanged, offending, errOut)
		return errOut
	}

	mutDiff, err := diffPaths(old, &fresh, mutablePaths)
	if err != nil {
		r.publishFailed(newOpts, ReloadFailReasonLoadError, nil, err)
		return fmt.Errorf("config reload: diff mutable: %w", err)
	}

	r.cur.Store(&fresh)
	r.opts = newOpts
	r.publishReloaded(newOpts, mutDiff, partitionFor(reflect.TypeFor[T]()).public)
	return nil
}

// sortStrings sorts in ascending order in place. Diff path slices are
// tiny, so a small insertion-sort keeps imports lean and runtime O(n^2)
// is irrelevant.
func sortStrings(in []string) {
	for i := 1; i < len(in); i++ {
		for j := i; j > 0 && in[j-1] > in[j]; j-- {
			in[j-1], in[j] = in[j], in[j-1]
		}
	}
}

// reloadableErrIs hooks into the errors package so static-analysis tools
// see the package-level use.
var _ = errors.Is

// publish performs a best-effort, non-blocking publish. nil publisher
// is a no-op so adopters who never opt in pay nothing.
func (r *Reloadable[T]) publish(topic bus.Topic, payload any) {
	if r.pub == nil || topic == "" {
		return
	}
	go func() {
		_ = r.pub.Publish(context.Background(), string(topic), r.source, payload)
	}()
}

// publishReloaded fires the success topic: every changed path in
// Changed, values only for the paths in public.
func (r *Reloadable[T]) publishReloaded(
	opts Options, diff map[string]FieldDiff, public map[string]bool,
) {
	changed := make([]string, 0, len(diff))
	var values map[string]FieldDiff
	for path, d := range diff {
		changed = append(changed, path)
		if public[path] {
			if values == nil {
				values = map[string]FieldDiff{}
			}
			values[path] = d
		}
	}
	sortStrings(changed)
	r.publish(r.topics.Reloaded, ReloadedPayload{
		Changed:     changed,
		Values:      values,
		SourcePaths: collectSourcePaths(opts),
	})
}

// reloadFailSummary is the Error text of a failure event per reason. A
// decoder, Finalize or a validator may quote a config value in its error,
// so the event never carries that text; the error Reload returns does.
var reloadFailSummary = map[ReloadFailReason]string{
	ReloadFailReasonLoadError:       "config reload: load failed",
	ReloadFailReasonValidationError: "config reload: validation failed",
	ReloadFailReasonFinalizeError:   "config reload: finalize failed",
	ReloadFailReasonAborted:         "config reload: aborted by a panic",
}

// publishFailed fires the failure topic. It carries paths, never field
// values: an ErrImmutableChanged text holds paths only, and every other
// reason publishes its fixed summary instead of the error text.
func (r *Reloadable[T]) publishFailed(
	opts Options, reason ReloadFailReason, offending []string, err error,
) {
	if r.pub == nil {
		return
	}
	msg, ok := reloadFailSummary[reason]
	if reason == ReloadFailReasonImmutableChanged {
		msg, ok = err.Error(), true
	}
	if !ok {
		msg = "config reload: failed"
	}
	r.publish(r.topics.ReloadFailed, ReloadFailedPayload{
		Reason:      reason,
		Offending:   offending,
		Error:       msg,
		SourcePaths: collectSourcePaths(opts),
	})
}

// collectSourcePaths returns the ordered set of file paths Load
// considered for opts; the user slot is the file in use (a legacy file when
// that is the user layer). Empty slots are preserved so subscribers can tell
// which layer was unset.
func collectSourcePaths(opts Options) []string {
	user, _, err := effectiveUserPath(opts)
	if err != nil {
		user = opts.UserConfigPath
	}
	out := []string{
		opts.SystemConfigPath,
		user,
		opts.ProjectConfigPath,
	}
	out = append(out, opts.ExtraConfigPaths...)
	return out
}
