# Native Unicorn build

I use Unicorn to run the guest's x86 instructions. The OS/2 loader, virtual drives, scheduler and Presentation Manager implementation are part of PM Anywhere. The engine still uses dynamic translation on x86 hosts.

## Inputs

- [native.json](native.json) pins the upstream [Unicorn 2.1.4](https://github.com/unicorn-engine/unicorn/tree/2.1.4) ZIP and its SHA-256.
- [2.1.4-native.patch](2.1.4-native.patch) applies to that exact source. It contains the instruction limit changes, the optional x86 writable-data TLB optimization, optional explicitly trusted PM Anywhere port-hook block counting, the native AArch64 inline x86 exit check and the existing Windows translation-cache allocation change.
- [build-unicorn.cmake](../../scripts/build-unicorn.cmake) extracts the verified archive in a temporary directory, applies the patch and builds the shared library with only the x86 guest backend. The options are `UNICORN_X86_BLOCK_COUNT=ON` and, on Apple silicon only, `UNICORN_X86_DATA_TLB=ON` `UNICORN_X86_PM_PORT_COUNT=ON` and `UNICORN_X86_INLINE_EXIT=ON`. No guest program is patched.

## Rebuild

Use Git, CMake 3.21 or newer and a C compiler for the target host. Windows needs the Visual Studio x64 C++ tools. Linux and macOS need Make and `pkg-config`.

```powershell
.\scripts\build-unicorn.ps1
```

The [Windows build](../../scripts/build.ps1) also checks the DLL and rebuilds it when needed. To work offline, put the verified ZIP in `release/sources/` or pass `-SourceZip` to the PowerShell script.

```sh
target="$(go env GOOS)-$(go env GOARCH)"
cmake "-DPM_TARGET=$target" -P scripts/build-unicorn.cmake
```

On Linux choose `linux-amd64` or `linux-arm64`. Set `CC` to the target compiler when cross-compiling. Starting with PM Anywhere 1.3, the native macOS target is `darwin-arm64` on Apple silicon. The script passes that architecture to Clang and to the architecture probes used by Unicorn and QEMU.

Unicorn 2.1.4 selects `MAP_JIT` automatically on Apple silicon. The historical [1.2 recipe](https://github.com/cbratschi/pm-anywhere/blob/v1.2/scripts/build-unicorn.cmake) used a separate `USE_MAP_JIT` setting on Intel so the signed host could allocate the first translation buffer under the hardened runtime. See the [signed Mac package checks](../../docs/release.md#signed-mac-packages) for the current target.

Use `-DPM_SOURCE_ZIP=/absolute/path/to/unicorn-2.1.4.zip` to supply a local archive. Set `-DPM_OUTPUT=/absolute/output/directory` to choose another destination. The defaults are `release/` on Windows and `release/hosts/<target>/` on Unix. Run from the project root.

Each build writes a library and `unicorn-build.json`. The [packager](../../scripts/native_cpu.py) verifies the target, executable header, source pin, patch, recipe and library hashes. The record detects stale build inputs. It is not a digital signature.

## What changed

The [runtime guide](../../docs/runtime.md#native-instruction-limits) explains how the optional block counter preserves the requested instruction limit. The general optimization uses the original counting hook when a callback could redirect execution, the program can modify executable memory, or the engine maps a device.

The PM Anywhere backport has three details specific to this build.

1. The isolated worker CPUs can use the fast path with PM Anywhere's missing-page callbacks. They supply read, write and instruction-fetch pages without running guest code or changing the guest registers. This exception assumes PM Anywhere's page handlers. It is unsuitable for arbitrary callbacks.
2. Before installing the counting hook on x86, the backport flushes cached translations. This version of Unicorn predates automatic invalidation when a hook is added.
3. On Windows, reserving and committing the translation cache together retains PM Anywhere's existing allocation behavior. This change is independent of the counter.

The optional data-page optimization clears the not-dirty TLB flag after the first store to ordinary, non-executable read/write RAM. Executable pages, memory or TLB hooks, and snapshots retain Unicorn's original path. Installing a memory/TLB hook or changing permissions flushes the cached TLB entries first. The recipe currently enables this optimization on Apple silicon only; other native targets and WebAssembly retain their existing behavior. The synthetic [regression harness](../../scripts/test-unicorn-data-tlb.c) checks warmed stores, late hook installation, page permissions, self-modifying code, cross-page protection and memory snapshots.

The private port-hook extension only trusts the exact two installed IN and OUT hook handles, when the host explicitly guarantees they do not redirect registers, stop, or re-enter emulation. Installing another instruction hook revokes the contract. PM Anywhere enables the extension only when requested with `PMANYWHERE_PORT_BLOCK_COUNT=1` and when the loaded native library provides it. All unrelated hooks and executable-memory restrictions remain in effect. See the [synthetic port test](../../scripts/test-unicorn-port-count.c), including warmed translations and accurate stop/resume boundaries.

The inline exit check on native AArch64 emits a load of the exact x86 CPU exit-request sign bit and a conditional branch past the ordinary helper when no exit is requested. A set bit still calls the original helper, retaining its register synchronization and fault/stop recovery. It does not remove checks or change instruction metering. The [synthetic exit test](../../scripts/test-unicorn-inline-exit.c) prints guest state and hook counts for precise limits, code/read/write stop, missing-page and protected-write cases; compare its output between the previous and new engine.

For an A/B comparison, point `PMANYWHERE_UNICORN` at an absolute path to either the built library or the original Unicorn 2.1.4 library. Restart between runs. See the [performance guide](../../docs/performance.md) for the workloads and the [native test](../../runtime/cpu_native_test.go) for the stop and resume check. The WebAssembly engine has [its own build](../../docs/runtime.md#webassembly-cpu).

## Distribution

The native engine and its patch follow Unicorn's [GPLv2 license](COPYING). Keep the upstream notices, including [COPYING.LGPL2](COPYING.LGPL2) and [COPYING_GLIB](COPYING_GLIB). PM Anywhere's package includes the original engine archive and a source archive containing this patch and build scripts. See the [release guide](../../docs/release.md).
