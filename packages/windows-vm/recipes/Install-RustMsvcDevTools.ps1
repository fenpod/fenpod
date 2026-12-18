#Requires -Version 5.1
<#
.SYNOPSIS
  Set Rust stable-msvc via rustup when rustup is installed; document MSVC prerequisite.

.DESCRIPTION
  Does not silently install multi-GB Visual Studio Build Tools (use winget or Microsoft's
  installer interactively when MSVC is missing). If rustup is absent, prints bootstrap URL.

.PARAMETER LogPath
  Log file (default %TEMP%\fenpod-install-rust.log).
#>
param(
    [string]$LogPath = $(Join-Path $env:TEMP 'fenpod-install-rust.log')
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
        Write-FenpodStep -Message 'Install-RustMsvcDevTools start' -LogPath $LogPath
    }
    else {
        Write-Log 'Install-RustMsvcDevTools start'
    }
    if (-not (Get-Command rustup.exe -ErrorAction SilentlyContinue)) {
        if (Get-Command Write-FenpodWarn -ErrorAction SilentlyContinue) {
            Write-FenpodWarn -Message 'rustup not on PATH. Run https://win.rustup.rs/ (or arm64 build) then re-run. For MSVC ABI, install VS Build Tools with C++ workload first.' -LogPath $LogPath
        }
        else {
            Write-Log 'rustup not on PATH. Run https://win.rustup.rs/ (or arm64 build) then re-run. For MSVC ABI, install VS Build Tools with C++ workload first.'
        }
        exit 0
    }
    Write-Log 'rustup default stable-msvc'
    & rustup.exe default stable-msvc 2>&1 | ForEach-Object { Write-Log $_ }
    & rustup.exe component add rustfmt clippy 2>$null
    if (Get-Command rustc.exe -ErrorAction SilentlyContinue) { & rustc.exe -V }
    if (Get-Command cargo.exe -ErrorAction SilentlyContinue) { & cargo.exe -V }
    if (Get-Command Write-FenpodOk -ErrorAction SilentlyContinue) {
        Write-FenpodOk -Message 'Install-RustMsvcDevTools ok (if link errors occur, install MSVC Build Tools).' -LogPath $LogPath
    }
    else {
        Write-Log 'Install-RustMsvcDevTools ok (if link errors occur, install MSVC Build Tools).'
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
