# Working on PM Anywhere

Read the project overview, relevant package tests and [runtime guide](docs/runtime.md).
Keep application behavior in the original LX guest. Implement missing APIs and
resource handling in the shared runtime. Host-only commands belong in the
system menu. Check both native and web adapters when changing presentation
or input. Keep guest files and modules inside the virtual drive.

Use US English for source and project documentation. Group commands logically
in PowerShell and CMD scripts, with blank lines between steps. Keep Windows
launchers in examples and local executables in release. Preserve CMD CRLF.
Preserve original programs byte for byte. Only the unmodified guest archives
in `scripts/bundled-apps.json`, the complete VP distribution and the checked-in
Pascal sample belong in public packages. The Pages workflow may stage the
complete, checksum-verified English PMView Pro 3.23 trial installer only
after packaging, for on-demand launches. Keep it out of Git and all packages.
Keep other guest binaries, personal fonts, disk images, downloaded trials
and prepared compiler packs private.

Native macOS builds target Apple silicon (darwin/arm64) only. Preserve
historical Intel release records; do not add new darwin/amd64 packages.
Windows, Linux and WebAssembly targets are unchanged.

Use Go 1.26 or newer. Run `go run ./cmd/pmfmt`, `go test ./...`, `go vet ./...`
and `npm run check:web` as applicable. Document optional test fixtures that
were unavailable. A public web package uses an explicit file list. Never
upload the working web directory or publish as a side effect of building.

## No magic numbers

Apply this rule to new and changed hand-written code, including tests.

- Give every number that carries domain meaning a descriptive name. This
  includes return codes, flags, masks, shifts, IDs, structure sizes, byte
  offsets, limits, dimensions, timeouts, rates, conversion factors and
  sentinel values. Apply the same rule to numeric case labels and to zero,
  one or minus one when they represent a special value.
- Reuse an existing constant for the same concept. Keep distinct meanings
  separate even when the values happen to match. Prefer typed constants,
  enums, standard library definitions and derived expressions. Define a
  constant in the narrowest useful scope and group related values.
- Document the meaning, units, origin or external identifier, and any
  compatibility constraint. Explain why a chosen limit or delay is needed.
  Avoid names that only spell out the number or its storage type.
- Keep self-explanatory arithmetic, loop and positional indexes literal.
  Keep exact data in fixtures and numeric definitions in a documented
  format or protocol catalog. Explain any non-obvious test input or
  expected result. Keep independent expected values independent.
- During review, inspect changed code for unexplained numeric literals,
  including hexadecimal and negative values. Verify that named replacements
  preserve widths, signs, units, rounding and boundary behavior.

For OS/2 APIs, use the published symbol and guest width where known.
Keep module ordinals together with the exported name and callable in the
registry. Use the named handler for an internal call. Document packed
fields and decode raw arguments at the ABI boundary. Never use host
pointer sizes to infer an OS/2 structure layout.

## Go formatting and review

Apply these rules to new and changed hand-written Go code, including tests.
Read the applicable project instructions and nearby hand-written examples first.
Keep changes scoped to the task. Preserve behavior, unrelated edits and Git staging.
Use native Go formatting as the baseline. The four-space indentation, switch
layout and binary operator spacing below take precedence over gofmt.

### Layout

- Use four spaces per indentation level. Never use tabs. Indent `case` and
  `default` four spaces inside `switch`, and indent their statements another
  four spaces. Leave exactly one blank line between consecutive clauses,
  including before `default`. Keep the first clause directly below the opening
  brace. Apply this to nested switches and type switches too.
  Run `gofmt` before applying this indentation. Preserve literal data.
  Keep LF line endings and one final newline. Remove trailing whitespace.
  Follow the project's configured formatter and import groups. By default,
  separate standard library imports from other imports with a blank line.
  Preserve intentional side-effect imports.
- Group related declarations and assignments together. Leave one blank line
  between each group and surrounding calls, control flow or returns. Keep
  attached comments with the group. Avoid blank lines just inside braces.
  Never start a function or method body with a blank line, including function
  literals. Put the first statement or comment directly below the opening brace.
  Leave a blank line between a completed guard or control-flow block and the
  next independent step, including any comment that introduces that step.
- Separate a group of local constants from neighboring statements with one
  blank line. Keep consecutive constants together.
- Separate groups of calls, guards and deferred cleanup with one blank line.
  This also applies when a declaration calls a function. Leave a blank line
  before a separate `if err != nil` and another after the guard before
  `defer`. Keep consecutive related calls or defers together. In tests,
  separate setup, execution and verification where distinct.
- Use one statement per line and expand control-flow bodies onto separate
  lines. Short initializers in `if`, `switch` and `for` are fine. Keep a clear
  `switch` for discrete cases. Use named functions for substantial callbacks
  and named types for complex inputs. Simple predicates can stay inline.
