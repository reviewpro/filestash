package plugin

import (
	"go/parser"
	"go/token"
	"strconv"
	"strings"
	"testing"
)

// The web console plugin serves an operating-system shell under /admin/tty/ behind the admin
// password alone, so it must not be part of the build.
func TestBuildDoesNotIncludeTheWebConsolePlugin(t *testing.T) {
	f, err := parser.ParseFile(token.NewFileSet(), "index.go", nil, parser.ImportsOnly)
	if err != nil {
		t.Fatal(err)
	}
	for _, imp := range f.Imports {
		path, _ := strconv.Unquote(imp.Path.Value)
		if strings.HasSuffix(path, "/plg_handler_console") {
			t.Fatalf("index.go imports %s", path)
		}
	}
}
