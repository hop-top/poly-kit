package jsonassert_test

import (
	"testing"

	"hop.top/kit/go/conformance/jsonassert"
)

// TestReadmeQuickStart mirrors the README quick start.
func TestReadmeQuickStart(t *testing.T) {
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
