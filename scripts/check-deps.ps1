# Check both the module files and the actual package graph. Platform build
# constraints can hide an indirect dependency on a developer's own host.

$ErrorActionPreference = 'Stop'
$oldOS = $env:GOOS
$oldArch = $env:GOARCH
$oldCgo = $env:CGO_ENABLED

Push-Location -LiteralPath (Split-Path -Parent $PSScriptRoot)

try {
    $excluded = '(^|/)purego([ /\t]|$)'

    if (Select-String -Path go.mod, go.sum -Pattern $excluded -Quiet) {
        throw 'Unexpected purego module dependency'
    }

    foreach ($target in 'windows/amd64', 'linux/amd64', 'linux/arm64', 'darwin/amd64', 'darwin/arm64', 'js/wasm') {
        $env:GOOS, $env:GOARCH = $target.Split('/')
        $env:CGO_ENABLED = if ($env:GOOS -in 'windows', 'js') {
            '0'
        } else {
            '1'
        }

        $packages = if ($env:GOOS -eq 'js') {
            @('./cmd/wasm')
        } else {
            @('./cmd/pm', './cmd/vpc', './cmd/pmweb', './cmd/warpfont', './cmd/packweb')
        }

        $deps = go list -mod=readonly -deps $packages

        if ($LASTEXITCODE) {
            throw "Could not inspect $target"
        }

        if ($deps -match $excluded) {
            throw "Unexpected purego dependency for $target"
        }

        Write-Output "$target passed"
    }
} finally {
    $env:GOOS = $oldOS
    $env:GOARCH = $oldArch
    $env:CGO_ENABLED = $oldCgo

    Pop-Location
}
