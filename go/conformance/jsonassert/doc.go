// Package jsonassert asserts the shape of JSON command output and REST
// response bodies under a closed-world rule: every key in the object
// under assertion must be accounted for, and a key the test did not
// mention fails the test unless the test opts out for that object with
// Etc.
//
// Mentioning a key means calling Equals, Has, Missing, Scope, Each or
// EachSameShape with it. Etc applies to the current object only; nested
// scopes opened with Scope, Each or EachSameShape start closed again.
//
//	jsonassert.AssertObject(t, stdout, func(o *jsonassert.Object) {
//	    o.Equals("id", 7).
//	        Missing("password_hash").
//	        Scope("owner", func(o *jsonassert.Object) {
//	            o.Has("id").Equals("email", "a@example.test")
//	        })
//	})
//
// Failures are reported through testing.TB.Errorf with the JSON path of
// the offending key ($.owner.email, $.items[2]); unaccounted keys are
// listed in sorted order so output is deterministic. Input that is not
// valid JSON, or not the expected container kind, fails fatally.
package jsonassert
