# jsonassert

## What it answers

Whether the JSON a command or REST handler emits has exactly the shape
the test pinned: every key accounted for, so a field that leaks into the
output later fails the test instead of passing silently. For validating
stdout against a declared schema use `harness.AssertJSONSchema`; for
comparing whole recorded outputs use the golden diff in `harness/diff`.

## Use it when

- pin every key of an object → `jsonassert.AssertObject(t, out, fn)`
- pin a top-level array of objects → `jsonassert.AssertEach(t, out, fn)`
- assert a value → `o.Equals(key, want)`
- assert presence with any value, null included → `o.Has(key)`
- assert a field never leaks → `o.Missing(key)`
- descend into a nested object, closed again → `o.Scope(key, fn)`
- assert each element of an array → `o.Each(key, fn)`
- assert every row has one shared shape → `o.EachSameShape(key, fn)`
- allow unmentioned keys in this object only → `o.Etc()`

## Quick start

```go
import "hop.top/kit/go/conformance/jsonassert"

func TestShowJSON(t *testing.T) {
    out := `{"id":7,"owner":{"id":1,"email":"a@example.test"},"items":[{"sku":"a","qty":1}]}`
    jsonassert.AssertObject(t, out, func(o *jsonassert.Object) {
        o.Equals("id", 7).
            Missing("password_hash").
            Scope("owner", func(o *jsonassert.Object) {
                o.Has("id").Equals("email", "a@example.test")
            }).
            Each("items", func(o *jsonassert.Object) { o.Has("sku").Has("qty") })
    })
}
```

## Contract

- Input is `string` or `[]byte`; invalid JSON, trailing data or the wrong container kind fails fatally.
- Closed world: an object's keys minus the keys the callback mentioned are reported together, sorted, at the object's path.
- `Etc` opens the current object only; `Scope`, `Each` and `EachSameShape` always start closed.
- `Equals` compares JSON encodings, so `7`, `int64(7)` and `7.0` are equal; `null` is present.
- `EachSameShape` runs the callback per element, then requires the same key set and JSON types per key as element 0. Empty arrays pass `Each` and `EachSameShape`.
- Failures name the path: `$.owner.email`, `$.items[2]`.

## Neighbours

- [`../harness/`](../harness/README.md): behavioral assertions over a running CLI, including JSON-schema validation.
- [`../`](../README.md): static `AssertCLI` over the command tree.

## See also

- [Conformance reference](../../../docs/adopters/reference/conformance.md): the JSON assertions section
