# Build the x86-only Unicorn DLL from the shared native build recipe.
# Run with PowerShell from a Visual Studio x64 developer environment.

param(
    [string]$SourceZip,
    [string]$CMake = 'cmake',
    [switch]$IfNeeded
)

$ErrorActionPreference = 'Stop'
$root = Split-Path -Parent $PSScriptRoot
$recipe = Join-Path $PSScriptRoot 'build-unicorn.cmake'
$metadata = Join-Path $root 'release\unicorn-build.json'
$library = Join-Path $root 'release\unicorn.dll'
$inputs = Get-Content -LiteralPath "$root\third_party\unicorn\native.json" -Raw | ConvertFrom-Json
$patch = Join-Path $root "third_party\unicorn\$($inputs.version)-native.patch"

if ($IfNeeded -and !$SourceZip -and (Test-Path -LiteralPath $metadata) -and (Test-Path -LiteralPath $library)) {
    $built = Get-Content -LiteralPath $metadata -Raw | ConvertFrom-Json

    if ($built.target -eq 'windows-amd64' -and
        $built.version -eq $inputs.version -and
        $built.source_sha256 -eq $inputs.sha256 -and
        $built.patch_sha256 -eq (Get-FileHash -LiteralPath $patch).Hash -and
        $built.recipe_sha256 -eq (Get-FileHash -LiteralPath $recipe).Hash -and
        $built.library_sha256 -eq (Get-FileHash -LiteralPath $library).Hash) {
        return
    }
}

$arguments = @('-DPM_TARGET=windows-amd64')

if ($SourceZip) {
    $arguments += "-DPM_SOURCE_ZIP=$((Resolve-Path -LiteralPath $SourceZip).Path)"
}

& $CMake @arguments -P $recipe

if ($LASTEXITCODE) {
    throw 'Unicorn build failed'
}
