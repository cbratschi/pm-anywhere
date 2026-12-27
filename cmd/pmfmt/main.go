// Command pmfmt applies PM Anywhere's indentation and spacing to gofmt output.
// Without -w it lists files that need formatting and exits with a nonzero status.
package main

import (
    "bytes"
    "flag"
    "fmt"
    "go/ast"
    "go/format"
    "go/parser"
    "go/token"
    "os"
    "os/exec"
    "path/filepath"
    "slices"
    "strings"
)

// indent is one level of Go indentation in PM Anywhere.
const indent = "    "

// main checks the requested files or formats them in place when -w is set.
func main() {
    write := flag.Bool("w", false, "write changes to the source files")

    flag.Parse()

    paths := flag.Args()

    if len(paths) == 0 {
        files, err := projectFiles()
        if err != nil {
            fmt.Fprintln(os.Stderr, err)
            os.Exit(1)
        }

        paths = files
    }

    failed := false

    for _, path := range paths {
        changed, err := formatFile(path, *write)
        if err != nil {
            fmt.Fprintf(os.Stderr, "%s: %v\n", path, err)

            failed = true

            continue
        }

        if changed && !*write {
            fmt.Println(path)

            failed = true
        }
    }

    if failed {
        os.Exit(1)
    }
}

// projectFiles includes tracked and new Go files without walking ignored build trees.
// It returns an error if Git cannot enumerate the current checkout.
func projectFiles() ([]string, error) {
    data, err := exec.Command(
        "git",
        "ls-files",
        "-z",
        "--cached",
        "--others",
        "--exclude-standard",
        "--",
        "*.go",
    ).Output()
    if err != nil {
        return nil, fmt.Errorf("list Go files with Git: %w", err)
    }

    return strings.FieldsFunc(string(data), func(r rune) bool { return r == 0 }), nil
}

// formatFile reports whether path needs formatting and writes the result only
// when requested. It skips third-party code, generated files and symbolic links.
func formatFile(path string, write bool) (bool, error) {
    name := "/" + filepath.ToSlash(filepath.Clean(path))

    if filepath.Ext(path) != ".go" ||
        strings.Contains(name, "/vendor/") ||
        strings.Contains(name, "/third_party/") {
        return false, nil
    }

    info, err := os.Lstat(path)
    if err != nil {
        if os.IsNotExist(err) {
            return false, nil
        }

        return false, err
    }

    if !info.Mode().IsRegular() {
        return false, nil
    }

    original, err := os.ReadFile(path)
    if err != nil {
        return false, err
    }

    result, err := layout(original)
    if err != nil {
        return false, err
    }

    if bytes.Equal(original, result) {
        return false, nil
    }

    if write {
        if err := os.WriteFile(path, result, info.Mode().Perm()); err != nil {
            return false, err
        }
    }

    return true, nil
}

// isConstant reports whether stmt declares one or more local constants.
func isConstant(stmt ast.Stmt) bool {
    decl, ok := stmt.(*ast.DeclStmt)

    if !ok {
        return false
    }

    group, ok := decl.Decl.(*ast.GenDecl)

    return ok && group.Tok == token.CONST
}

// guardedCall returns the assignment when the next statement checks its
// error directly. Compound conditions introduce a separate verification step.
func guardedCall(before, after ast.Stmt) *ast.AssignStmt {
    assignment, ok := before.(*ast.AssignStmt)

    if !ok || len(assignment.Rhs) != 1 {
        return nil
    }

    if _, ok := assignment.Rhs[0].(*ast.CallExpr); !ok {
        return nil
    }

    guard, ok := after.(*ast.IfStmt)

    if !ok || guard.Init != nil {
        return nil
    }

    condition, ok := guard.Cond.(*ast.BinaryExpr)

    if !ok || condition.Op != token.NEQ {
        return nil
    }

    result, named := assignment.Lhs[len(assignment.Lhs) - 1].(*ast.Ident)
    checked, left := condition.X.(*ast.Ident)
    other, right := condition.Y.(*ast.Ident)

    if !named || !left || !right || result.Name != checked.Name || other.Name != "nil" {
        return nil
    }

    //a nil pointer check after a constructor still starts a separate step
    if result.Name == "err" || result.Name == "e" || strings.HasSuffix(result.Name, "Err") {
        return assignment
    }

    return nil
}

