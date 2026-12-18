#Requires -Version 5.1
$ErrorActionPreference = 'Stop'

$here = Split-Path -Parent $MyInvocation.MyCommand.Path
. (Join-Path $here 'lib\powershell\Fenpod-SetupLog.ps1')
$log = Get-FenpodUnattendedInstallLogPath

try {
    Write-FenpodSetupLog -Message "Stage-FenpodProvisioning start (root=$here)" -LogPath $log -Kind Step

    $metaPath = Join-Path $here 'fenpod-provisioning.json'
    $markerName = '.fenpod-provisioning'
    $dstSeg = 'fenpod'
    if (Test-Path -LiteralPath $metaPath) {
        $meta = Get-Content -LiteralPath $metaPath -Raw -Encoding UTF8 | ConvertFrom-Json
        if ($meta.marker) { $markerName = [string]$meta.marker }
        if ($meta.dir_segment) { $dstSeg = [string]$meta.dir_segment }
    }

    $marker = Join-Path $here $markerName
    if (-not (Test-Path -LiteralPath $marker)) {
        Write-FenpodSetupLog -Message "Marker not found at $marker - run fenpod-stage.cmd from the install DVD root" -LogPath $log -Kind Err
        exit 1
    }

    $dst = Join-Path 'C:\Provisioning' $dstSeg
    Write-FenpodSetupLog -Message "Copy provisioning payload to $dst" -LogPath $log -Kind Step
    New-Item -ItemType Directory -Force -Path $dst -ErrorAction Stop | Out-Null
    if (-not (Test-Path -LiteralPath $dst)) {
        Write-FenpodSetupLog -Message "Cannot create $dst - run fenpod-stage.cmd as Administrator (approve UAC)" -LogPath $log -Kind Err
        exit 1
    }

    $copyNames = @(
        '.fenpod-provisioning',
        'fenpod-provisioning.json',
        'fenpod-setupcomplete.ps1',
        'SetupComplete.cmd',
        'fenpod-stage.cmd',
        'fenpod-enable-rdp.cmd',
        'Stage-FenpodProvisioning.ps1',
        'policy',
        'lib',
        'scripts',
        'catalog',
        'payload',
        'fenpod-qemu-virtio-guest',
        'viostor',
        'NetKVM',
        'fenpod-agent.exe',
        'config.json',
        'token.txt'
    )
    foreach ($name in $copyNames) {
        $src = Join-Path $here $name
        if (-not (Test-Path -LiteralPath $src)) { continue }
        $dest = Join-Path $dst $name
        Copy-Item -LiteralPath $src -Destination $dest -Recurse -Force
    }
    Write-FenpodSetupLog -Message "Copied payload from $here" -LogPath $log -Kind Ok

    $scripts = Join-Path $env:SystemRoot 'Setup\Scripts'
    New-Item -ItemType Directory -Force -Path $scripts -ErrorAction Stop | Out-Null
    $setupCompleteDst = Join-Path $scripts 'SetupComplete.cmd'
    Copy-Item -LiteralPath (Join-Path $here 'SetupComplete.cmd') -Destination $setupCompleteDst -Force -ErrorAction Stop
    Write-FenpodSetupLog -Message ("Installed SetupComplete.cmd at " + $setupCompleteDst) -LogPath $log -Kind Ok
    Write-FenpodSetupLog -Message 'Stage-FenpodProvisioning done' -LogPath $log -Kind Ok
    exit 0
}
catch {
    Write-FenpodSetupLog -Message $_.Exception.Message -LogPath $log -Kind Err
    exit 1
}
