# Assess an OS/2 application

Start with the executable you plan to support. The controls, optional DLLs and menu paths can differ between builds of the same program. Use the same input files for repeated runs. Keep reports private if they contain personal paths or document titles.

## Inspect without running

In a source checkout, see `docs/coverage-1.3.md` for the Toolkit comparison
and a list of Hobbes programs with measured import gaps.

The native `pm` tool lists static host imports without starting the guest or opening a window. In an extracted package use `./pm` on Unix or `.\examples\pm.cmd` on Windows. These examples use a Windows checkout.

```powershell
.\examples\pm.cmd -apis .\web\demos\pascal\COAST.EXE
.\examples\pm.cmd -audit -member FBROWSER.EXE .\apps\fbrowser.zip
```

Use `-member` to choose an EXE or RUN file in a ZIP. Automatic selection considers only EXE files. For example, `pm -audit -member SBCPUSE.RUN apps/sysb095d.zip` inspects the LX helper SysBench uses for CPU load. Pass additional guest DLLs with `-import path\to\library.dll`. The loader resolves calls between guest modules and counts distinct host entry points across the linked set. A module may have been supplied for dynamic loading and never actually used. `-inspect` is the short LX metadata view.

## Scan an application collection

Run the [assessment tool](../scripts/assess.py) with Python 3 and the native host. Inventory mode accepts a single EXE or RUN file, a ZIP or a directory. It scans the directory's top-level EXE, RUN and ZIP files and includes executables in ZIP subdirectories. It reads the ZIP directory without extracting its members or executing guest code.

```powershell
python scripts/assess.py apps --inventory
python scripts/assess.py apps --inventory --json > inventory.json
```

Each row identifies the program or archive member. The summary counts references once per caller and counts distinct host imports once across all callers. `missingByImport` lists the programs that depend on each unresolved symbol. An unmapped import or a failed load gives a nonzero exit code. The other entries remain in the report.

The loader automatically links eligible DLLs in the executable's ZIP directory. A nested SDK example can depend on a library elsewhere in the archive. For example, extract `FBCHOOK.DLL` from the root of the File Browser ZIP to a private location and bind it to ADDICON only.

```powershell
python scripts/assess.py apps/fbrowser.zip --inventory `
    --companion 'fbrowser.zip/SDK/FBCenter/ADDICON.EXE=C:\Private\FBCHOOK.DLL'
