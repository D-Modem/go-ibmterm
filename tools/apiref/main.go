// SPDX-License-Identifier: AGPL-3.0-only
// Copyright (C) 2026 D-Modem Authors

// SPDX-License-Identifier: MIT
//
// apiref writes an API reference page of the site (docs/api.md,
// docs/api-tn3270.md, docs/api-tn5250.md) from the doc comments of one
// package (go/doc, as go doc and pkg.go.dev read them). It is a module of
// its own so that the go.mod of go-ibmterm stays at Go 1.18.
//
//	cd tools/apiref && go run . ../.. ../../docs/api.md
//	cd tools/apiref && go run . ../../tn5250 ../../docs/api-tn5250.md github.com/D-Modem/go-ibmterm/tn5250
package main

import (
	"bytes"
	"fmt"
	"go/ast"
	"go/doc"
	"go/doc/comment"
	"go/parser"
	"go/printer"
	"go/token"
	"io/fs"
	"os"
	"strings"
)

// main writes the reference page of the package directory in os.Args[1]
// to the file in os.Args[2].
func main() {
	if len(os.Args) != 3 && len(os.Args) != 4 {
		fmt.Fprintln(os.Stderr, "usage: apiref <package dir> <out.md> [import path]")
		os.Exit(2)
	}
	importPath := "github.com/D-Modem/go-ibmterm"
	if len(os.Args) == 4 {
		importPath = os.Args[3]
	}
	out, err := reference(os.Args[1], importPath)
	if err == nil {
		err = os.WriteFile(os.Args[2], out, 0o644)
	}
	if err != nil {
		fmt.Fprintln(os.Stderr, "apiref:", err)
		os.Exit(1)
	}
}

// reference returns the Markdown page of the package in dir, with the
// import path importPath.
func reference(dir, importPath string) ([]byte, error) {
	fset := token.NewFileSet()
	pkgs, err := parser.ParseDir(fset, dir, func(fi fs.FileInfo) bool {
		return !strings.HasSuffix(fi.Name(), "_test.go")
	}, parser.ParseComments)
	if err != nil {
		return nil, err
	}
	var files []*ast.File
	name := ""
	for n, p := range pkgs {
		name = n
		for _, f := range p.Files {
			files = append(files, f)
		}
	}
	if len(pkgs) != 1 {
		return nil, fmt.Errorf("%s: want one package, have %d", dir, len(pkgs))
	}
	pkg, err := doc.NewFromFiles(fset, files, importPath)
	if err != nil {
		return nil, err
	}

	r := &writer{fset: fset, pkg: pkg}
	r.printf("<!-- Made by tools/apiref from the package's doc comments: change the code, not this page. -->\n\n")
	r.printf("# API reference\n\n")
	r.printf("The exported API of package `%s`, from its doc comments (the same text "+
		"that `go doc -all` and [pkg.go.dev](https://pkg.go.dev/"+importPath+") show).\n\n", name)
	r.printf("    import \"%s\"\n\n", pkg.ImportPath)
	r.text(pkg.Doc)

	r.values("Constants", pkg.Consts)
	r.values("Variables", pkg.Vars)
	if len(pkg.Funcs) > 0 {
		r.printf("## Functions\n\n")
		for _, f := range pkg.Funcs {
			r.fn(f, "###")
		}
	}
	if len(pkg.Types) > 0 {
		r.printf("## Types\n\n")
		for _, t := range pkg.Types {
			r.printf("### %s\n\n", t.Name)
			r.code(t.Decl)
			r.text(t.Doc)
			for _, v := range append(t.Consts, t.Vars...) {
				r.code(v.Decl)
				r.text(v.Doc)
			}
			for _, f := range t.Funcs {
				r.fn(f, "####")
			}
			for _, f := range t.Methods {
				r.fn(f, "####")
			}
		}
	}
	return bytes.TrimRight(r.b.Bytes(), "\n"), nil
}

type writer struct {
	b    bytes.Buffer
	fset *token.FileSet
	pkg  *doc.Package
}

// printf adds formatted text to the page.
func (r *writer) printf(f string, a ...any) { fmt.Fprintf(&r.b, f, a...) }

// code adds the Go source of the node n as a code block.
func (r *writer) code(n any) {
	var b bytes.Buffer
	cfg := printer.Config{Mode: printer.UseSpaces | printer.TabIndent, Tabwidth: 8}
	if err := cfg.Fprint(&b, r.fset, n); err != nil {
		panic(err)
	}
	r.printf("```go\n%s\n```\n\n", b.String())
}

// text is a doc comment as Markdown, its headings below the page's.
func (r *writer) text(s string) {
	if strings.TrimSpace(s) == "" {
		return
	}
	p := r.pkg.Printer()
	p.HeadingLevel = 4
	p.DocLinkURL = func(l *comment.DocLink) string {
		if l.ImportPath == "" || l.ImportPath == r.pkg.ImportPath {
			name := l.Name
			if l.Recv != "" {
				name = l.Recv + "." + l.Name
			}
			return "#" + strings.ToLower(strings.ReplaceAll(name, ".", ""))
		}
		return l.DefaultURL("https://pkg.go.dev")
	}
	r.b.Write(p.Markdown(r.pkg.Parser().Parse(s)))
	r.printf("\n")
}

// values adds a section of constants or variables.
func (r *writer) values(title string, vs []*doc.Value) {
	if len(vs) == 0 {
		return
	}
	r.printf("## %s\n\n", title)
	for _, v := range vs {
		r.code(v.Decl)
		r.text(v.Doc)
	}
}

// fn adds a function or a method, at the heading level.
func (r *writer) fn(f *doc.Func, level string) {
	name := f.Name
	if f.Recv != "" {
		name = strings.TrimPrefix(f.Recv, "*") + "." + f.Name
	}
	r.printf("%s %s\n\n", level, name)
	r.code(f.Decl)
	r.text(f.Doc)
}