// releasesResult reports whether a deferred call uses a resource or cleanup
// function returned by an acquisition. Other defers start a new step.
func releasesResult(results []ast.Expr, next ast.Stmt) bool {
    cleanup, ok := next.(*ast.DeferStmt)

    if !ok {
        return false
    }

    for _, result := range results {
        name, ok := result.(*ast.Ident)

        if !ok || name.Name == "_" {
            continue
        }

        for node := range ast.Preorder(cleanup.Call) {
            if id, ok := node.(*ast.Ident); ok && id.Name == name.Name {
                return true
            }
        }
    }

    return false
}

// acquisitionStep groups an immediate error guard or matching cleanup with
// the resource assignment. A direct cleanup can follow an infallible call.
func acquisitionStep(statements []ast.Stmt, index int) bool {
    before, after := statements[index - 1], statements[index]

    if guardedCall(before, after) != nil {
        return true
    }

    if _, ok := after.(*ast.DeferStmt); !ok {
        return false
    }

    if call, ok := before.(*ast.AssignStmt); ok && len(call.Rhs) == 1 {
        if _, invoked := call.Rhs[0].(*ast.CallExpr); invoked {
            return releasesResult(call.Lhs, after)
        }
    }

    if index > 1 {
        if call := guardedCall(statements[index - 2], before); call != nil {
            return releasesResult(call.Lhs[:len(call.Lhs) - 1], after)
        }
    }

    return false
}

// separateSteps separates completed control flow, groups of related
// assignments and local declarations, and independent cleanup steps.
func separateSteps(before, after ast.Stmt) bool {
    switch before.(type) {
        case *ast.IfStmt, *ast.ForStmt, *ast.RangeStmt, *ast.SwitchStmt,
            *ast.TypeSwitchStmt, *ast.SelectStmt, *ast.BlockStmt:
            return true
    }

    _, local := before.(*ast.DeclStmt)
    _, nextLocal := after.(*ast.DeclStmt)
    _, assigned := before.(*ast.AssignStmt)
    _, nextAssigned := after.(*ast.AssignStmt)
    _, deferring := before.(*ast.DeferStmt)
    _, cleanup := after.(*ast.DeferStmt)

    return local != nextLocal ||
        assigned != nextAssigned ||
        deferring != cleanup ||
        isConstant(before) != isConstant(after)
}

// markBreaks records blank lines between steps and between adjacent clauses.
// The break precedes comments that introduce the next step or clause.
func markBreaks(
    files *token.FileSet,
    statements []ast.Stmt,
    lines []string,
    breaks []bool,
    edge []bool,
) {
    for i := 1; i < len(statements); i++ {
        before, after := statements[i - 1], statements[i]

        //the one-based end line indexes the next line in the zero-based slice
        next := files.PositionFor(before.End(), false).Line
        start := files.PositionFor(after.Pos(), false)

        if next >= start.Line {
            continue
        }

        if acquisitionStep(statements, i) {
            if next == start.Line - 2 && lines[next] == "" {
                edge[next] = true
            }

            continue
        }

        if lines[next] == "" {
            continue
        }

        switch after.(type) {
            case *ast.CaseClause, *ast.CommClause:
                //an indented comment can be the only content of the preceding case
                bodyIndent := strings.Repeat("\t", start.Column)

                for next < start.Line - 1 && strings.HasPrefix(lines[next], bodyIndent) {
                    next++
                }

            default:
                if !separateSteps(before, after) {
                    continue
                }
        }

        breaks[next] = true
    }
}

