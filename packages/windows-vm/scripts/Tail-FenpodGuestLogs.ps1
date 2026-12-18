#Requires -Version 5.1
<#
.SYNOPSIS
  Tail Fenpod guest log files (install logs, progress mirror, provisioning).

.DESCRIPTION
  Progress is mirrored locally even when the host receives HTTP POSTs:
    C:\ProgramData\fenpod\logs\fenpod-progress.log
    C:\ProgramData\fenpod\progress\guest-to-host.jsonl

  Guest (RDP):  .\Tail-FenpodGuestLogs.ps1 -All -Follow
  Host (fenpod-agent): fenpod guest-logs --all --follow

.EXAMPLE
  .\Tail-FenpodGuestLogs.ps1 -All -Follow

.EXAMPLE
  .\Tail-FenpodGuestLogs.ps1 -Name guest-url-catalog.log -Lines 80
#>
param(
    [string]$Name = 'guest-url-catalog.log',
    [int]$Lines = 40,
    [switch]$Follow,
    [switch]$List,
    [switch]$All
)

Set-StrictMode -Version Latest
$ErrorActionPreference = 'Stop'

$LogRoot = 'C:\ProgramData\fenpod\logs'
$ProgressRoot = 'C:\ProgramData\fenpod\progress'
$ProvSetupLog = 'C:\Provisioning\fenpod\setupcomplete.log'

function Get-FenpodGuestLogFiles {
    $files = [System.Collections.Generic.List[System.IO.FileInfo]]::new()
    if (Test-Path -LiteralPath $LogRoot) {
        foreach ($item in Get-ChildItem -LiteralPath $LogRoot -Filter '*.log' -File) {
            [void]$files.Add($item)
        }
    }
    $jsonl = Join-Path $ProgressRoot 'guest-to-host.jsonl'
    if (Test-Path -LiteralPath $jsonl) {
        [void]$files.Add((Get-Item -LiteralPath $jsonl))
    }
    if (Test-Path -LiteralPath $ProvSetupLog) {
        [void]$files.Add((Get-Item -LiteralPath $ProvSetupLog))
    }
    $setupMirror = Join-Path $LogRoot 'setupcomplete.log'
    if (Test-Path -LiteralPath $setupMirror) {
        $existing = @($files | ForEach-Object { $_.FullName })
        if ($existing -notcontains $setupMirror) {
            [void]$files.Add((Get-Item -LiteralPath $setupMirror))
        }
    }
    return @($files | Sort-Object LastWriteTime -Descending)
}

function Show-FenpodLogTail {
    param(
        [Parameter(Mandatory = $true)][System.IO.FileInfo]$File,
        [int]$LineCount
    )
    Write-Host ''
    Write-Host "=== $($File.FullName) ===" -ForegroundColor Cyan
    if ($File.Length -eq 0) {
        Write-Host '(empty)'
        return
    }
    Get-Content -LiteralPath $File.FullName -Tail $LineCount -ErrorAction SilentlyContinue
}

function Follow-FenpodGuestLogs {
    param(
        [Parameter(Mandatory = $true)][System.IO.FileInfo[]]$Files,
        [int]$LineCount
    )
    $watchers = @{}
    foreach ($file in $Files) {
        Show-FenpodLogTail -File $file -LineCount $LineCount
        $watchers[$file.FullName] = $file.Length
    }
    Write-Host ''
    Write-Host 'Following all logs (Ctrl+C to stop)...' -ForegroundColor DarkGray
    while ($true) {
        Start-Sleep -Milliseconds 750
        foreach ($file in $Files) {
            if (-not (Test-Path -LiteralPath $file.FullName)) {
                continue
            }
            $current = Get-Item -LiteralPath $file.FullName
            if ($current.Length -le $watchers[$file.FullName]) {
                continue
            }
            try {
                $stream = [System.IO.File]::Open(
                    $file.FullName,
                    [System.IO.FileMode]::Open,
                    [System.IO.FileAccess]::Read,
                    [System.IO.FileShare]::ReadWrite
                )
                $stream.Seek($watchers[$file.FullName], [System.IO.SeekOrigin]::Begin) | Out-Null
                $reader = New-Object System.IO.StreamReader($stream)
                while (-not $reader.EndOfStream) {
                    $line = $reader.ReadLine()
                    if ($null -eq $line) { break }
                    if (-not $line.Trim()) { continue }
                    Write-Host ("[{0}] {1}" -f $file.Name, $line)
                }
                $watchers[$file.FullName] = $stream.Length
                $reader.Close()
                $stream.Close()
            }
            catch {
                $watchers[$file.FullName] = $current.Length
            }
        }
    }
}

if ($List) {
    $files = @(Get-FenpodGuestLogFiles)
    if ($files.Count -eq 0) {
        Write-Host "No log files under $LogRoot or $ProgressRoot" -ForegroundColor Yellow
        exit 1
    }
    $files | Format-Table Name, @{Label='KB'; Expression={[math]::Round($_.Length / 1KB, 1)}}, LastWriteTime, Directory -AutoSize
    exit 0
}

if ($All) {
    $files = @(Get-FenpodGuestLogFiles)
    if ($files.Count -eq 0) {
        Write-Host "No Fenpod log files found under $LogRoot" -ForegroundColor Yellow
        exit 1
    }
    if ($Follow) {
        Follow-FenpodGuestLogs -Files $files -LineCount $Lines
    }
    else {
        foreach ($file in $files) {
            Show-FenpodLogTail -File $file -LineCount $Lines
        }
    }
    exit 0
}

$path = Join-Path $LogRoot $Name
if (-not (Test-Path -LiteralPath $path)) {
    if ($Name -eq 'guest-to-host.jsonl') {
        $path = Join-Path $ProgressRoot $Name
    }
}
if (-not (Test-Path -LiteralPath $path)) {
    Write-Host "No log file yet: $path" -ForegroundColor Yellow
    Write-Host ''
    Write-Host 'Available logs (use -List or -All):'
    Get-FenpodGuestLogFiles | ForEach-Object { Write-Host ('  ' + $_.Name) }
    exit 1
}

Write-Host "=== $path ===" -ForegroundColor Cyan
if ($Follow) {
    Get-Content -LiteralPath $path -Tail $Lines -Wait
}
else {
    Get-Content -LiteralPath $path -Tail $Lines
}
