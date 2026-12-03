package main

import (
	"go/ast"
	"go/constant"
	"go/importer"
	"go/parser"
	"go/token"
	"go/types"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"testing"

	"github.com/ibmdb/go_ibm_db/internal/clidriver"
)

var defineRe = regexp.MustCompile(`(?m)^\s*#\s*define\s+(SQL_\w+)\s+(.+?)\s*$`)

// headerValue evaluates a plain numeric #define, following references to other
// defines. ok is false for anything more complex.
func headerValue(defs map[string]string, expr string, depth int) (int64, bool) {
	if i := strings.Index(expr, "/*"); i >= 0 {
		expr = expr[:i]
	}
	if i := strings.Index(expr, "//"); i >= 0 {
		expr = expr[:i]
	}
	expr = strings.TrimSpace(expr)
	for strings.HasPrefix(expr, "(") && strings.HasSuffix(expr, ")") {
		expr = strings.TrimSpace(expr[1 : len(expr)-1])
	}
	expr = strings.TrimRight(expr, "uUlL")
	if v, err := strconv.ParseInt(expr, 0, 64); err == nil {
		return v, true
	}
	if ref, ok := defs[expr]; ok && depth < 5 {
		return headerValue(defs, ref, depth+1)
	}
	return 0, false
}

// TestConstantsMatchHeader compares the hand-maintained constants in
// api_purego.go with the sqlcli1.h shipped in a CLI driver.
func TestConstantsMatchHeader(t *testing.T) {
	var dirs []string
	if h := clidriver.ConfiguredHome(); h != "" {
		dirs = append(dirs, h)
	}
	if d, err := clidriver.DefaultDir(); err == nil {
		dirs = append(dirs, d)
	}
	var header []byte
	for _, d := range dirs {
		files, _ := filepath.Glob(filepath.Join(d, "include", "sql*.h"))
		for _, name := range files {
			if b, err := os.ReadFile(name); err == nil {
				header = append(append(header, b...), '\n')
			}
		}
		if header != nil {
			break
		}
	}
	if header == nil {
		t.Skip("no CLI headers found; set IBM_DB_HOME to a CLI driver directory")
	}
	defs := map[string]string{}
	for _, m := range defineRe.FindAllStringSubmatch(string(header), -1) {
		defs[m[1]] = m[2]
	}

	fset := token.NewFileSet()
	f, err := parser.ParseFile(fset, filepath.Join("..", "api", "api_purego.go"), nil, 0)
	if err != nil {
		t.Fatal(err)
	}
	// Imports cannot be resolved here; only constant values are needed.
	conf := types.Config{Importer: importer.Default(), Error: func(error) {}}
	pkg, _ := conf.Check("api", fset, []*ast.File{f}, nil)

	checked := 0
	for _, name := range pkg.Scope().Names() {
		c, ok := pkg.Scope().Lookup(name).(*types.Const)
		if !ok || !strings.HasPrefix(name, "SQL_") {
			continue
		}
		want, ok := headerValue(defs, defs[name], 0)
		if _, defined := defs[name]; !defined || !ok {
			continue
		}
		got, exact := constant.Int64Val(constant.ToInt(c.Val()))
		if !exact {
			continue
		}
		checked++
		if got != want {
			t.Errorf("%s = %d, but the header defines %d", name, got, want)
		}
	}
	if checked < 20 {
		t.Fatalf("only %d constants could be compared; the header parser needs attention", checked)
	}
}
