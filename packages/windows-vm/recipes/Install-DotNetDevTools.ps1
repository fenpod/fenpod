#Requires -Version 5.1
<#
.SYNOPSIS
  Install .NET SDK (and optionally MSVC build tools) via winget when available.

.DESCRIPTION
  Idempotent-ish: skips if dotnet is already on PATH. Windows Server may lack winget;
  the script prints manual install hints and exits 0 when winget is missing (no hard fail).

.PARAMETER SdkPackageId
  winget package id (default Microsoft.DotNet.SDK.8).

.PARAMETER LogPath
  Log file (default %TEMP%\fenpod-install-dotnet.log).
#>
param(
    [string]$SdkPackageId = 'Microsoft.DotNet.SDK.8',
    [string]$LogPath = $(Join-Path $env:TEMP 'fenpod-install-dotnet.log')
)

$FenpodCommon = Join-Path $PSScriptRoot 'Fenpod-RecipeCommon.ps1'
if (Test-Path -LiteralPath $FenpodCommon) {
    . $FenpodCommon
}

Set-StrictMode -Version Latest
$ErrorActionPreference = 'Stop'

function Write-Log([string]$m) {
    if (Get-Command Write-FenpodRecipeLog -ErrorAction SilentlyContinue) {
        Write-FenpodRecipeLog -Message $m -LogPath $LogPath -Kind Info
    }
    else {
        $line = ((Get-Date -Format o).ToString()) + ' ' + $m
        Add-Content -LiteralPath $LogPath -Value $line -Encoding utf8
        Write-Host $m
    }
}

try {
    if (Get-Command Write-FenpodStep -ErrorAction SilentlyContinue) {
        Write-FenpodStep -Message "Install-DotNetDevTools start (SdkPackageId=$SdkPackageId)" -LogPath $LogPath
    }
    else {
        Write-Log "Install-DotNetDevTools start (SdkPackageId=$SdkPackageId)"
    }
    if (Get-Command dotnet -ErrorAction SilentlyContinue) {
        if (Get-Command Write-FenpodOk -ErrorAction SilentlyContinue) {
            Write-FenpodOk -Message 'dotnet already on PATH - skipping winget.' -LogPath $LogPath
        }
        else {
            Write-Log 'dotnet already on PATH - skipping winget.'
        }
        exit 0
    }
    $wg = Get-Command winget.exe -ErrorAction SilentlyContinue
    if (-not $wg) {
        if (Get-Command Write-FenpodWarn -ErrorAction SilentlyContinue) {
            Write-FenpodWarn -Message 'winget not found. Install .NET SDK manually from https://dotnet.microsoft.com/download or install App Installer / winget, then re-run.' -LogPath $LogPath
        }
        else {
            Write-Log 'winget not found. Install .NET SDK manually from https://dotnet.microsoft.com/download or install App Installer / winget, then re-run.'
        }
        exit 0
    }
    Write-Log "winget install --id $SdkPackageId -e --accept-package-agreements --accept-source-agreements"
    & winget.exe install --id $SdkPackageId -e --accept-package-agreements --accept-source-agreements
    if (Get-Command dotnet -ErrorAction SilentlyContinue) {
        dotnet --info
        if (Get-Command Write-FenpodOk -ErrorAction SilentlyContinue) {
            Write-FenpodOk -Message 'Install-DotNetDevTools ok' -LogPath $LogPath
        }
        else {
            Write-Log 'Install-DotNetDevTools ok'
        }
    }
    else {
        if (Get-Command Write-FenpodWarn -ErrorAction SilentlyContinue) {
            Write-FenpodWarn -Message 'winget finished but dotnet not on PATH yet - reboot or open a new session.' -LogPath $LogPath
        }
        else {
            Write-Log 'winget finished but dotnet not on PATH yet - reboot or open a new session.'
        }
    }
    exit 0
}
catch {
    $msg = 'ERR ' + $_.Exception.Message
    if (Get-Command Write-FenpodRecipeLog -ErrorAction SilentlyContinue) {
        Write-FenpodRecipeLog -Message $msg -LogPath $LogPath -Kind Err
    }
    else {
        Write-Log $msg
    }
    exit 1
}
