# Build both Windows launchers and run all tests using the local guest engine.

$ErrorActionPreference = 'Stop'
$root = Split-Path -Parent $PSScriptRoot
$oldLibrary = $env:PMANYWHERE_UNICORN
$oldCgo = $env:CGO_ENABLED

Push-Location -LiteralPath $root

try {
    if (!(Test-Path -LiteralPath "$root\release\unicorn.dll")) {
        throw 'Build the guest CPU first with .\scripts\build-unicorn.ps1'
    }

    & "$PSScriptRoot\build-tk.ps1"

    $env:CGO_ENABLED = '0'
    $env:PMANYWHERE_UNICORN = "$root\release\unicorn.dll"

    go test -count=1 ./...

    if ($LASTEXITCODE) {
        throw 'Tests failed'
    }

    go build -trimpath -o release/vpc.exe ./cmd/vpc

    if ($LASTEXITCODE) {
        throw 'Pascal launcher build failed'
    }

    go build -trimpath -ldflags '-H=windowsgui -X main.windowed=yes' -o release/VPIDE.exe ./cmd/vpc

    if ($LASTEXITCODE) {
        throw 'Virtual Pascal IDE launcher build failed'
    }

    go build -trimpath -o release/pm.exe ./cmd/pm

    if ($LASTEXITCODE) {
        throw 'Console build failed'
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
