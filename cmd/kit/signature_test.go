package main

import (
	"strings"
	"testing"
)

// kit's own tree must pass the signature validator it ships: no leaf
// may redefine any flag the root declares.
func TestKitRootHasNoShadowedGlobals(t *testing.T) {
	root, _ := newKitRoot("0.0.0-test")
	var got []string
	for _, v := range root.ValidateSignature().Violations {
		if v.Check == "local-globals" {
			got = append(got, v.Path+": "+v.Detail)
		}
	}
	if len(got) > 0 {
		t.Fatalf("leaves shadow global flags:\n%s", strings.Join(got, "\n"))
	}
}
