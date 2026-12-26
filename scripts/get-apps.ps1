# Optional local test fixtures. Keep the original archives intact and out of Git.

param([switch]$More, [switch]$Sysbench, [switch]$PMView)

$ErrorActionPreference = 'Stop'
$apps = Join-Path (Split-Path -Parent $PSScriptRoot) 'apps'

if (!(Test-Path -LiteralPath $apps)) {
    New-Item -ItemType Directory -Path $apps | Out-Null
}

function Get-GuestArchive([string]$Url, [string]$Hash) {
    $name = [IO.Path]::GetFileName($Url)
    $target = Join-Path $apps $name
    $source = $target

    if (!(Test-Path -LiteralPath $target)) {
        $source = [IO.Path]::GetTempFileName()

        Invoke-WebRequest -Uri $Url -OutFile $source
    }

    if ((Get-FileHash -LiteralPath $source -Algorithm SHA256).Hash -ne $Hash) {
        throw "Unexpected contents for $name. Check the original download."
    }

    if ($source -ne $target) {
        [IO.File]::Copy($source, $target, $false)
    }

    Write-Output "Verified $target"
}

if ($PMView) {
    Get-GuestArchive 'https://hobbes.os2voice.org/sw/graphics/viewer/old/pmvos2e_323.exe' 'EE4AF351F3A68621E1B77EE7E8DDAF8976555287F5B1B9B9C25614516A690F80'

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

Get-GuestArchive 'https://bratschi.net/zip/bitmap.zip' 'E4E924ED7203DDAFEF034DEC19D245F074AA219AFAA495CB462FE3EAB34F333D'
Get-GuestArchive 'https://bratschi.net/fbrowser/fbrowser.zip' 'EF95CD72851C73615DBFB80E82BD49D7908F3B5BAB8A50FFFEB95FCA491EEAE0'

if ($More) {
    Get-GuestArchive 'https://bratschi.net/edp/edp100.zip' '8AFA64705A0BAA4F8157D6745A2FFE930E5C81059F7BDC56B9DDEB234A4211BF'
    Get-GuestArchive 'https://bratschi.net/edp/edp101b2.zip' '50D653511173B1E19DBD5C34E6CE627369EC6F4B7AA83CDB6815DB6A0285837F'
    Get-GuestArchive 'https://bratschi.net/mixomat/mixom200.zip' '13E88CB8A38B49179281DF0231A4E4479A308ADF1D298128195419F42036F3DF'
    Get-GuestArchive 'https://bratschi.net/zip/dupefinder.zip' '50AE579F05AC97CF8A909114E238943AAEB2412F38BF8DA11999A54257CE9DAF'
    Get-GuestArchive 'https://bratschi.net/zip/pmm2ns.zip' '5EA345FB85FE07CB1614D089E27C620E5761830873E1DAAE391CFF49EB77111B'
}
