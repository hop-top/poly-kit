package jsonassert

import (
	"fmt"
	"runtime"
	"strings"
	"sync"
	"testing"
)

// recorder is a testing.TB that captures failures instead of failing
// the surrounding test. Fatalf stops the calling goroutine like the
// real one.
type recorder struct {
	testing.TB
	msgs []string
}

func (r *recorder) Helper() {}

func (r *recorder) Errorf(f string, a ...any) {
	r.msgs = append(r.msgs, fmt.Sprintf(f, a...))
}

func (r *recorder) Fatalf(f string, a ...any) {
	r.Errorf(f, a...)
	runtime.Goexit()
}

func (r *recorder) all() string { return strings.Join(r.msgs, "\n") }

// run executes fn against a recorder in its own goroutine so Fatalf's
// Goexit is contained.
func run(fn func(tb testing.TB)) *recorder {
	r := &recorder{TB: &testing.T{}}
	var wg sync.WaitGroup
	wg.Add(1)
	go func() {
		defer wg.Done()
		fn(r)
	}()
	wg.Wait()
	return r
}

const doc = `{"id":7,"name":"widget","tags":["a","b"],"owner":{"id":1,"email":"x@y.z"}}`

func TestAllKeysAccountedPasses(t *testing.T) {
	r := run(func(tb testing.TB) {
		AssertObject(tb, doc, func(o *Object) {
			o.Equals("id", 7).
				Equals("name", "widget").
				Equals("tags", []string{"a", "b"}).
				Scope("owner", func(o *Object) {
					o.Has("id").Equals("email", "x@y.z")
				})
		})
	})
	if len(r.msgs) != 0 {
		t.Fatalf("unexpected failures: %s", r.all())
	}
}

func TestUnmentionedKeyFails(t *testing.T) {
	r := run(func(tb testing.TB) {
		AssertObject(tb, []byte(`{"b":1,"a":2,"z":3,"c":4}`), func(o *Object) {
			o.Has("c")
		})
	})
	got := r.all()
	if !strings.Contains(got, `$`) || !strings.Contains(got, `"a", "b", "z"`) {
		t.Fatalf("want sorted unaccounted keys at $, got: %s", got)
	}
	if strings.Contains(got, `"c"`) {
		t.Fatalf("mentioned key reported: %s", got)
	}
}

func TestEtcAllowsUnmentioned(t *testing.T) {
	r := run(func(tb testing.TB) {
		AssertObject(tb, doc, func(o *Object) {
			o.Equals("id", 7).Etc()
		})
	})
	if len(r.msgs) != 0 {
		t.Fatalf("unexpected failures: %s", r.all())
	}
}

func TestEtcDoesNotLeakIntoNestedScope(t *testing.T) {
	r := run(func(tb testing.TB) {
		AssertObject(tb, doc, func(o *Object) {
			o.Etc().Scope("owner", func(o *Object) {
				o.Has("id")
			})
		})
	})
	got := r.all()
	if !strings.Contains(got, "$.owner") || !strings.Contains(got, `"email"`) {
		t.Fatalf("nested scope must stay closed, got: %s", got)
	}
}

func TestEtcInNestedDoesNotOpenParent(t *testing.T) {
	r := run(func(tb testing.TB) {
		AssertObject(tb, doc, func(o *Object) {
			o.Equals("id", 7).Scope("owner", func(o *Object) { o.Etc() })
		})
	})
	got := r.all()
	if !strings.Contains(got, `"name", "tags"`) || strings.Contains(got, "$.owner") {
		t.Fatalf("parent must stay closed, nested open, got: %s", got)
	}
}

func TestMissingCatchesLeakedField(t *testing.T) {
	r := run(func(tb testing.TB) {
		AssertObject(tb, `{"id":1,"password_hash":"x"}`, func(o *Object) {
			o.Has("id").Missing("password_hash")
		})
	})
	got := r.all()
	if !strings.Contains(got, "$.password_hash") {
		t.Fatalf("want path of leaked key, got: %s", got)
	}
}

func TestMissingPassesWhenAbsent(t *testing.T) {
	r := run(func(tb testing.TB) {
		AssertObject(tb, `{"id":1}`, func(o *Object) {
			o.Has("id").Missing("secret")
		})
	})
	if len(r.msgs) != 0 {
		t.Fatalf("unexpected failures: %s", r.all())
	}
}

func TestEqualsMismatchAndAbsent(t *testing.T) {
	r := run(func(tb testing.TB) {
		AssertObject(tb, `{"n":1}`, func(o *Object) {
			o.Equals("n", 2).Equals("nope", 1).Has("gone")
		})
	})
	got := r.all()
	for _, w := range []string{"$.n", "$.nope", "$.gone"} {
		if !strings.Contains(got, w) {
			t.Fatalf("want %s in: %s", w, got)
		}
	}
}