```

Run without the companion to see the two unresolved FBCHOOK ordinals. The runtime does not search other folders for a matching DLL.

## Observe trusted guest code

```powershell
.\examples\pm.cmd -audit -headless .\web\demos\pascal\COAST.EXE
.\examples\pm.cmd -audit -headless -commands 999 .\apps\edp101b2.zip
.\examples\pm.cmd -audit -headless -commands 1,5260 -member SYSBENCH.EXE .\apps\sysb095d.zip
```

The first command runs the guest to its first idle point or exit. Start without `-commands` to read the initial menu tree and its numeric IDs in the JSON result. Commands go through the PM command dispatcher. This bypasses mouse hit testing. A guest can ignore a command and return to idle. Always check the expected state.

| Field | How to interpret it |
| --- | --- |
| `stage`, `failure`, `lastAPI` | Distinguish a loader failure, a startup or command failure, idle and exit. The last API can be an error handler. |
| `static`, `unmapped` | Total distinct host imports and the subset with no known dispatcher name. A mapped function can have incomplete behavior. |
| `reached`, `reachedUnmapped` | Distinct static imports attempted in this run, including a dispatch that failed. |
| `imports[].calls` | Dispatch attempts per static identifier, including retries. Far calls have their own counters. |
| `dynamic[].calls` | Calls to new system slots resolved at run time, in order of first resolution. Zero means the program obtained an address without invoking it. A lookup that reuses a static slot increments that slot’s counter when the guest calls it. |
| `waitingForKey` | The guest paused at a blocking keyboard prompt. An audit never reads standard input. |
| `messages` | Message numbers sent through WinSendMsg, WinPostMsg and WinSendDlgItemMsg. Inspect the target control in a trace for message-specific behavior. |
| `lookups` | Observed DosLoadModule and DosQueryProcAddr requests, with OS/2 return codes. Failed optional probes can be harmless. |
| `title`, `modal`, `exitCode` | Observable final state. Check size, redraw, focus and input separately in the native and browser hosts. |
| `truncated` | One of the bounded message or lookup tables reached its limit of 4,096 distinct keys. |

The same distinction applies across workflows. The summary counts each static import once. `dynamicResolved` lists distinct late-bound keys and `dynamicReached` lists those actually called. These lists stay separate from static coverage. A failed probe appears in `lookupFailures` and creates no slot.

## Compare independent workflows

[assess.py](../scripts/assess.py) uses Python 3 and its standard library. It starts one process per scenario, applies a timeout, reports failures even if another process crashes and deduplicates imports across runs. Without `--run` or `--scenario`, it performs only static analysis. A nonzero exit indicates a failed run, timeout, or title assertion. Add `--json` to retain the individual runs and summary.

```powershell
python scripts/assess.py apps/edp101b2.zip --scenario About=999 --expect "About=About Editor+"
python scripts/assess.py apps/sysb095d.zip --member SYSBENCH.EXE --scenario Settings=1,5260 --expect "Settings=Define machine"
python scripts/assess.py apps/pmvos2e_323.exe --import apps/SPIRAL.BMP --scenario Settings=1128 --scenario Info=1027 --scenario Convert=1031 --scenario Open=1003 --scenario Save=1007
```

## Estimate the work

1. Define acceptance workflows first. Count independent failures and group them by their first common blocker. Reproduce one workflow per group with `-trace` before implementing anything.
2. Estimate each group by its actual behavior. A masked window-word write is a small operation. A container that owns guest records and sends notifications needs data structures, lifecycle handling, drawing and input tests. A shared fix can unblock several programs.
3. Keep unobserved imports and failed optional probes in a separate investigation list. Expand the scenarios and run them again after each fix. Add end-to-end assertions for the visuals and user actions that a command ID cannot verify.
4. Report the acceptance scenarios still untested. Import counts alone cannot predict engineering hours or establish release readiness.

### Local Windows baseline

The following results use the shipped Afterglow sample and the locally installed guest archives. The numbers are unions across startup and the listed commands. They are specific to the tested binaries. Timer-driven calls varied between SysBench runs.

| Guest | Host imports | Reached | Unmapped | Checks |
| --- | ---: | ---: | ---: | --- |
| Afterglow | 60 | 24 | 0 | Startup |
| Bitmap Viewer | 91 | 45 | 0 | Startup with SPIRAL.BMP |
| File Browser | 272 | 116 | 0 | Startup |
| Editor+ | 181 | 69 | 0 | Startup and About |
| Mixomat | 146 | 43 | 0 | Startup |
| SysBench | 145 | 88–90 | 0 | Startup, accept initial dialog, Settings |
| PMView Pro 3.23 evaluation | 422 | 220 | 0 | Startup with SPIRAL.BMP and the five commands above |

SysBench can query its [virtual CPU counters](runtime.md#benchmark-devices-and-processes) through `DOSCALL1.976`. File Browser resolves the observed PMWIN and PMSHAPI probes. Both are dynamic queries. Only static host imports contribute to the unmapped column.

The wider private collection contained 34 programs (33 EXEs and one RUN file) across individual files and archives, including both Editor+ versions, SDK examples, Virtual Pascal, the PMApp examples, SysBench's helper programs and the English PMView trial. With the original ADDICON companion DLL, the inventory counted 2,916 references to 549 distinct host imports. All had dispatchers. A second pass through the [segmented bridge](../runtime/segmented.go) and the flat dispatcher covered 35 far calls and 27 additional flat imports outside the 97 in the table below.

The inventory includes utilities that only make sense with a parent program, command-line arguments or extra files. Launch SysBench's CPU and disk helpers through SysBench and VP2 through the [Virtual Pascal launcher](pascal.md). A bare EXE probe can reach a CPU limit or exit with missing configuration. See [application compatibility](compatibility.md) for the workflows that have actually been tested.

## PMView Pro 3.23

The [English evaluation build](runtime.md#pmview-pro) imports 422 distinct host entry points. Before this change, 97 had no mapping. The shared runtime now resolves all 422. The five scenarios above reach 220 imports. A wider pass starting 43 menu commands in separate sessions reached 234, including `GpiSavePS` and `GpiRestorePS` in the Open and Save dialogs. The other 188 imports were outside that pass.

| Module | Added | Behavior covered by direct tests |
| --- | ---: | --- |
| PMGPI | 44 | Presentation spaces, attribute bundles, transforms, paths, regions, arcs, bitmap and palette operations, display queries |
| PMWIN | 19 | Window visibility, input, tracking, queue and broadcast messages, clipboard ownership, atoms, resources and colors |
| LIBUNI | 11 | Locale information, case conversion, character classification, strings and sort keys |
| DOSCALLS | 8 | Virtual threads, process checks, signals, memory ranges, pipe state and library paths |
| PMDRAG | 6 | Drag record ownership, transfer buffers and messages |
| PMWP | 5 | Virtual file objects and their setup, copy, move and removal |
| QUECALLS | 2 | Opening a named queue and writing a request |
| UCONV | 2 | Converting from Unicode and querying conversion state |

The [runtime tests](../runtime/process_test.go) call all 97 entries through the ordinal dispatcher. The [PMView regression](../runtime/secondary_frame_test.go) checks the pinned executable's import count, unresolved names and balanced save/restore calls in real file dialogs. See the [interaction checks](verification.md#pmview-pro-323) for visual coverage.

The virtual display reports no hardcopy forms. The clipboard, queues and Workplace Shell objects have guest scope. Locale data covers English and German variants. These behaviors cover subsets of OS/2. The [Help Manager](runtime.md#help-manager) supports local book navigation and context panels. Printer drivers, TWAIN hardware and unrestricted Workplace Shell commands are outside this runtime.
