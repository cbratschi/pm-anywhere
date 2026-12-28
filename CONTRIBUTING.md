# Contributing to PM Anywhere

Contributions are welcome when they follow the [project rules](AGENTS.md).
Read the [architecture notes](docs/runtime.md) and [compatibility table](docs/compatibility.md)
before changing the runtime. Browser contributions also follow the
[web rules](web/AGENTS.md). Follow the [no magic numbers rule](AGENTS.md#no-magic-numbers)
for code and tests. Name and document guest constants, units and limits.

## Bug reports

Use the issue form only for a failure of a verified feature in a
[listed compatible program](docs/compatibility.md#bug-report-scope).
Please do not open issues for unlisted software, known limitations or
unimplemented APIs.

## Help shape WarpSans

I’m looking for a type designer to help create a vector version of WarpSans
that feels like the original OS/2 screen font. The first version needs work
on curves, stroke weight and spacing, especially in small menu labels.
You can also help by improving just one character.

Start with a word you see often. Is the `C` in “Cancel” open enough?
Does its curve match the `O` in “Open”? How does the `a` sit next to its
neighbors in “Save as”? Compare regular and bold at 100% and 150% in
the native window and the local browser desktop. If you don’t write Go,
a sketch and a few words about what you would change are welcome.

For a code change, start with the [letter shapes](internal/pmfont/warp_letters.go)
and the [shared pen](internal/pmfont/warp_pen.go). Keep the original
character advances and baseline so the text still fits OS/2 controls.
Run `go test ./internal/pmfont`. To check the four original screen fonts,
set `PMANYWHERE_TEST_FONT` to the path of your
[private WarpSans cache](docs/guide.md#optional-original-warpsans).
Submit your own design or code in a focused pull request. Keep IBM font
files, extracted glyphs and the cache on your machine.

## Bringing your own program to PM Anywhere

Contributors are welcome to get their own OS/2 programs running and submit
a pull request directly. No issue is required.

1. Describe the original application's version, the action that fails and
   what an OS/2 user should see. Include the host, theme, language, display
   scale and a minimal reproduction. Remove private filenames and data.
2. Implement the shared API or resource behavior behind the failure. Keep
   application-specific workarounds out of the UI. Preserve the sandbox.
3. Add a regression test. Make proprietary fixtures optional and document
   how a tester can supply a licensed copy locally.
4. Run the relevant checks in [Development](README.md#development).
   Report the commands, results, skipped checks and remaining gaps. For
   rendering changes compare native and browser output at two display scales.
5. Submit a focused change with its documentation and explain any new
   dependencies. Keep generated builds and third-party guest binaries out
   of Git. Contributions to the project source use the [MIT license](LICENSE).
