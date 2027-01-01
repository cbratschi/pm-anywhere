# Build the shared Windows launcher and run all tests using the local guest engine.

$ErrorActionPreference = 'Stop'
$root = Split-Path -Parent $PSScriptRoot
$oldLibrary = $env:PMANYWHERE_UNICORN
$oldCgo = $env:CGO_ENABLED

Push-Location -LiteralPath $root

try {
    & "$PSScriptRoot\build-unicorn.ps1" -IfNeeded

    & "$PSScriptRoot\build-tk.ps1"

    $env:CGO_ENABLED = '0'
    $env:PMANYWHERE_UNICORN = "$root\release\unicorn.dll"

    go test -count=1 ./...

    if ($LASTEXITCODE) {
        throw 'Tests failed'
    }

    go build -trimpath -ldflags '-H=windowsgui -X main.windowed=yes' -o release/PMAnywhere.exe ./cmd/pm

    if ($LASTEXITCODE) {
        throw 'Desktop build failed'
    }
} finally {
    $env:PMANYWHERE_UNICORN = $oldLibrary
    $env:CGO_ENABLED = $oldCgo

    Pop-Location
}
