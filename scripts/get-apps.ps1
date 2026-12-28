# Verify or restore bundled originals. Only explicit switches fetch third-party inputs.

param([switch]$More, [switch]$Sysbench, [switch]$PMView, [switch]$Doom)

$ErrorActionPreference = 'Stop'
$apps = Join-Path (Split-Path -Parent $PSScriptRoot) 'apps'

if (!(Test-Path -LiteralPath $apps)) {
    New-Item -ItemType Directory -Path $apps | Out-Null
}

function Get-GuestArchive([string]$Url, [string]$Hash, [switch]$Direct) {
    $noRedirects = 0
    $name = [IO.Path]::GetFileName($Url)
    $target = Join-Path $apps $name
    $source = $target

    try {
        if (!(Test-Path -LiteralPath $target)) {
            $source = [IO.Path]::GetTempFileName()

            if ($Direct) {
                Invoke-WebRequest -Uri $Url -MaximumRedirection $noRedirects -OutFile $source
            } else {
                Invoke-WebRequest -Uri $Url -OutFile $source
            }
        }

        if ((Get-FileHash -LiteralPath $source -Algorithm SHA256).Hash -ne $Hash) {
            throw "Unexpected contents for $name. Check the original download."
        }

        if ($source -ne $target) {
            [IO.File]::Copy($source, $target, $false)
        }

        Write-Output "Verified $target"
    } finally {
        if ($source -ne $target) {
            [IO.File]::Delete($source)
        }
    }
}

if ($Doom) {
    Get-GuestArchive 'https://ecsoft2.org/system/files/repository/dmos219s.zip' 'CB2F8EF6E806DC7B05D156C5F0A148966E5D49E4B4B6E990FD654238F4BC81D5' -Direct

    if (!$More -and !$Sysbench -and !$PMView) {
        return
    }
}

if ($PMView) {
    # Both archives must contain the same unmodified English trial installer.
    $trialHash = 'EE4AF351F3A68621E1B77EE7E8DDAF8976555287F5B1B9B9C25614516A690F80'

    try {
        Get-GuestArchive 'https://hobbes.os2voice.org/sw/graphics/viewer/old/pmvos2e_323.exe' $trialHash
    } catch {
        if (Test-Path -LiteralPath (Join-Path $apps 'pmvos2e_323.exe')) {
            throw
        }

        Get-GuestArchive 'https://www.os2site.com/sw/graphics/viewer/old/pmvos2e_323.exe' $trialHash
    }

    if (!$More -and !$Sysbench) {
        return
    }
}

if ($Sysbench) {
    Get-GuestArchive 'https://hobbes.os2voice.org/sw/util/benchmark/sysb095d.zip' 'C817D9B439001D6EC938807301D4432D10ED62BC3383AE214EFD982D3EB2F054'

    if (!$More) {
        return
    }
}

$catalog = Get-Content -Raw -LiteralPath (Join-Path $PSScriptRoot 'bundled-apps.json') | ConvertFrom-Json

foreach ($entry in $catalog.PSObject.Properties) {
    if ($More -or $entry.Name -in @('bitmap.zip', 'fbrowser.zip', 'edp101b2.zip', 'mixom200.zip')) {
        Get-GuestArchive $entry.Value.url $entry.Value.sha256
    }
}