func TestNullIsPresent(t *testing.T) {
	r := run(func(tb testing.TB) {
		AssertObject(tb, `{"n":null}`, func(o *Object) { o.Has("n") })
	})
	if len(r.msgs) != 0 {
		t.Fatalf("null must count as present: %s", r.all())
	}
	r = run(func(tb testing.TB) {
		AssertObject(tb, `{"n":null}`, func(o *Object) { o.Equals("n", nil) })
	})
	if len(r.msgs) != 0 {
		t.Fatalf("Equals nil: %s", r.all())
	}
}

func TestEachClosedPerElement(t *testing.T) {
	in := `{"items":[{"id":1},{"id":2,"extra":true}]}`
	r := run(func(tb testing.TB) {
		AssertObject(tb, in, func(o *Object) {
			o.Each("items", func(o *Object) { o.Has("id") })
		})
	})
	got := r.all()
	if !strings.Contains(got, "$.items[1]") || !strings.Contains(got, `"extra"`) {
		t.Fatalf("want element path + extra key: %s", got)
	}
	if strings.Contains(got, "$.items[0]") {
		t.Fatalf("element 0 is fine: %s", got)
	}
}

func TestEachPasses(t *testing.T) {
	r := run(func(tb testing.TB) {
		AssertObject(tb, `{"items":[{"id":1},{"id":2}]}`, func(o *Object) {
			o.Each("items", func(o *Object) { o.Has("id") })
		})
	})
	if len(r.msgs) != 0 {
		t.Fatalf("unexpected: %s", r.all())
	}
}

func TestEachNotArray(t *testing.T) {
	r := run(func(tb testing.TB) {
		AssertObject(tb, `{"items":{"id":1}}`, func(o *Object) {
			o.Each("items", func(o *Object) {})
		})
	})
	if !strings.Contains(r.all(), "$.items") {
		t.Fatalf("want path: %s", r.all())
	}
}

func TestEachNonObjectElement(t *testing.T) {
	r := run(func(tb testing.TB) {
		AssertObject(tb, `{"items":[1]}`, func(o *Object) {
			o.Each("items", func(o *Object) {})
		})
	})
	if !strings.Contains(r.all(), "$.items[0]") {
		t.Fatalf("want element path: %s", r.all())
	}
}

func TestEachSameShapeRequiresUniformShape(t *testing.T) {
	r := run(func(tb testing.TB) {
		AssertObject(tb, `{"rows":[{"id":1,"n":"a"},{"id":2},{"id":"x","n":"b"}]}`, func(o *Object) {
			o.EachSameShape("rows", func(o *Object) { o.Has("id").Etc() })
		})
	})
	got := r.all()
	if !strings.Contains(got, "$.rows[1]") || !strings.Contains(got, `"n"`) {
		t.Fatalf("want key-set drift at rows[1]: %s", got)
	}
	if !strings.Contains(got, "$.rows[2].id") {
		t.Fatalf("want type drift at rows[2].id: %s", got)
	}
}

func TestEachSameShapePasses(t *testing.T) {
	r := run(func(tb testing.TB) {
		AssertObject(tb, `{"rows":[{"id":1,"n":"a"},{"id":2,"n":"b"}]}`, func(o *Object) {
			o.EachSameShape("rows", func(o *Object) { o.Has("id").Has("n") })
		})
	})
	if len(r.msgs) != 0 {
		t.Fatalf("unexpected: %s", r.all())
	}
}

func TestAssertEachTopLevelArray(t *testing.T) {
	r := run(func(tb testing.TB) {
		AssertEach(tb, `[{"id":1},{"id":2,"x":1}]`, func(o *Object) { o.Has("id") })
	})
	if !strings.Contains(r.all(), "$[1]") {
		t.Fatalf("want $[1]: %s", r.all())
	}
}

func TestNonObjectInput(t *testing.T) {
	for _, in := range []string{`[1,2]`, `"s"`, `3`, `null`} {
		called := false
		r := run(func(tb testing.TB) {
			AssertObject(tb, in, func(o *Object) { called = true })
		})
		if len(r.msgs) == 0 || called {
			t.Fatalf("%s: want fatal without callback, got %v called=%v", in, r.msgs, called)
		}
	}
}

func TestInvalidJSON(t *testing.T) {
	for _, in := range []string{``, `{`, `{"a":1} trailing`, `nope`} {
		r := run(func(tb testing.TB) {
			AssertObject(tb, in, func(o *Object) { o.Etc() })
		})
		if len(r.msgs) == 0 || !strings.Contains(r.all(), "invalid JSON") {
			t.Fatalf("%q: want invalid JSON failure, got %v", in, r.msgs)
		}
	}
}

func TestDeterministicOutput(t *testing.T) {
	in := `{"q":1,"w":1,"e":1,"r":1,"t":1,"y":1}`
	first := run(func(tb testing.TB) { AssertObject(tb, in, func(o *Object) {}) }).all()
	for i := 0; i < 20; i++ {
		if got := run(func(tb testing.TB) { AssertObject(tb, in, func(o *Object) {}) }).all(); got != first {
			t.Fatalf("nondeterministic:\n%s\n%s", first, got)
		}
	}
	if !strings.Contains(first, `"e", "q", "r", "t", "w", "y"`) {
		t.Fatalf("not sorted: %s", first)
	}
}
