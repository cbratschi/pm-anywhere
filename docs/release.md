# Release preparation

The first release is [PM Anywhere 1.0](releases/1.0.md). Its Git tag is `v1.0`.
See the [1.1 release notes](releases/1.1.md), [1.2 release notes](releases/1.2.md),
[1.3 release notes](releases/1.3.md) and [1.4 preview notes](releases/1.4.md)
for each version's scope and measurements.

Local builds and GitHub publication are separate steps. Neither building nor
packaging updates a remote. The public site and all desktop packages include
the same WebAssembly runtime and four prepared desktop applications.

## Local packages

Use a reviewed, clean Git checkout with Go 1.26, PowerShell, Python 3.14 or
later, and the tools in the [build instructions](../README.md#build-from-source).
The packager reads project sources from the current commit and adds the
selected Go dependencies from `go mod vendor`. Rebuild after source changes.

1. On Windows run `scripts/build.ps1` and `scripts/build-web.ps1`.
   The Windows executables, Unicorn and Tk live in
   `release/`. Use the default web build for the public desktop.
2. For Linux amd64, Linux arm64 and macOS arm64 (Apple silicon), compile
   `./cmd/pm`, `./cmd/pmweb` and `./cmd/vpc` with cgo enabled for the
   target. Use `-trimpath` and `-ldflags "-s -w"`. On Linux, pass
   `-ldflags "-s -w -extldflags=-s"` to strip debug paths from the external
   C linker as well. Place the resulting `pm`, `pmweb` and `vpc` under
   `release/hosts/<goos>-<goarch>/`. On the corresponding build host, run
   `cmake -DPM_TARGET=<goos>-<goarch> -P scripts/build-unicorn.cmake` with
   the same `CC`. Keep the resulting library and `unicorn-build.json` together
   with those three launchers. The [workflow](../.github/workflows/release.yml)
   uploads these five files per target to the packaging job.
3. Run `python scripts/package.py` from the project root. To prepare only
   the static site and both web archives after the web build, use `--web-only`
   in a separate clean build directory. The packager downloads and verifies
   two pinned source ZIPs once. They may also be supplied offline under
   `release/sources/` as `unicorn-2.1.4.zip` and `unicorn-js-2.1.4.zip`.
   Native packaging checks the CPU architecture, [engine source](../third_party/unicorn/native.json),
   [patch](../third_party/unicorn/2.1.4-native.patch), build recipe and binary
   against the per-host build record. It verifies the GUI archive hashes in
   [unix-runtime.json](../scripts/unix-runtime.json). For an offline rebuild,
   place those files under `release/sources/unix/` using their URL basenames.
   [The packager](../scripts/unix_runtime.py) reads zstd archives with Python
   3.14 and copies the selected libraries, scripts, notices and source list
   into `lib/pm-anywhere/`. No package manager runs on the target machine.
4. Check `release/packages/SHA256SUMS`. Extract each archive into an empty
   folder. Test the launchers with a personal copy of an LX application.
   Check that Bitmap Viewer opens automatically and the other three prepared
   programs launch from Start without private fonts or local downloads.
   Record the host architecture, OS version, runtime libraries and results.
   A successful cross-build alone does not establish interactive support.

The Windows x64 build links the [MSVC runtime statically](https://learn.microsoft.com/en-us/cpp/build/reference/md-mt-ld-use-run-time-library)
inside `unicorn.dll`. This keeps the emulator's nonlocal jumps in x64 code
under Windows on Arm. When Microsoft ships a relevant runtime security fix,
update the build tools and rebuild the DLL. The project maintainer should
retest the packaged compiler, guest startup and window transitions on x64
and under x64 emulation on Windows on Arm.

Each native archive uses the [package quick start](desktop-package.md) as
its root README. Check the launchers against the extracted directory.
The package includes both architecture diagrams and the two tracked sample
bitmaps. The [archive list](../scripts/bundled-apps.json) pins the original
eleven ZIPs in `apps/`. The packager checks the working files and their
committed copies, including the four ZIPs in the offline desktop. The complete
repository README and offline demo are in `web/source/pm-anywhere-source.zip`.

The public directory is `release/site/`. Serve it over HTTP with the Wasm
MIME type `application/wasm`. Keep `source/` and the license notices under
`vendor/` together with the site. Each native archive has the same sources
in `web/source/`. See [licenses](../README.md#distribution-and-licenses).
The unmodified engine sources and the project's build scripts describe
the local loader and CPU changes. Review notices and source completeness
before distribution.

Only the explicitly listed site assets are copied. The script rejects
unexpected files in the public directory. Never publish the working
`web/` folder, a developer's entire `release/` folder, or a local compiler
pack. Keep the original program ZIPs intact, including their documentation
and licenses. Only the shortcut icons for DOOM, PMView and SysBench belong
in Git and the distribution packages. Exclude their binaries, other
downloaded installers, disk images and private fonts.

The two web archives serve different launch methods. Use
`pm-anywhere-web.zip` on a web server. To test `pm-anywhere-offline.zip`,
extract it, disable networking, open `index.html` directly and switch
between both images. Launch File Browser, Editor+, Mixomat and VP IDE. Reload
the page and open `playground/index.html`. Run Afterglow,
edit the source, compile and open VP2. The original VP ZIP stays
unchanged. Include the VP and PMApp notices in `pascal/`.

### Signed Mac packages

The build target remains `darwin-arm64` for Go and the Unicorn build
record. The unsigned handoff is `pm-anywhere-macos-arm64.tar.gz`. Replace it
with `pm-anywhere-macos-arm64.dmg` before publishing. Keep the original
archive, its checksum and its engine record for comparison.

Use an Apple silicon Mac with Xcode command-line tools, Python 3.14,
`rsvg-convert` and the Python `dmgbuild` module. MacPorts provides
`librsvg` and `py314-dmgbuild`. Start with the matching checkout and a new
output folder. Supply the verified archive SHA-256, full Developer ID
Application identity, release version and positive internal build number.
The signing scripts never submit software.

```sh
out="$PWD/release/mac-signing"
app="$out/PM Anywhere.app"
image="$out/pm-anywhere-macos-arm64.dmg"

python3.14 -B scripts/macos.py release/packages/pm-anywhere-macos-arm64.tar.gz \
    --sha256 "$archive_sha256" --identity "$identity" \
    --version "$version" --build "$build" --output "$out"
ditto -c -k --keepParent "$app" "$out/app.zip"
```

[The app builder](../scripts/macos.py) verifies the input and signs the
five libraries, the web server, the compiler and finally the app. The
hardened runtime and library validation stay enabled. Only `pm` and `vpc`
receive the [JIT entitlement](https://developer.apple.com/documentation/bundleresources/entitlements/com.apple.security.cs.allow-jit).
The signed library hash goes into the copy of `unicorn-build.json` in
Resources before the outer signature seals it.

The upstream Unicorn 2.1.4 source archive also contains a compiled Mac
test, `tests/regress/x86_vex`. Apple checks nested ZIPs during notarization.
The app builder verifies the upstream archive and this one executable,
then packages every other member as `unicorn-2.1.4-source.zip`. It compares
every retained file with the original, including `x86_vex.c`. The original
build archive and the engine checksum requirements stay unchanged.

With approval to submit to Apple, use an existing Keychain profile.
For each submission wait for **Accepted**, review the log and stop if it
reports issues. Attach the app ticket before building the image so a
copied app can pass the check without a network connection.

```sh
xcrun notarytool submit "$out/app.zip" --keychain-profile "$profile" --wait
xcrun stapler staple "$app"
xcrun stapler validate "$app"

python3.14 -B scripts/macos_dmg.py "$app" --identity "$identity" --output "$out"
xcrun notarytool submit "$image" --keychain-profile "$profile" --wait
xcrun stapler staple "$image"
xcrun stapler validate "$image"
hdiutil verify "$image"
spctl --assess --type open --context context:primary-signature -vv "$image"
```

[The image builder](../scripts/macos_dmg.py) puts only the app and an
Applications shortcut in the visible Finder window. Check the read-only
image on a fresh mount. The background alias must refer only to that
volume. Inspect the Finder metadata for host paths before distribution.
Copy the app with `ditto` to a clean test directory and set `copy` to its
full path. Use no library overrides.

```sh
codesign --verify --deep --strict "$copy"
xcrun stapler validate "$copy"
spctl --assess --type execute -vv "$copy"
syspolicy_check distribution "$copy"

cd "$copy/Contents/Resources"
../MacOS/pm -font-info
sh examples/run.sh files -headless -audit
sh examples/run.sh controls -headless -audit
```

Both guests should reach `idle` with zero unmapped calls. Double-click
the copied app to verify Workplace startup. Recheck the signature and
regenerate `SHA256SUMS` using the stapled disk image. Keep the signing ZIP
and unsigned handoff out of published assets. Switch the README's Mac links
to the new image when it is available in the published release. Keep earlier
versioned filenames intact. See [Apple's notarization workflow](https://developer.apple.com/documentation/security/customizing-the-notarization-workflow).

### Repository demo

After a clean web build run `python -B scripts/demo.py`. This generates
[the standalone desktop](../demo/index.html) from an explicit file list
and the verified example archives. It ignores optional downloads, compiler
caches and personal fonts. Check the generated files with
`node scripts/test-offline.cjs demo --desktop` and
`node scripts/test-offline.cjs demo --pascal` in
a development environment with Playwright and Edge. Keep the generated
folder together. Do not hand-edit its copies of the web sources.

### Check the online desktop

Run `node scripts/test-offline.cjs --online` against the published desktop.
To test a local staging server, append its complete base URL with a trailing
slash. Each program starts in a fresh browser context. The checks exercise
the first visible bitmap, file navigation, editing, finding and replacing
text, raising a running Calc and reopening it, opening Editor+ dialogs with
Calc still running, exporting one or several files, changing mixer settings, benchmark results, image
operations, VP2 and all four Pascal examples. Compiler checks include a
second build using the cached units when persistent storage is available.

The default browser is Edge. Set `PM_BROWSER` to `firefox` or `webkit` for
another installed Playwright engine. Check that PMView launches
with one click and no file picker. Test the local file fallback separately
with the download blocked. Set `PM_TEST_APPS` to a comma-separated
list such as `editor,mixomat` to repeat individual failures. Remove that
filter for the final desktop check. The normal online pass runs selected
SysBench checks. Use the separate full benchmark procedure for timings.

## Private offline desktop

After preparing any optional local application archives,
run these commands from the checkout.

```powershell
.\scripts\build-web.ps1 -Demo
python -B scripts/offline.py
```

Extract `release/private/PM-Anywhere-Offline-Private.zip` and open
`index.html`. The installed demos and compiler are embedded in the data
file. Rebuild after changing any inputs. Keep the entire private directory
out of release uploads, including the extracted HTML and data files.

## Preparing the first public commit

Use a separate repository with a single root commit for the first public
snapshot. Keep the original development history private. Verify that the
snapshot and the reviewed source have the same Git tree, that the new
repository starts with only `main` and that the commit uses a GitHub noreply
address. Continue review with ordinary commits on `main`. After approval,
create the annotated `v1.0` tag on the reviewed commit with the same noreply
address. Check both the commit and tag metadata before publication.
Build from the tagged commit so the packaged source and the revision in each
native executable agree.

Review `git ls-files`, the commit metadata, original source headers,
screenshots, nested archives and the decoded offline payload. Run a local
secret scan on the public history and the unpacked files. The packaging
checks catch common build paths and private guest inputs. They cannot
identify every kind of personal information or replace a visual review.
Preserve the author credits and the original third-party notices.

Upload only the seven archives in `SHA256SUMS` and the checksum file.
The repository demo and GitHub Pages both use the public desktop. The
shortcut icons for DOOM, PMView and SysBench identify on-demand downloads.

## Manual GitHub operations

Publish the source and deploy Pages for review first. Publish the `v1.0`
tag separately after the source and live desktop have been approved.
The [release workflow](../.github/workflows/release.yml) runs only on manual
dispatch. A branch run produces package artifacts for testing. A run on
`v1.0` prepares **PM Anywhere 1.0** as a standard GitHub release with the
[1.0 release notes](releases/1.0.md). The [GitHub CLI draft option](https://cli.github.com/manual/gh_release_create)
keeps the release unpublished until the maintainer reviews and publishes it.
Check the seven archives against the checksum file from that same build.
For later versions the workflow uses `docs/releases/<version>.md` when present
and falls back to generated notes. Store release artwork beside the notes.
Start the image line with `<img src="./` so the draft workflow can point it
to the same file at the release commit. The repository copy stays relative.

For a branch build, select `windows_ui` to exercise the native Windows
desktop. This step extracts the Windows archive and uses its compiler,
Tk and Unicorn to test PM Controls and the bundled programs. It fetches
the checksum-verified PMView and SysBench inputs on the temporary runner
after the package upload. The [window test](verification.md#pm-controls-on-macos-and-webassembly)
checks menus, dialogs, scrolling and resizing. Review the result of this
step even when the package artifact is already available.

Select GitHub Actions as the Pages source before manually running the
[Pages workflow](../.github/workflows/pages.yml). It builds a clean
`release/site/` and deploys only that directory. Use the URL reported by
the deployment job and check both the desktop and the relative
`playground/` URL. The public build accepts user-supplied programs.
The private loopback endpoints are unavailable on a static host.

Only the Pages deployment adds `downloads/pmvos2e_323.exe` after packaging.
Use the complete, unmodified English PMView Pro 3.23 installer from
[Hobbes](https://hobbes.os2voice.org/sw/graphics/viewer/old/pmvos2e_323.exe).
Verify the [SHA-256 digest](runtime.md#pmview-pro) before deployment.
Keep the installer out of Git and all package archives. The
[publisher’s license](https://pmview.com/help/pmview/license_agreement.html)
covers the 31-day trial.
