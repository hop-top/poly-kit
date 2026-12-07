package jsonassert

import (
	"bytes"
	"encoding/json"
	"fmt"
	"reflect"
	"sort"
	"strconv"
	"strings"
	"testing"
)

// Doc is the accepted input form: raw JSON bytes or a string.
type Doc interface {
	~string | ~[]byte
}

// Object is one closed-world scope over a decoded JSON object. Obtain
// it from AssertObject, AssertEach, Scope, Each or EachSameShape.
type Object struct {
	tb   testing.TB
	path string
	m    map[string]any
	seen map[string]bool
	open bool
}

// AssertObject decodes doc, requires a JSON object, runs fn against its
// root scope and then fails for every key fn did not account for.
func AssertObject[T Doc](tb testing.TB, doc T, fn func(*Object)) {
	tb.Helper()
	v := decode(tb, doc)
	m, ok := v.(map[string]any)
	if !ok {
		tb.Fatalf("jsonassert: $: want object, got %s", kind(v))
		return
	}
	runScope(tb, "$", m, fn)
}

// AssertEach decodes doc, requires a JSON array of objects and runs fn
// against every element in its own closed scope.
func AssertEach[T Doc](tb testing.TB, doc T, fn func(*Object)) {
	tb.Helper()
	v := decode(tb, doc)
	arr, ok := v.([]any)
	if !ok {
		tb.Fatalf("jsonassert: $: want array, got %s", kind(v))
		return
	}
	eachElement(tb, "$", arr, fn)
}

// Equals asserts key is present and its value equals want. want is
// compared by its JSON encoding, so 7, int64(7) and 7.0 are equal.
func (o *Object) Equals(key string, want any) *Object {
	o.tb.Helper()
	o.seen[key] = true
	got, ok := o.m[key]
	if !ok {
		o.tb.Errorf("jsonassert: %s: key absent, want %s", o.at(key), render(want))
		return o
	}
	w, err := normalize(want)
	if err != nil {
		o.tb.Errorf("jsonassert: %s: cannot encode want: %v", o.at(key), err)
		return o
	}
	if !reflect.DeepEqual(got, w) {
		o.tb.Errorf("jsonassert: %s: got %s, want %s", o.at(key), render(got), render(w))
	}
	return o
}

// Has asserts key is present with any value, null included.
func (o *Object) Has(key string) *Object {
	o.tb.Helper()
	o.seen[key] = true
	if _, ok := o.m[key]; !ok {
		o.tb.Errorf("jsonassert: %s: key absent", o.at(key))
	}
	return o
}

// Missing asserts key is absent. It accounts for the key, so a leaked
// field is reported once, at its own path.
func (o *Object) Missing(key string) *Object {
	o.tb.Helper()
	o.seen[key] = true
	if v, ok := o.m[key]; ok {
		o.tb.Errorf("jsonassert: %s: key present, want absent (value %s)", o.at(key), render(v))
	}
	return o
}

// Scope descends into the object at key and runs fn against it in a new
// closed scope.
func (o *Object) Scope(key string, fn func(*Object)) *Object {
	o.tb.Helper()
	o.seen[key] = true
	v, ok := o.m[key]
	if !ok {
		o.tb.Errorf("jsonassert: %s: key absent, want object", o.at(key))
		return o
	}
	m, ok := v.(map[string]any)
	if !ok {
		o.tb.Errorf("jsonassert: %s: want object, got %s", o.at(key), kind(v))
		return o
	}
	runScope(o.tb, o.at(key), m, fn)
	return o
}

// Each requires the value at key to be an array of objects and runs fn
// against every element in its own closed scope. An empty array passes.
func (o *Object) Each(key string, fn func(*Object)) *Object {
	o.tb.Helper()
	o.seen[key] = true
	arr, ok := o.array(key)
	if !ok {
		return o
	}
	eachElement(o.tb, o.at(key), arr, fn)
	return o
}

