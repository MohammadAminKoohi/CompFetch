// Extract declarations with the Go parser, without loading module dependencies.
// Build with GO111MODULE=off go build -o /tmp/guide-symbols source_symbols.go.
package main

import (
	"encoding/json"
	"fmt"
	"go/ast"
	"go/parser"
	"go/token"
	"os"
	"path/filepath"
	"strings"
)

type symbol struct {
	Name string `json:"name"`
	Doc  string `json:"doc"`
	Line int    `json:"line"`
}

type source struct {
	Path      string   `json:"path"`
	Package   string   `json:"package"`
	Doc       string   `json:"doc"`
	Generated bool     `json:"generated"`
	Types     []symbol `json:"types"`
	Funcs     []symbol `json:"funcs"`
}

func comment(c *ast.CommentGroup) string {
	if c == nil {
		return ""
	}
	return strings.Join(strings.Fields(c.Text()), " ")
}

// Avoid ast.IsGenerated, which was introduced after the modules' Go 1.20 minimum.
func generated(f *ast.File) bool {
	for _, group := range f.Comments {
		if group.Pos() > f.Package {
			break
		}
		for _, c := range group.List {
			if strings.HasPrefix(c.Text, "// Code generated ") &&
				strings.HasSuffix(c.Text, " DO NOT EDIT.") {
				return true
			}
		}
	}
	return false
}

func main() {
	if len(os.Args) != 2 {
		fmt.Fprintln(os.Stderr, "usage: guide-symbols SOURCE_ROOT")
		os.Exit(2)
	}
	root := os.Args[1]
	var files []source
	err := filepath.WalkDir(root, func(path string, entry os.DirEntry, walkErr error) error {
		if walkErr != nil {
			return walkErr
		}
		if entry.IsDir() {
			if entry.Name() == ".git" || entry.Name() == "node_modules" {
				return filepath.SkipDir
			}
			return nil
		}
		if !strings.HasSuffix(path, ".go") {
			return nil
		}
		fset := token.NewFileSet()
		f, parseErr := parser.ParseFile(fset, path, nil, parser.ParseComments)
		if parseErr != nil {
			return parseErr
		}
		rel, relErr := filepath.Rel(root, path)
		if relErr != nil {
			return relErr
		}
		s := source{Path: filepath.ToSlash(rel), Package: f.Name.Name,
			Doc: comment(f.Doc), Generated: generated(f)}
		for _, decl := range f.Decls {
			switch d := decl.(type) {
			case *ast.FuncDecl:
				s.Funcs = append(s.Funcs, symbol{d.Name.Name, comment(d.Doc), fset.Position(d.Pos()).Line})
			case *ast.GenDecl:
				for _, spec := range d.Specs {
					if t, ok := spec.(*ast.TypeSpec); ok {
						doc := comment(t.Doc)
						if doc == "" {
							doc = comment(d.Doc)
						}
						s.Types = append(s.Types, symbol{t.Name.Name, doc, fset.Position(t.Pos()).Line})
					}
				}
			}
		}
		files = append(files, s)
		return nil
	})
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
	if err := json.NewEncoder(os.Stdout).Encode(files); err != nil {
		panic(err)
	}
}
