# PMApp for the Pascal examples

**MIT License · Copyright © 1995–2002 Christoph Bratschi**

I wrote PMApp to build OS/2 Presentation Manager applications in Pascal. It shipped with Virtual Pascal. If you’ve seen the “VP/2 OWL clone” next to my name in the *Virtual Pascal for OS/2* acknowledgments, that was PMApp.

I’ve included the part you need to compile the PM Anywhere examples. The [complete license](LICENSE) covers these PMApp files. Virtual Pascal has its [own license](../../../web/pascal/VP-LICENCE.txt).

| File | Role |
| --- | --- |
| [PMAPP.PAS](src/PMAPP.PAS) | Application, window and control objects, message dispatch and painting |
| [PMAOBJ.PAS](src/PMAOBJ.PAS) | Base objects, collections and streams |
| [FORMAT.PAS](src/FORMAT.PAS) | Formatting functions |
| [WARP4.PAS](src/WARP4.PAS) | Additional Presentation Manager declarations |
| [PMAPP.RES](res/PMAPP.RES) | Compiled strings, accelerators and dialog templates |
| [PMAPP.RC](res/PMAPP.RC) and [PMAPP.H](res/PMAPP.H) | Resource definitions and identifiers |

I took these four units and their matching resources from my PMApp project. The header uses the toolkit include path instead of a fixed drive. The original byte encoding and the matching compiled resource are preserved. No toolkit headers or compiler binaries are included in this directory.

[prepare.go](../prepare.go) puts these units and the resource on a private OS/2 drive. The original guest compiler builds them. The linker includes the required PMApp code in the resulting LX executable. Existing third-party EXEs keep the code with which they were built. No sibling checkout, Git submodule or resource compiler is needed.

To try a local change, run `examples/pm.cmd -vpc -pmapp internal/vp/pmapp -o release/test.exe web/demos/pascal/HELLO.PAS` from the project root. Rebuild the native tools and WebAssembly to refresh the embedded copy. Regenerate the [standalone demo](../../../docs/pascal.md) after rebuilding WebAssembly.
