# Build an x86-only Unicorn DLL with eager Windows translation-cache allocation.
# Run with PowerShell from a Visual Studio x64 developer environment.

param(
    [string]$SourceZip,
    [string]$CMake = 'cmake'
)

$ErrorActionPreference = 'Stop'
$root = Split-Path -Parent $PSScriptRoot
$work = Join-Path ([IO.Path]::GetTempPath()) ("pm-anywhere-unicorn-" + [guid]::NewGuid())

New-Item -ItemType Directory -Path $work | Out-Null

if (!$SourceZip) {
    $SourceZip = Join-Path $work 'source.zip'

    Invoke-WebRequest 'https://codeload.github.com/unicorn-engine/unicorn/zip/refs/tags/2.1.4' -OutFile $SourceZip
}

$expected = '787A4B46AD5DF58F1EEC11343C55B163779DF32DBE9E7D9D0F99967F34A1FF79'

if ((Get-FileHash -LiteralPath $SourceZip -Algorithm SHA256).Hash -ne $expected) {
    throw 'Unexpected Unicorn source archive. Check the 2.1.4 release hash.'
}

Expand-Archive -LiteralPath $SourceZip -DestinationPath $work

$source = Join-Path $work 'unicorn-2.1.4'
$build = Join-Path $work 'build'
$file = Join-Path $source 'qemu\accel\tcg\translate-all.c'
$code = [IO.File]::ReadAllText($file)
$before = 'VirtualAlloc(NULL, size, MEM_RESERVE, PAGE_EXECUTE_READWRITE)'
$after = 'VirtualAlloc(NULL, size, MEM_RESERVE | MEM_COMMIT, PAGE_EXECUTE_READWRITE)'

if (!$code.Contains($before)) {
    throw 'Unexpected Windows allocation code'
}

[IO.File]::WriteAllText($file, $code.Replace($before, $after))

# MSVC expands __FILE__ in Unicorn's assertion macros even in release builds.
# Keep line numbers and source-relative filenames in the temporary build tree.
$units = Get-ChildItem -LiteralPath $source -Recurse -File | Where-Object Extension -In '.c', '.h'

foreach ($unit in $units) {
    $relative = $unit.FullName.Substring($source.Length + 1).Replace('\', '/')
    $contents = [IO.File]::ReadAllText($unit.FullName)

    [IO.File]::WriteAllText($unit.FullName, "#line 1 `"$relative`"`n" + $contents)
}

& $CMake -S $source -B $build -A x64 -DUNICORN_ARCH=x86 -DUNICORN_BUILD_TESTS=OFF -DBUILD_SHARED_LIBS=ON '-DCMAKE_POLICY_VERSION_MINIMUM=3.5'

if ($LASTEXITCODE) {
    throw 'CMake configuration failed'
}

& $CMake --build $build --config Release --target unicorn --parallel 6

if ($LASTEXITCODE) {
    throw 'Unicorn compilation failed'
}

New-Item -ItemType Directory -Path "$root\release" -Force | Out-Null

Copy-Item -LiteralPath "$build\Release\unicorn.dll" -Destination "$root\release\unicorn.dll" -Force

Write-Output "Unicorn built from $source"
