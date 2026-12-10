package main

import (
	"strings"
	"testing"
)

// kit's own tree must pass the signature validator it ships: no leaf
// may redefine the root's --format or the output flag suite it carries
// (format-opt, format-help, cols, columns, template, output).
func TestKitRootHasNoShadowedGlobals(t *testing.T) {
	root, _ := newKitRoot("0.0.0-test")
	outputSuite := []string{"format", "format-opt", "format-help", "cols", "columns", "template", "output"}
	var got []string
	for _, v := range root.ValidateSignature().Violations {
		if v.Check != "local-globals" {
			continue
		}
		for _, name := range outputSuite {
			if strings.Contains(v.Detail, name) && shadows(v.Detail, name) {
				got = append(got, v.Path+": "+v.Detail)
				break
			}
		}
	}
	if len(got) > 0 {
		t.Fatalf("leaves shadow global flags:\n%s", strings.Join(got, "\n"))
	}
}

// shadows reports whether the violation detail ("leaf redefines global
// flag(s): a, b") names flag exactly.
func shadows(detail, flag string) bool {
	_, list, _ := strings.Cut(detail, ": ")
	for _, n := range strings.Split(list, ", ") {
		if n == flag {
			return true
		}
	}
	return false
}
