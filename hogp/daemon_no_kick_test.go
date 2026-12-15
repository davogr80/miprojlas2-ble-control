package main

import (
	"go/ast"
	"go/parser"
	"go/token"
	"testing"
)

// db61a40: a forced disconnect broke the Android bond. Keep the experimental
// helper out of the supervisor, even if a future change takes a method value.
func TestMonitorDoesNotKick(t *testing.T) {
	fs := token.NewFileSet()
	f, err := parser.ParseFile(fs, "daemon_monitor.go", nil, 0)
	if err != nil {
		t.Fatal(err)
	}
	ast.Inspect(f, func(n ast.Node) bool {
		if id, ok := n.(*ast.Ident); ok && id.Name == "maybeKickUnsubscribed" {
			t.Errorf("%s: forced disconnect risks Android bond", fs.Position(id.Pos()))
		}
		return true
	})
}
