# Stage only the native Windows x64 Tcl/Tk payload. The source archive is a
# build input. Its Go bindings and their modules are never part of the build.

$ErrorActionPreference = 'Stop'
$root = Split-Path -Parent $PSScriptRoot
$dest = Join-Path $root 'release\tk'
$source = go mod download -json modernc.org/tk9.0@v1.80.4 | ConvertFrom-Json

if ($LASTEXITCODE -or $source.Sum -ne 'h1:TtaAAsRwmt3jGDXU1m0pu6jKnQoqqFkAMkYOn+RpeRw=') {
    throw 'Unexpected Tcl/Tk distribution'
}

$assets = Join-Path $source.Dir 'embed/windows/amd64'
$lib = Join-Path $assets 'lib.zip'
$scripts = Join-Path $assets 'tcl_library.zip'

if ((Get-FileHash -LiteralPath $lib).Hash -ne '549E84FD1080682E95A6CAA3FCE674F248568A5B9DDA1D7C5BBCBD9FC4B8B9B9' -or
    (Get-FileHash -LiteralPath $scripts).Hash -ne '830D41DD1FC2D9167F51885FE42D1780484CDE1802768E45AE228E364A1C5045') {
    throw 'Tcl/Tk asset checksum mismatch'
}

Add-Type -AssemblyName System.IO.Compression.FileSystem

New-Item -ItemType Directory -Path $dest -Force | Out-Null

# Leave identical files untouched so builds also work with an open window.
function Write-ToolkitAsset([string]$name, [byte[]]$bytes) {
    $file = Join-Path $dest $name

    if (Test-Path -LiteralPath $file) {
        $sha = [System.Security.Cryptography.SHA256]::Create()

        try {
            $hash = [BitConverter]::ToString($sha.ComputeHash($bytes)).Replace('-', '')
        } finally {
            $sha.Dispose()
        }

        if ((Get-FileHash -LiteralPath $file).Hash -eq $hash) {
            return
        }

        throw "Unexpected existing toolkit file $file. Move it aside before rebuilding."
    }

    [IO.File]::WriteAllBytes($file, $bytes)
}

$zip = [IO.Compression.ZipFile]::OpenRead($lib)

try {
    foreach ($name in @('tcl90.dll', 'tcl9tk90.dll', 'libtommath.dll', 'zlib1.dll', 'libtk9.0.3.zip')) {
        $stream = $zip.GetEntry($name).Open()
        $memory = [IO.MemoryStream]::new()

        try {
            $stream.CopyTo($memory)
            Write-ToolkitAsset $name $memory.ToArray()
        } finally {
            $stream.Dispose()
            $memory.Dispose()
        }
    }
} finally {
    $zip.Dispose()
}

Write-ToolkitAsset 'tcl_library.zip' ([IO.File]::ReadAllBytes($scripts))
Write-ToolkitAsset 'distribution-license.txt' ([IO.File]::ReadAllBytes((Join-Path $source.Dir 'LICENSE')))

Write-Output "Tcl/Tk ready in $dest"
