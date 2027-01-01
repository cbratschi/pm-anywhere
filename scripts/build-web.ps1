# Package the Go guest runtime and the x86 build of Unicorn.js as static assets.
# The four prepared apps are always available. -Demo adds local SysBench files.

param([switch]$Demo, [switch]$SiteOnly)

$ErrorActionPreference = 'Stop'
$oldOS = $env:GOOS
$oldArch = $env:GOARCH

Push-Location -LiteralPath (Split-Path -Parent $PSScriptRoot)

try {
    $vendor = Join-Path (Get-Location) 'web\vendor'

    if (!(Test-Path -LiteralPath $vendor)) {
        New-Item -ItemType Directory -Path $vendor | Out-Null
    }

    if (!(Test-Path -LiteralPath "$vendor\unicorn_x86.js")) {
        $url = 'https://registry.npmjs.org/@alexaltea/unicorn-js/-/unicorn-js-2.1.4.tgz'
        $archive = Join-Path $vendor 'unicorn-js-2.1.4.tgz'

        Invoke-WebRequest -Uri $url -OutFile $archive

        $expected = 'F071D202289DF08859BBFA0ABE4CFEBC7DE44BD92988AB747C55A937CDFA2C9B'

        if ((Get-FileHash -LiteralPath $archive).Hash -ne $expected) {
            throw 'Unexpected Unicorn.js package'
        }

        tar -xf $archive -C $vendor --strip-components 2 package/dist/unicorn_x86.js

        if ($LASTEXITCODE) {
            throw 'Unicorn.js extraction failed'
        }
    }

    $env:GOOS = 'js'
    $env:GOARCH = 'wasm'

    go build '-buildvcs=false' -trimpath -o web/vendor/pm.wasm ./cmd/wasm

    if ($LASTEXITCODE) {
        throw 'WebAssembly build failed'
    }

    $env:GOOS = $oldOS
    $env:GOARCH = $oldArch

    if ($Demo) {
        go run ./cmd/packweb -demo
    } else {
        go run ./cmd/packweb
    }

    if ($LASTEXITCODE) {
        throw 'Web staging failed'
    }

    if ($SiteOnly) {
        return
    }

    New-Item -ItemType Directory -Path release -Force | Out-Null

    $server = if ($IsWindows -or $env:OS -eq 'Windows_NT') { 'PMAnywhereWeb.exe' } else { 'pmweb' }

    go build -trimpath -o "release/$server" ./cmd/pmweb

    if ($LASTEXITCODE) {
        throw 'Browser launcher build failed'
    }
} finally {
    $env:GOOS = $oldOS
    $env:GOARCH = $oldArch

    Pop-Location
}