// EachSameShape is Each plus a same-shape rule: every element must carry the
// same key set and the same JSON type per key as the first element, so
// a field present on only some rows fails. An empty array passes.
func (o *Object) EachSameShape(key string, fn func(*Object)) *Object {
	o.tb.Helper()
	o.seen[key] = true
	arr, ok := o.array(key)
	if !ok {
		return o
	}
	base := o.at(key)
	eachElement(o.tb, base, arr, fn)
	var first map[string]any
	for i, el := range arr {
		m, ok := el.(map[string]any)
		if !ok {
			continue // eachElement already reported it
		}
		if first == nil {
			first = m
			continue
		}
		p := base + "[" + strconv.Itoa(i) + "]"
		if d := keyDiff(first, m); d != "" {
			o.tb.Errorf("jsonassert: %s: shape differs from %s[0]: %s", p, base, d)
			continue
		}
		for _, k := range sortedKeys(m) {
			if kind(first[k]) != kind(m[k]) {
				o.tb.Errorf("jsonassert: %s.%s: type %s differs from %s[0] (%s)",
					p, k, kind(m[k]), base, kind(first[k]))
			}
		}
	}
	return o
}

// Etc opts the current object out of the closed-world rule: keys the
// test did not mention are allowed. It does not apply to nested scopes.
func (o *Object) Etc() *Object {
	o.open = true
	return o
}

func (o *Object) array(key string) ([]any, bool) {
	o.tb.Helper()
	v, ok := o.m[key]
	if !ok {
		o.tb.Errorf("jsonassert: %s: key absent, want array", o.at(key))
		return nil, false
	}
	arr, ok := v.([]any)
	if !ok {
		o.tb.Errorf("jsonassert: %s: want array, got %s", o.at(key), kind(v))
		return nil, false
	}
	return arr, true
}

func (o *Object) at(key string) string { return o.path + "." + key }

func (o *Object) finish() {
	o.tb.Helper()
	if o.open {
		return
	}
	var extra []string
	for _, k := range sortedKeys(o.m) {
		if !o.seen[k] {
			extra = append(extra, strconv.Quote(k))
		}
	}
	if len(extra) > 0 {
		o.tb.Errorf("jsonassert: %s: unaccounted keys: %s", o.path, strings.Join(extra, ", "))
	}
}

func runScope(tb testing.TB, path string, m map[string]any, fn func(*Object)) {
	tb.Helper()
	o := &Object{tb: tb, path: path, m: m, seen: map[string]bool{}}
	fn(o)
	o.finish()
}

func eachElement(tb testing.TB, path string, arr []any, fn func(*Object)) {
	tb.Helper()
	for i, el := range arr {
		p := path + "[" + strconv.Itoa(i) + "]"
		m, ok := el.(map[string]any)
		if !ok {
			tb.Errorf("jsonassert: %s: want object, got %s", p, kind(el))
			continue
		}
		runScope(tb, p, m, fn)
	}
}

func decode[T Doc](tb testing.TB, doc T) any {
	tb.Helper()
	dec := json.NewDecoder(bytes.NewReader([]byte(doc)))
	var v any
	if err := dec.Decode(&v); err != nil {
		tb.Fatalf("jsonassert: invalid JSON: %v", err)
		return nil
	}
	if dec.More() {
		tb.Fatalf("jsonassert: invalid JSON: trailing data after top-level value")
		return nil
	}
	return v
}

func normalize(v any) (any, error) {
	b, err := json.Marshal(v)
	if err != nil {
		return nil, err
	}
	var out any
	if err := json.Unmarshal(b, &out); err != nil {
		return nil, err
	}
	return out, nil
}

func render(v any) string {
	b, err := json.Marshal(v)
	if err != nil {
		return fmt.Sprintf("%v", v)
	}
	return string(b)
}

func kind(v any) string {
	switch v.(type) {
	case nil:
		return "null"
	case bool:
		return "boolean"
	case float64:
		return "number"
	case string:
		return "string"
	case []any:
		return "array"
	case map[string]any:
		return "object"
	}
	return fmt.Sprintf("%T", v)
}

func sortedKeys(m map[string]any) []string {
	keys := make([]string, 0, len(m))
	for k := range m {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	return keys
}

// keyDiff reports keys present in only one of a and b, sorted.
func keyDiff(a, b map[string]any) string {
	var parts []string
	for _, k := range sortedKeys(a) {
		if _, ok := b[k]; !ok {
			parts = append(parts, "missing "+strconv.Quote(k))
		}
	}
	for _, k := range sortedKeys(b) {
		if _, ok := a[k]; !ok {
			parts = append(parts, "extra "+strconv.Quote(k))
		}
	}
	return strings.Join(parts, ", ")
}
