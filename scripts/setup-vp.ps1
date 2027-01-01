# Optional developer shortcut. The examples and browser demo work without it.
# This writes a private cache of the original VP tools and compiled PMApp units.

param(
    [switch]$IDE,
    [string]$Archive,
    [string]$PMApp
)

$ErrorActionPreference = 'Stop'
$root = Split-Path -Parent $PSScriptRoot
$pack = Join-Path $root 'apps\vp21-local.zip'

if (Test-Path -LiteralPath $pack) {
    throw "Local installation already exists at $pack"
}

if (!$Archive) {
    $Archive = Join-Path $root 'web\pascal\vp21b279.zip'
}

$options = @('-prepare', (Resolve-Path -LiteralPath $Archive).Path, '-pack', $pack)

if ($PMApp) {
    $options += @('-pmapp', (Resolve-Path -LiteralPath $PMApp).Path)
}

if ($IDE) {
    $options += '-include-ide'
}

Push-Location -LiteralPath $root

try {
    New-Item -ItemType Directory -Path release, apps -Force | Out-Null

    go build -trimpath -ldflags '-H=windowsgui -X main.windowed=yes' -o release/PMAnywhere.exe ./cmd/pm

    if ($LASTEXITCODE) {
        throw 'Could not build PMAnywhere.exe'
    }

    & "$root\examples\pm.cmd" -vpc @options

    if ($LASTEXITCODE) {
        throw 'Could not prepare the private VP cache'
    }
} finally {
    Pop-Location
}
