package template

import (
	"go/ast"
	"go/parser"
	"go/token"
	"os"
	"path/filepath"
	"strconv"
	"strings"
)

// project is what the generator learns about the directory it writes
// into. It reads Go files; it never edits one.
type project struct {
	// CmdDir is where the command file goes: <dir>/cmd.
	CmdDir string
	// Pkg is the package name of the Go files already in CmdDir, or
	// "cmd" when there are none.
	Pkg string
	// HasRoot reports the registration point the cli-go scaffold
	// produces: a package-level `var root = newRoot()` in CmdDir.
	HasRoot bool
	// Tool is the name the root's cli.Config carries, falling back to
	// the project directory's base name.
	Tool string
	// Decls are the package-level identifiers already declared in
	// CmdDir, so a generated name cannot redeclare one.
	Decls map[string]bool
}

// detectProject inspects <dir>/cmd. A missing or unparsable cmd
// directory is not an error: the project simply has no registration
// point, and the command is written with a hint instead.
func detectProject(dir string) project {
	abs, err := filepath.Abs(dir)
	if err != nil {
		abs = dir
	}
	p := project{
		CmdDir: filepath.Join(abs, "cmd"),
		Pkg:    "cmd",
		Tool:   filepath.Base(abs),
		Decls:  map[string]bool{},
	}
	entries, err := os.ReadDir(p.CmdDir)
	if err != nil {
		return p
	}
	fset := token.NewFileSet()
	pkgSet := false
	for _, e := range entries {
		name := e.Name()
		if e.IsDir() || !strings.HasSuffix(name, ".go") || strings.HasSuffix(name, "_test.go") {
			continue
		}
		f, err := parser.ParseFile(fset, filepath.Join(p.CmdDir, name), nil, parser.SkipObjectResolution)
		if err != nil {
			continue
		}
		if !pkgSet {
			p.Pkg, pkgSet = f.Name.Name, true
		}
		if f.Name.Name != p.Pkg {
			continue
		}
		collectDecls(f, p.Decls)
		if hasScaffoldRoot(f) {
			p.HasRoot = true
		}
		if tool := toolName(f); tool != "" {
			p.Tool = tool
		}
	}
	return p
}

func collectDecls(f *ast.File, into map[string]bool) {
	for _, d := range f.Decls {
		switch d := d.(type) {
		case *ast.FuncDecl:
			if d.Recv == nil {
				into[d.Name.Name] = true
			}
		case *ast.GenDecl:
			for _, s := range d.Specs {
				switch s := s.(type) {
				case *ast.TypeSpec:
					into[s.Name.Name] = true
				case *ast.ValueSpec:
					for _, n := range s.Names {
						into[n.Name] = true
					}
				}
			}
		}
	}
}

// hasScaffoldRoot matches `var root = newRoot()`: the package-level
// root every command file in the scaffold registers itself on.
func hasScaffoldRoot(f *ast.File) bool {
	for _, d := range f.Decls {
		gd, ok := d.(*ast.GenDecl)
		if !ok || gd.Tok != token.VAR {
			continue
		}
		for _, s := range gd.Specs {
			vs := s.(*ast.ValueSpec)
			if len(vs.Names) != 1 || vs.Names[0].Name != "root" || len(vs.Values) != 1 {
				continue
			}
			call, ok := vs.Values[0].(*ast.CallExpr)
			if !ok {
				continue
			}
			if id, ok := call.Fun.(*ast.Ident); ok && id.Name == "newRoot" {
				return true
			}
		}
	}
	return false
}

// toolName returns the Name: "..." of the first cli.Config literal.
func toolName(f *ast.File) string {
	var name string
	ast.Inspect(f, func(n ast.Node) bool {
		if name != "" {
			return false
		}
		lit, ok := n.(*ast.CompositeLit)
		if !ok {
			return true
		}
		sel, ok := lit.Type.(*ast.SelectorExpr)
		if !ok || sel.Sel.Name != "Config" {
			return true
		}
		if x, ok := sel.X.(*ast.Ident); !ok || x.Name != "cli" {
			return true
		}
		for _, el := range lit.Elts {
			kv, ok := el.(*ast.KeyValueExpr)
			if !ok {
				continue
			}
			if k, ok := kv.Key.(*ast.Ident); ok && k.Name == "Name" {
				if bl, ok := kv.Value.(*ast.BasicLit); ok && bl.Kind == token.STRING {
					if s, err := strconv.Unquote(bl.Value); err == nil {
						name = s
					}
				}
			}
		}
		return false
	})
	return name
}