- Leave a space on both sides of a binary operator, including in arguments,
  assignments, indexes and nested expressions. Write `pos[0] - origin[0]`,
  `items[i + 1]` and `offset + row * stride`. Keep unary operators attached
  to their operand, as in `-delta`, `*ptr` and `&value`. Preserve comments,
  literal data and line breaks. Apply this spacing after the native formatter.
- Wrap for readability. Avoid arbitrary column limits. Break long conditions
  at logical boundaries with `&&` or `||` at the end of the preceding line.
  When wrapping chained calls, leave the dot on the preceding line.
  Keep short calls compact. For long calls, signatures and assertions, put
  each substantial argument or parameter on its own line, use a trailing
  comma and start the next line with the closing parenthesis.
- In multiline struct and map literals, use one field or entry per line.
  Separate logical groups with one blank line. For slices of similar structs,
  prefer compact boundaries when readable and accepted by the project formatter.

```go
cases := []testCase{{
    name:  "empty",
    input: "",
    want:  0,
}, {
    name:  "two labels",
    input: "red\nblue",
    want:  2,
}}
```

### Names, comments and documentation

- Use Go initialisms in new names, such as `userID`, `URL` and `HTTPClient`.
  Preserve existing APIs, external names, struct tags and serialized keys.
- Write US English. Document every new or materially changed package-level
  declaration and method, including unexported ones. A related group of
  constants or variables may share a comment. Document non-obvious fields,
  units and defaults.
- Put Go doc comments directly above their declarations. Start with the
  declared name and a complete sentence. Describe inputs, results, errors
  and relevant side effects in prose. Separate paragraphs with a bare `//`.
  Use `// Package name ...` for package documentation. Omit JSDoc tags.
- For short implementation notes inside functions, use `//lowercase note`
  without a final period where project tooling permits. Explain why a step
  is needed. Preserve proper names, identifiers, directives and build tags.
- Preserve existing comments, disabled diagnostics, notices, attribution
  and dates. Move them with the code they explain. Follow the project's
  header policy. Never invent authorship or import another project's license.
  Use `FIXME` for defects and `TODO` for follow-up work. Review existing
  markers and resolve only those addressed by the task.

### Example of grouping and wrapping

```go
// readLabels reads labels from path in file order and returns any read error.
// It trims whitespace and skips blank lines and comments.
func readLabels(path string) ([]string, error) {
    data, err := os.ReadFile(path)

    if err != nil {
        return nil, err
    }

    lines := strings.Split(string(data), "\n")
    labels := make([]string, 0, len(lines))

    for _, line := range lines {
        label := strings.TrimSpace(line)

        //older files use both comment prefixes
        if label == "" ||
            strings.HasPrefix(label, "#") ||
            strings.HasPrefix(label, "//") {
            continue
        }

        labels = append(labels, label)
    }

    return labels, nil
}
```

### Before handover

1. Inspect `gofmt -d` on explicit changed Go paths, including new files.
   Expect differences in indentation and binary operator spacing. Verify that
   applying the project layout to gofmt output reproduces the final files.
   Correct other task-owned differences and recheck. Preserve unrelated formatting.
   Leave vendor and generated output untouched. Fix generated formatting
   in the owning generator when in scope.
2. Run the project's applicable style checks and affected tests. In Git,
   run `git diff --check` and `git diff --cached --check` on task paths.
   Inspect new files in full and verify final newlines separately.
3. For code changes, run a dedicated formatting subagent and wait for its
   review of these rules, the final staged and unstaged diffs, new files
   and surrounding code. Check grouping, wrapping, comments and headers by
   hand even when `gofmt` passes. Resolve findings and repeat the review after
   any further code changes. Report checks performed and concrete blockers.
   If the review cannot run or finish, mark it outstanding.

## JavaScript and TypeScript formatting and review

Apply the Go layout rules above to hand-written JavaScript and TypeScript,
including tests, using the project's JS/TS formatter and syntax. Use four
spaces per level, never tabs. Indent switch labels one level inside the
switch and statements one further level. Leave exactly one blank line
between clauses, with none before the first. Expand control-flow bodies
onto separate lines. Keep related declarations and assignments together,
separate local constants from other steps, and leave a blank line between
guards, independent steps and returns. Keep attached comments with the
following step. Never start a function body with a blank line.
Preserve literal data and behavior. Use LF and one final newline.
Use the project's JS/TS format checks and tests in place of Go tools for
these files. Include them in the dedicated formatting review.

Use single quotes for JavaScript and TypeScript. Document functions, classes
and nontrivial callbacks with JSDoc. Run `npm run format:web` before checking
the result. Keep the browser entry points directly executable.
