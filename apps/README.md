# Original OS/2 programs

I wrote these programs for OS/2. Each ZIP is an exact copy of the file on [my website](https://bratschi.net/), including the original executables, documentation and notices. [The archive list](../scripts/bundled-apps.json) records every source URL and SHA-256 checksum.

## Start with these four

Open the PM Anywhere desktop and use **Start**. The programs and sample files are already there.

| Program | Original archive | Try this |
| --- | --- | --- |
| Bitmap Viewer 1.20 | [bitmap.zip](bitmap.zip) | Choose **Bitmap → Next** to switch between the two fractals. |
| File Browser 1.01 | [fbrowser.zip](fbrowser.zip) | Expand the drive tree and open `NOTES.TXT`. |
| Editor+ 1.01 beta 2 | [edp101b2.zip](edp101b2.zip) | Edit `NOTES.TXT` and press **F2** to save to the virtual drive. |
| Mixomat 2.00 | [mixom200.zip](mixom200.zip) | Accept port 220H and try the linked volume sliders. The Sound Blaster is virtual. |

## Other programs in this folder

I also included [Editor+ 1.00](edp100.zip), [MDI Editor](mdiedit.zip), [DupeFinder](dupefinder.zip), [PMM2NS](pmm2ns.zip), [PIInfo](piinfo.zip), [MCITest](mcitest.zip) and [LM78](lm78.zip). Some are command-line utilities. Hardware access and multimedia support are limited. The [compatibility table](../docs/compatibility.md) describes what has been tested for each program. These archives do not add untested shortcuts to the desktop.

## Distribution

Keep each ZIP intact. The programs, included libraries and manuals retain their original terms. The PM Anywhere MIT license covers the runtime source. It does not relicense the guest programs.

Editor+ permits sharing the unchanged ZIP and requires permission for sale. Mixomat 2.00 is the original 30-day shareware version. Its historical payment instructions are included for reference only. File Browser includes third-party components. See the documentation inside each archive for the full terms and credits.

DOOM for OS/2, PMView Pro and SysBench are separate downloads. For the [OS/2 1.9b shareware beta](../docs/guide.md#try-doom-for-os2), run `./release/pm -download doom` from a built checkout or `./scripts/get-apps.ps1 -Doom` in PowerShell. Both verify `dmos219s.zip` and leave existing files untouched. The ZIP stays in the local `apps/` directory, outside Git and release packages.
