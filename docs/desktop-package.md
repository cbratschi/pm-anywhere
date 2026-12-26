# PM Anywhere 1.0

Run an original OS/2 program in its own window on a 64-bit computer.
Keep the extracted package together. It contains the CPU library, Tcl/Tk and the example programs below.

## Start here

| Your computer | Open Afterglow |
| --- | --- |
| Windows x64 | Double-click `examples\Afterglow.cmd`. |
| Linux x64 or ARM64 | Open a terminal in this folder and run `sh examples/run.sh afterglow`. |
| macOS Intel or Apple silicon | Run `sh examples/run.sh afterglow` from this folder. These builds are unsigned and still need testing on a Mac. |

Drag the sun across the horizon. This is an OS/2 application running from `web/demos/pascal/COAST.EXE`.
No OS/2 installation, application download or compiler setup is needed.
Linux requires a glibc desktop with X11 or XWayland and font libraries.

## Change the sky

1. On Windows open `examples\PascalPlayground.cmd`. On Linux or macOS run `sh examples/run.sh playground`.
2. Leave the local server running. The playground opens in your browser.
3. Change `SkyTop = $251752` to `SkyTop = $092E54` and press **Ctrl+Enter**.
4. Choose **Save EXE** to keep the program you just built with Virtual Pascal.

For the original VP2 editor, use `examples\VPAfterglow.cmd` or `sh examples/run.sh vp-afterglow`.
Press **F2** to save, **F9** to build, **Ctrl+F9** to run and **Alt+X** to exit.

## Open your own program

- On Windows drag a trusted OS/2 EXE onto `PMAnywhere.exe`. Use `pm.exe` for console output.
- On Linux or macOS run `./pm ./APP.EXE`.
- For the browser desktop, run `PMAnywhereWeb.exe` or `./pmweb`. Drop the EXE or ZIP onto the desktop.
  The files in `web/` use this local server. To work directly from disk, use the separate offline archive.

PM Anywhere supports a subset of OS/2 APIs for 32-bit LX executables.
Each process has its own virtual drive. Export files you want to keep before closing a session.
Use only trusted programs. The virtual drive does not provide OS-level security isolation.

## Other examples

The remaining launchers expect your own OS/2 applications in the `apps` folder.
The two sample bitmaps are already there. The applications themselves are separate downloads.

| Application | File you supply | Windows launcher in `examples` | Linux or macOS command |
| --- | --- | --- | --- |
| Bitmap Viewer | `bitmap.zip` | `BitmapViewer.cmd` | `sh examples/run.sh bitmap` |
| File Browser | `fbrowser.zip` | `FileBrowser.cmd` | `sh examples/run.sh files` |
| Editor+ | `edp101b2.zip` | `EditorPlus.cmd` | `sh examples/run.sh editor` |
| Mixomat | `mixom200.zip` | `Mixomat.cmd` | `sh examples/run.sh mixomat` |
| SysBench | `sysb095d.zip` | `Sysbench.cmd` | `sh examples/run.sh sysbench` |
| PMView English trial | `pmvos2e_323.exe` | `PMView.cmd` | `sh examples/run.sh pmview` |

## Inside the package

Open `docs/architecture.svg` for an overview and `docs/paint-path.svg` to follow a mouse movement through Afterglow.
Extract `web/source/pm-anywhere-source.zip` into a separate directory for the complete README, the illustrated user guide,
the compatibility list and the standalone offline demo.

PM Anywhere source and PMApp use the MIT license. The combined build includes GPLv2 CPU engines.
Keep `LICENSE`, `web/source/`, the notices in `web/vendor/`, the licenses in `web/pascal/` and the native library notices with this distribution.
Virtual Pascal is separate freeware with its own license.
