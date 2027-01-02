# Run Lynx and Links with a shared EMX runtime

These examples run the original OS/2 text browsers in the native VIO window.
They need the development build of `release/pm` and the private files below.
These two launchers grant the guest public IPv4 access for one process and
open [CERN's first website](http://info.cern.ch/) by default. Other guests
still need explicit authorization. Run either example from the project root.

```sh
sh examples/run.sh lynx
sh examples/run.sh links
sh examples/run.sh links -dump http://info.cern.ch/
```

Use `-offline` for the local start page without a network transport. A web
URL and `-offline` together are an error. The older `-internet` flag is still
accepted. The choice applies to the whole session, including links you
follow. Use `-dump` for plain text in the calling terminal.

```sh
sh examples/run.sh lynx -offline
sh examples/run.sh links -offline
sh examples/run.sh lynx -offline -dump file:///C:/KEYS.HTM
```

Press Enter to follow a link. In Links, press Enter once first to dismiss
the welcome message. Use Left in Lynx or Backspace in Links to go back.
Press Q and confirm to quit.

## HTTP and HTTPS

Use these historical browsers for public test pages only. Keep passwords
and personal data out of the session. HTTP is unencrypted. HTTPS is handled
inside the guest using its own libraries. PM Anywhere does not terminate
TLS, change an HTTPS URL to HTTP or supply a host trust store. See the
[network policy and limits](runtime.md#outgoing-tcpip).

- Lynx 2.8.9dev.9-pl2 from May 2016 loaded `https://example.org/` and
  `https://badssl.com/` on macOS. Both interactive and dump mode displayed
  the expired and self-signed certificate examples from
  [badssl.com](https://badssl.com/) without a warning. A wrong hostname
  produced a prompt in the terminal and failed in dump mode.
- Links 2.20 from August 2019 opened HTTP pages. HTTPS stopped during a
  processor counter query on a multiprocessor guest. A diagnostic run on
  one virtual CPU reported an SSL error. [Links 2.30 for OS/2](https://links.twibright.com/download/binaries/os2/)
  from July 2024 also reported an SSL error on a valid site. Its executable
  still embeds OpenSSL 1.0.2u from December 2019. The launcher asks Links
  to reject invalid certificates. Neither build demonstrated working HTTPS.

Repeat these checks on OS/2 or eCS with the same binaries. Compare the
number of CPUUTIL records requested by Links on one and multiple CPUs,
the certificate paths opened, the first socket write and any warnings
before the browser displays a page. Do not enter data or accept warnings.

## Private files

Copy these members unchanged from your own archives. Paths in the last column
start at the checkout's ignored `release/guest/` directory. The guest files
are absent from source control and release packages. Keep the terminfo
directory limited to the files intended for the guest. Lynx receives a
read-only snapshot as drive T.

| Tested OS/2 archive | Archive member | Local path under `release/guest/` |
| --- | --- | --- |
| EMX 0.9d Fix 4, `emxrt.zip` | `emx/dll/emx.dll` | `lib/EMX.DLL` |
| `emxrt.zip` | `emx/dll/emxlibcm.dll` | `lib/EMXLIBCM.DLL` |
| `emxrt.zip` | `emx/etc/termcap.dat` | `lib/TERMCAP.DAT` |
| Lynx 2.8.9dev.9-pl2, `lx289d9.zip` | `lynx.exe` | `lynx/LYNX.EXE` |
| `lx289d9.zip` | `dll/emcrpt10.dll` | `lynx/EMCRPT10.DLL` |
| `lx289d9.zip` | `dll/emssl10.dll` | `lynx/EMSSL10.DLL` |
| `lx289d9.zip` | `doc/examples/lynx.lss` | `lynx/LYNX.LSS` |
| `lx289d9.zip` | `terminfo/a/ansi` | `lynx/data/terminfo/a/ansi` |
| Links 2.20, `links-2.20.zip` | `LINKS/links.exe` | `links/LINKS.EXE` |

The [EMX archive](https://www.os2site.com/sw/dev/emx/emx_v09d/index.html)
and [browser archive](https://www.os2site.com/sw/internet/browser/index.html)
list these historical versions. These SHA-256 values identify the tested
copies. They do not authenticate their publishers.

```text
770754760da90c23dd94fc5d56342413b7929865e3f555eee06a9863ec2fef72  emxrt.zip
c2034d2746289e1fa3b58062a008070b7e0e1ad069a3bcff07d1136018c897a8  lx289d9.zip
c037a2d1f99fdcb09d756d9e3355a1428273403f1e7ba77bee89e7c8ab93f514  links-2.20.zip
```

## Use shared DLLs with another program

Point `-libpath` at one directory containing trusted OS/2 LX DLLs.
You can use a different directory for programs requiring another EMX
version. Leave native host libraries in their original locations.

```sh
release/pm -libpath release/guest/lib -vio /path/to/PROGRAM.EXE
release/pm -libpath release/guest/lib -import /path/to/PRIVATE.DLL /path/to/PROGRAM.EXE
```

DLLs supplied directly or selected from an application ZIP take precedence.
The [shared library reader](../program/shared.go) follows static imports
recursively, matching leaf names without regard to case. It skips system
modules and rejects ambiguous names, symlinks and nonregular files. The
directory is never mounted. Each process gets its own copy of the selected
modules. Its writable memory, variables and handles stay private.

For a library referenced only by a run-time `DosLoadModule` call, include
the DLL explicitly with `-import`. Use `-env NAME=value` for guest environment
entries. This option is repeatable. The host environment is never copied
into the guest.

## Verify locally

The [optional integration test](../runtime/text_browser_test.go) uses the
original programs and a private in-memory HTTP server. It checks the EMX
imports, a relative link, history, keyboard input and a clean exit without
opening an Internet connection.

```sh
PMANYWHERE_TEST_BROWSERS="$PWD/release/guest" go test -count=1 -run '^TestTextBrowsers$' ./runtime
```

For comparison on OS/2 or eCS, use the same versions and a local copy of
the [start page](../examples/text/START.HTM) and its keyboard guide.
Compare character colors and line wrapping, arrow and Backspace behavior,
interrupted network reads, Ctrl+C, repeated launches and exit status.
WebAssembly uses the same runtime. The public web desktop has no guest
network transport and does not distribute these browsers.

## Interactive command prompt

Choose the drive before opening a prompt.

| Where to start | Files available to PM Cmd |
| --- | --- |
| Running app → macOS application menu or window icon on other hosts → **Command prompt…** | The app's current virtual drive and mounted folders. |
| Workplace → **Files & Drives** → select a program → **Command prompt…** | That program's private C: and remembered mounts. The first visit prepares the program's files without running it. |
| **Command prompt…** beside **Shared C:** in Files & Drives | The shared drive where installers put programs and their settings. |
| Browser → **Start → Shared C: → Command prompt…** | The saved system in this browser. A running desktop program also offers its own system menu command. |
| Native **Programs → PM Cmd** | A fresh temporary C: for this session. |

For an active workspace, open the prompt in the running program. It shares
files immediately, subject to OS/2 file locks. Save changes in the editor
first if they are still in memory. The prompt has its own current directory.
For example, in Bitmap Viewer's workspace try the following commands.

```text
dir
echo Hello>NOTE.TXT
type NOTE.TXT
bitmap
```

Close the second Bitmap Viewer window to return to PM Cmd. Type `exit` to
close the prompt. A text program such as an installed 4OS2 runs in the same
window. Its own `exit` returns to the calling prompt. Programs must be
supported OS/2 executables on C:. The prompt cannot execute host commands.

Close the last window normally to save a persistent drive. A temporary
session discards its files when the last window closes. A read-only mount
stays read-only. An explicit read-write mount uses the workspace's usual
conflict checks at synchronization. Use **End session…** only to interrupt
a stuck program. Unsaved changes can be lost.

**Running** shows the current resident memory of each native host process,
including its guest, runtime and graphics. Live C: programs share one
process, so their rows say **Shared** and only **Desktop host** shows
the amount. A dash means the operating system supplied no reading.

For a standalone temporary prompt, open **Programs → PM Cmd** or run
`examples\CommandPrompt.cmd` on Windows or `sh examples/run.sh cmd` on
macOS and Linux. Run `sh examples/run.sh cmd path/to/source.c`
to copy a file into the session. The interpreter starts offline. Closing
the window or typing `exit` discards all changes, including new executables.
The original host files are never updated.

The command-line example builds [PM Cmd 1.0](../examples/pascal/PMCMD.PAS) with the
project's Virtual Pascal compiler. The resulting OS/2 LX program reads
keys with `KbdCharIn`, edits the line through VIO, lists files with
`DosFindFirst` and `DosFindNext` and starts programs with `DosExecPgm`.
It covers a subset of OS/2 commands without requiring IBM's `CMD.EXE`.
Up and Down recall commands from the current session. Type a prefix like
`gcc` and press Up to find the most recent match. Down past the newest
match restores the draft. Esc clears the line. History holds 24 distinct
commands and disappears when the interpreter exits.

Windowed VIO sessions keep the last 2,000 displaced lines in memory.
Use the scrollbar, trackpad or wheel to review them. Typing returns to the
live prompt. The guest still owns an 80 by 25 screen. A full-screen VIO
editor such as Virtual Pascal keeps its own navigation. Check scrollback
and the effect of clearing the screen against a real OS/2 window.

PM Cmd and 4OS2 read the country record with `DosQueryCtryInfo`. A new
session follows the host region or the browser's date locale. For example,
Swiss settings give `27.11.23` and a 24-hour clock. The US version of
PM Cmd keeps the original command interpreter's dashes and `a` or `p` suffix.
The format tables cover Switzerland, Germany, Austria, the United Kingdom
and the United States. Other regions fall back to US English. The guest
code page and the launcher's display language are separate settings.

The Workplace builds PM Cmd in memory on each launch. Its standalone
shortcut has no compiler grants or host mounts. Use the command-line
example in a checkout for the optional offline C compiler.

For plain `dir`, the columns follow [IBM's directory listing](https://www.redbooks.ibm.com/redbooks/pdfs/sg245626.pdf#page=161).
The label, serial, times, sizes, EA counts and free space come from the
selected virtual volume. PM Cmd reads 64-bit lengths with
`FIL_QUERYEASIZEL` and falls back to `FIL_QUERYEASIZE` if an older kernel
rejects that level. It multiplies the unsigned `FSALLOCATE` fields and adds
file sizes without truncating either total to 32 bits. For a headless test
in a checkout, build the shell with `release/pm -vpc -o release/PMCMD.EXE examples/pascal/PMCMD.PAS`
and run `release/pm -vio -headless -args '/C DIR' release/PMCMD.EXE`.
Verify the exact spacing,
other country settings, large byte counts and empty results on OS/2.
Warp 4.52 reports 20.45 through the API, displayed as 4.50 by the shell.

Try `dir`, `type config.sys`, `set` and `help`. With the private compiler
files below, try these commands at the `[C:\]` prompt.

```text
type hello.c
gcc -Wall hello.c -o hello.exe
hello
hello > result.txt
type result.txt
```

The [BUILD.CMD](../examples/text/BUILD.CMD) example runs the compile and
launch steps together. Type `build` to see `Hello from OS/2!`. The command
processor accepts simple CP850 command files, `CMD /C`, variable expansion
and one trailing file redirection per command. A command file stops on
an error. Scripts are limited to 4 KiB and 256 lines. The input limit is
255 CP850 bytes. Programs run synchronously. Redirect input from a file
for programs that need it. Interactive child keyboard reads, nested scripts, REXX, pipes, compound commands, batch
parameters and running an interpreter through a guest's `DosExecPgm` are
outside this subset. Compare command output, editing, redirection and
exit status against OS/2 before expanding compatibility claims.

The native `pm -prompt interpreter.exe` mode accepts explicitly selected files,
`-env NAME=value`, `-cpus`, read-only `-mount D=folder` snapshots and
`-tool PARENT.EXE=HELPER.EXE` grants. The launcher checks both imported
images when granting helper access. Starting an unrelated program with
the same name does not grant access to the original helpers. No command
is passed to the host shell.

### Original 4OS2 5.00.0

The [Netlabs command processor](https://trac.netlabs.org/4os2) runs as
an original LX guest. Keep a private ZIP at `release/guest/4os2/4os2.zip`
with the unmodified `4OS2.EXE`, `JPOS2DLL.DLL`, `4OS2H.MSG` and `4OS2.INF`
at its root. The INF file supplies the original help contents.
Restart the workplace and select **Programs → System → 4OS2**, or run
`sh examples/run.sh 4os2` to open a temporary virtual drive. A local
catalog can set `"VIO": true` on other text programs to select a terminal
without granting interpreter privileges. Try `echo test > one.txt`, recall it with Up, edit the name,
then use `type one.txt` and `exit 0`. The shell itself handles command
editing and history. No host command interpreter is involved.

The launcher selects the complete program folder for its original message
catalog and supplies [4OS2.INI](../examples/text/4OS2.INI) on the virtual
drive. Try `dir`, `md test`, `cd test`, `history /?` and `title sample`.
The shell chooses the caption and directory colors. The runtime reads
external MKMSGF v2 text from the current directory or the guest DPATH.
Embedded catalogs and VIO icon changes are outside this initial support.

Use `help` to open the contents, `help dir` to go to the directory
command or `view 4os2.inf` to open the book directly. The original shell
asks for the optional system command reference as well. The reader can
open the installed 4OS2 volume on its own. Compare topic selection and
return to the prompt with OS/2, including a system with `CMDREF.INF`.

For the native and WebAssembly runtime tests, point
`PMANYWHERE_TEST_4OS2` at the directory containing those four extracted
files. After preparing the normal web CPU assets, run both tests from the
checkout root with an absolute fixture path.

```sh
export PMANYWHERE_TEST_4OS2=/path/to/extracted/4os2
go test -count=1 -run '^TestOriginal4OS2$' ./runtime
GOOS=js GOARCH=wasm go test -count=1 -exec 'node ../scripts/wasm-exec.cjs' -run '^TestOriginal4OS2$' ./runtime
```

`TestOriginal4OS2` checks the banner, a Swiss file date, directory creation, window
titles, message text, colors, help topics, keyboard history, exact file contents,
console restoration and exit. A browser desktop entry, external
programs, REXX and the complete set of shell commands remain unverified.
Check the local and global information fields, keyboard packets and
handle duplication on OS/2. Keep the guest files out of public packages.

### Optional local compiler

The prompt works without GCC. The example launcher selects GCC
only if `release/guest/gcc/` exists. Use only reviewed copies of these
unmaintained tools. Keep the original files private and remove that
directory to return to the basic prompt. The shared `lib/EMX.DLL` is
also used by the browser examples.

| Location under `release/guest/gcc/` | Original contents |
| --- | --- |
| `bin/` | `gcc.exe`, `cpp.exe`, `cc1.exe`, `as.exe`, `ld.exe`, `emxbind.exe`, `emxl.exe` |
| `drive/include/` | Selected EMX and GCC C headers with their original subdirectories |
| `drive/lib/` | Startup objects and static libraries, including `st/c.a` |

The read-only snapshot of `drive/` appears as `D:\`. Include only the
headers and libraries needed for testing. The session has a 128-file
limit across all drives. The local test used 88 files in that snapshot
and the seven original executables. Additional C libraries, C++, build
systems and arbitrary subprocesses have not been verified. With a private
fixture, run the native integration test from the project root.

```sh
work=$(mktemp -d)
release/vpc -o "$work/PMCMD.EXE" examples/pascal/PMCMD.PAS
PMANYWHERE_TEST_PROMPT="$PWD/release/guest" \
    PMANYWHERE_TEST_INTERPRETER="$work/PMCMD.EXE" \
    go test -count=1 -run '^TestPrompt' ./cmd/pm
```

## Install 4OS/2 on a shared system

For the [graphical Workplace installation](#shared-c-in-the-workplace),
start with **Shared C:…**. The following steps are for a separate
command-line test using WIC.

Use a fresh private directory for the virtual system. Put the original
`WIC.EXE`, `WPIRTL.DLL`, `WARPIN.TMF` and `WARPIN.HLP` from
[WarpIN](https://trac.netlabs.org/warpin) 1.0.26 and the original
`4os2_5.00.0.wpi` in a separate input directory. The native command session
builds PM Cmd from the bundled Pascal source and supplies a read-only
`C:\OS2\CMD.EXE`. No separate interpreter import is needed.
Keep the inputs private. Check the original files against
the [installation test](../runtime/warpin_test.go) before running them.

The following commands use a native source build. Set `input` to the
directory containing those five original files and choose a new `system`
directory. Keep the input folder separate from the generated system.

```sh
input=./release/guest/warpin
system=./release/guest/system-4os2

release/pm -system-drive "$system" \
    -import "$input/WIC.EXE" -import "$input/WPIRTL.DLL" \
    -import "$input/WARPIN.TMF" -import "$input/WARPIN.HLP" \
    -import "$input/4os2_5.00.0.wpi"

release/pm -system-drive "$system" -vio -headless \
    -args 'C:\4os2_5.00.0.wpi -g C:\INSTALL.XCD' wic
release/pm -system-drive "$system" -vio -headless -args '-i C:\INSTALL.XCD' wic
release/pm -system-drive "$system" -vio -headless -args 'C:\4os2_5.00.0.wpi -q' wic

release/pm -system-drive "$system" -vio 4os2
```

WIC generates its configuration script, installs into `C:\TOOLS\4OS2`,
backs up `CONFIG.SYS` as `CONFIG.001` and updates the guest profiles.
The next process reads the new `PATH` and `LIBPATH`. WIC can return zero
even when an individual command fails. Check the query output and the
installed `4OS2.INI` and `4START.CMD`. At the first 4OS/2 prompt, press
**S** to skip editing the sample if asked. Try `ver`, `dir c:\tools\4os2`
and `exit 0`. This installation uses the package's own startup files.

The [WebAssembly adapter](runtime.md#shared-system-drive) accepts the same
files as explicit name and byte-array pairs. Use `mode: 'command'` and
supply `commandArchive` with the verified VP distribution to build PM Cmd.
Save the system after each command and supply it to the next worker.
The public desktop leaves the installer and package to the user.

### Run the graphical installer

To try the original WarpIN 1.0.26 self-extractor, open the unmodified
`warpin-1-0-26.zip` in **Start → Open program…** on the browser desktop,
or run `release/pm /path/to/warpin-1-0-26.zip`. The program extracts its
own files on a temporary C: and opens its wizard. **Next** opens the
license page. Use **Back** or **Cancel** to leave without accepting terms.
This launch does not preserve an installation.

To install the 4OS/2 package graphically, use your standalone `WARPIN.EXE`
from WarpIN 1.0.26 alongside the five [WIC inputs](#install-4os2-on-a-shared-system)
above. Choose a separate empty system directory. The first
launch registers the installer in the guest. Confirm registration and close
the information dialog before the second launch.

```sh
input=./release/guest/warpin
system=./release/guest/system-4os2-gui

release/pm -system-drive "$system" \
    -import "$input/WARPIN.EXE" -import "$input/WIC.EXE" \
    -import "$input/WPIRTL.DLL" -import "$input/WARPIN.TMF" \
    -import "$input/WARPIN.HLP" \
    -import "$input/4os2_5.00.0.wpi"

release/pm -system-drive "$system" warpin
release/pm -system-drive "$system" -guest-commands \
    -args 'C:\4os2_5.00.0.wpi' warpin
```

For this direct CLI launch, `-guest-commands` enables the OS/2 commands
that copy the sample configuration. The Workplace supplies the interpreter
automatically for ordinary Shared C: launches. Use trusted inputs only. Accept the default
directory and leave **Modify CONFIG.SYS** and **Create Workplace Shell
objects** selected. After the final **OK**, run
`release/pm -system-drive "$system" -vio 4os2` to start the installed shell.

The WebAssembly equivalent uses [the installed-program API](runtime.md#shared-system-drive).
Start `warpin` in `pm` mode with the six files above. Save the completed
system, pass it back as `system` with `mode: 'pm-command'`, `commandArchive` and
`arguments: 'C:\\4os2_5.00.0.wpi'`, and save again after installation.
Start `4os2` in `vio` mode from that snapshot. The browser Workplace
manages this sequence and storage when you use **Shared C:…**.

## Shared C: in the Workplace

The native Workplace and the browser desktop each have their own shared
drive. Use a test profile and trusted OS/2 programs. Files on this drive
are visible to every program you start there. Native profiles stay on
the host. Browser storage belongs to the current browser and site.
Clearing site data removes the drive.

In the native Workplace, **Files & Drives** lists private workspaces
separately. For example, the regular Editor+ and File Browser shortcuts
each use their own C: drive. To let them see the same guest files, import
and register both programs on **Shared C:…** and use the new shortcuts.
This leaves the original workspaces intact. Temporary sessions such as
PM Cmd discard their files on exit.

### Download and install

The 1.4 catalog offers 4OS/2 5.00.0. PM Anywhere fetches the files.
WarpIN handles the installation. Each button requests just one download.
The native Workplace and the local browser server verify the original
length and SHA-256 against the [catalog](../internal/installkit/kit.go).
The guest stays offline. A matching cached copy can be reused. A different
file with the same name on Shared C: is never replaced.

1. Choose **Files & Drives → Shared C:…** on Windows, macOS or Linux.
   In a browser running the local `pmweb` server, choose **Start → Shared C:…**.
   From a built checkout, `sh examples/run.sh web -port 8787` uses the same
   browser storage each time. Switching ports creates a different origin.
2. On a fresh drive, choose **Set up WarpIN…**. This opens the original
   WarpIN 1.0.26 self-extractor from eCSoft/2. Review the license yourself.
   To proceed, complete setup with the Workplace objects enabled. After the
   installer closes, reopen **Shared C:…**. Skip this step if an installed
   program already handles WPI files.
3. Choose **Install 4OS/2…**. The host verifies the Hobbes package
   and opens it using the registered file association. If several
   programs can open it, select WarpIN. Keep the default destination,
   **Modify CONFIG.SYS** and **Create Workplace Shell objects** selected.
   Complete the wizard and close it with **OK**.
4. In the native Workplace choose **Files & Drives → Installed programs**.
   This clears the search and selects the **Installed** category in Programs.
   Double-click **4OS/2 (Window)**. In the browser use its desktop shortcut.
   Press **S** to skip editing the startup sample if prompted.
   Try `dir C:\tools\4os2\*.exe` and `exit 0`.

In a browser, unpacking the original files can take tens of seconds.
The window can report **Not responding** while the guest is busy.
The WarpIN shortcut appears in Programs and on the browser desktop after
the first package is installed. It opens the package database. While that
database is empty, open a WPI directly through **Shared C:…**. Closing
the wizard without installing a package leaves the shortcut hidden.

### Use local files

A static site such as GitHub Pages and the offline HTML file have no
local catalog server. Use **Import files…** on Shared C: to copy the
six original files in the [graphical example](#run-the-graphical-installer).
Open `WARPIN.EXE` to register it, close the information dialog and
reopen Shared C:. Open `4os2_5.00.0.wpi` to launch the same wizard.

For a standalone EXE, select the file, enter a program title and choose
**Add to Programs** on native hosts or **Register** in the browser.

### What shares the drive

Trust every program on this drive with the other programs' files.
A normal Shared C: launch supplies `CMD.EXE` automatically. For example,
the 4OS/2 installer can use OS/2 commands to copy its startup sample.
These commands run inside the guest. They cannot start a host shell.

Finish the shared program normally to save its changes before opening
another. The drive persists between launches. The experimental live
desktop has separate rules for concurrent programs. A stale browser tab
cannot overwrite a newer saved drive.

## EMX and GCC tests

[EMX 0.9d](https://www.os2site.com/sw/dev/emx/emx_v09d/index.html) provides
test sources in `emxtest.zip` and separate samples in `emxample.zip`.
The [optional offline tests](../runtime/emx_test.go) cover four original
programs with GCC 2.8.1 and the Fix 4 runtime. Use only trusted local
fixtures. The toolchain and generated executables stay outside the project
distribution. The web test runs under Node with the local CPU backend.

| Test | Observed on macOS ARM64 and WebAssembly |
| --- | --- |
| `VERSION -e -m -s` | The original test reported EMX 0.9d revision 61, OS/2 20.40, an 80 by 25 screen and the executable path. The current guest reports API version 20.45. The original OS/2 `__memavail` returns zero in `emx/src/os2/syscall.c`. |
| `DUP` | All six characters reach standard output through the original and duplicated handles. |
| `PRINTF` | Matches the original `printf.ok` byte for byte. |
| `INET` | Reads `inet.inp` through redirected standard input and matches `inet.ok` byte for byte. This checks IPv4 conversions offline. |

To check the executables alone, point `PMANYWHERE_TEST_EMX` at a private
directory with `version.exe`, `dup.exe`, `printf.exe`, `inet.exe`, `inet.inp`,
`printf.ok`, `inet.ok` and `lib/emx.dll`. Preserve the original line endings.

```sh
go test -count=1 -run '^TestEMXPrograms$' ./runtime
```

For the compiler test, separately set `PMANYWHERE_TEST_EMX_GCC` to the
private fixture directory. This opts into compiling only those four
sources. Keep the input and expected files and the runtime DLL above.
Place a minimal, read-only toolchain tree under `mount/emx/` as follows.

- `bin/` contains `gcc.exe`, `cpp.exe`, `cc1.exe`, `as.exe`, `ld.exe`,
  `emxbind.exe` and the DOS stub `emxl.exe`.
- `test/` contains the four original lowercase C source files.
- `include/` holds their required EMX and BSD headers, retaining subdirectories.
- `lib/` holds the startup object, GCC, OS/2, socket and EMX libraries,
  with the single-threaded C libraries in `lib/st/`.

```sh
go test -count=1 -run '^TestEMXCompiler$' ./runtime
```

The test runs the original GCC driver once per source inside a disposable
virtual drive. It authorizes the preprocessor, compiler, assembler and
linker by path. Only the linker can launch the binder. Removing that grant
must prevent executable creation. Each output is run on a fresh machine
with no compiler permissions. These tests cover a small C toolchain.
The [interactive prompt test](../cmd/pm/prompt_test.go) separately checks
compilation, execution, output redirection and recovery from a compiler error.