// spaceBinaryOperators inserts missing spaces at the binary operator tokens
// that gofmt leaves compact. Physical byte offsets keep line directives, UTF-8,
// comments and string contents intact. Unary expressions have no such token.
func spaceBinaryOperators(source []byte, files *token.FileSet, file *ast.File) []byte {
    var gaps []int

    for node := range ast.Preorder(file) {
        expr, ok := node.(*ast.BinaryExpr)

        if !ok {
            continue
        }

        start := files.PositionFor(expr.OpPos, false).Offset
        end := start + len(expr.Op.String())

        if source[start - 1] > ' ' {
            gaps = append(gaps, start)
        }

        if source[end] > ' ' {
            gaps = append(gaps, end)
        }
    }

    if len(gaps) == 0 {
        return source
    }

    //the syntax tree visits enclosing expressions before their operands
    slices.Sort(gaps)

    spaced := make([]byte, 0, len(source) + len(gaps))
    previous := 0

    for _, gap := range gaps {
        spaced = append(spaced, source[previous:gap]...)
        spaced = append(spaced, ' ')
        previous = gap
    }

    return append(spaced, source[previous:]...)
}

// layout applies binary operator spacing, statement spacing and switch
// indentation to gofmt output.
// It preserves literal data and returns a parse error for invalid Go input.
func layout(source []byte) ([]byte, error) {
    formatted, err := format.Source(source)
    if err != nil {
        return nil, err
    }

    files := token.NewFileSet()
    file, err := parser.ParseFile(
        files,
        "",
        formatted,
        parser.ParseComments | parser.SkipObjectResolution,
    )
    if err != nil {
        return nil, err
    }

    if ast.IsGenerated(file) {
        return source, nil
    }

    spaced := spaceBinaryOperators(formatted, files, file)
    lines := strings.Split(string(spaced), "\n")
    depth := make([]int, len(lines))
    literal := make([]bool, len(lines))
    breaks := make([]bool, len(lines))
    edge := make([]bool, len(lines))

    for node := range ast.Preorder(file) {
        var body *ast.BlockStmt

        switch n := node.(type) {
            case *ast.BlockStmt:
                first := files.PositionFor(n.Lbrace, false).Line
                last := files.PositionFor(n.Rbrace, false).Line - 2

                if first <= last {
                    edge[first], edge[last] = true, true
                }

                markBreaks(files, n.List, lines, breaks, edge)

                continue

            case *ast.CaseClause:
                markBreaks(files, n.Body, lines, breaks, edge)

                continue

            case *ast.CommClause:
                markBreaks(files, n.Body, lines, breaks, edge)

                continue

            case *ast.SwitchStmt:
                body = n.Body

            case *ast.TypeSwitchStmt:
                body = n.Body

            case *ast.BasicLit:
                if n.Kind == token.STRING && strings.HasPrefix(n.Value, "`") {
                    start := files.PositionFor(n.Pos(), false).Line
                    end := files.PositionFor(n.End(), false).Line

                    for i := start; i < end; i++ {
                        literal[i] = true
                    }
                }

                continue

            default:
                continue
        }

        start := files.PositionFor(body.Lbrace, false).Line
        end := files.PositionFor(body.Rbrace, false).Line

        for i := start; i < end - 1; i++ {
            depth[i]++
        }
    }

    output := make([]string, 0, len(lines))

    for i, line := range lines {
        if literal[i] {
            output = append(output, line)

            continue
        }

        if line == "" {
            if !edge[i] {
                output = append(output, line)
            }

            continue
        }

        if breaks[i] {
            output = append(output, "")
        }

        content := strings.TrimLeft(line, "\t")
        levels := len(line) - len(content) + depth[i]
        output = append(output, strings.Repeat(indent, levels) + content)
    }

    return []byte(strings.Join(output, "\n")), nil
}
