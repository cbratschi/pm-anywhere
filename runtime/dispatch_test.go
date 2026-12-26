package pm

import (
    "go/ast"
    "go/parser"
    "go/token"
    "os"
    "strconv"
    "strings"
    "testing"
)

// dispatchCases collects the API names handled by production dispatchers.
// String constants in the ordinal table, comments and tests do not count.
type dispatchCases map[string]bool

// record visits switch statements that select a handler by API name.
// Each explicit string label contributes one candidate dispatch target.
func (names dispatchCases) record(node ast.Node) bool {
    stmt, ok := node.(*ast.SwitchStmt)

    if !ok {
        return true
    }

    tag, ok := stmt.Tag.(*ast.Ident)

    if !ok || tag.Name != "api" {
        return true
    }

    for _, item := range stmt.Body.List {
        clause := item.(*ast.CaseClause)

        for _, value := range clause.List {
            literal, ok := value.(*ast.BasicLit)

            if !ok || literal.Kind != token.STRING {
                continue
            }

            name, err := strconv.Unquote(literal.Value)

            if err != nil {
                continue
            }

            names[name] = true
        }
    }

    return true
}

// TestOrdinalDispatch checks the static assessment without a guest binary.
// An explicit case is necessary but cannot prove the behavior of the handler.
func TestOrdinalDispatch(t *testing.T) {
    entries, err := os.ReadDir(".")

    if err != nil {
        t.Fatal(err)
    }

    positions := token.NewFileSet()
    names := make(dispatchCases)

    for _, entry := range entries {
        path := entry.Name()

        if entry.IsDir() || !strings.HasSuffix(path, ".go") ||
            strings.HasSuffix(path, "_test.go") || path == "audit.go" {
            continue
        }

        file, err := parser.ParseFile(positions, path, nil, parser.SkipObjectResolution)

        if err != nil {
            t.Fatal(err)
        }

        ast.Inspect(file, names.record)
    }

    for key, spec := range segmented {
        if !names[spec.name] || spec.call == nil || spec.bytes < 2 || ordinals[key] != "" {
            t.Errorf("invalid far dispatch for %s (%s)", key, spec.name)
        }
    }

    for key, name := range ordinals {
        if !names[name] {
            t.Errorf("%s maps to %s without a dispatch case", key, name)
        }
    }
}
