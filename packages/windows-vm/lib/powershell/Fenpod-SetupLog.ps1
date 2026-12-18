#Requires -Version 5.1
<#
.SYNOPSIS
  Timestamped logging for unattended Windows setup (specialize / SetupComplete).

.DESCRIPTION
  Log file default: C:\ProgramData\fenpod\logs\unattended-install.log
  Appends use FileShare.ReadWrite so fenpod-stage.cmd and PowerShell can write safely.
#>

function Get-FenpodUnattendedInstallLogPath {
    [CmdletBinding()]
    param([string]$LogPath)
    if ($LogPath) { return $LogPath }
    return Join-Path $env:ProgramData 'fenpod\logs\unattended-install.log'
}

function Add-FenpodSharedLogLine {
    [CmdletBinding()]
    param(
        [Parameter(Mandatory)][string]$Path,
        [Parameter(Mandatory)][string]$Line
    )
    $dir = Split-Path -Parent $Path
    if ($dir -and -not (Test-Path -LiteralPath $dir)) {
        New-Item -ItemType Directory -Force -Path $dir | Out-Null
    }
    $utf8 = New-Object System.Text.UTF8Encoding $false
    $maxAttempts = 8
    for ($attempt = 0; $attempt -lt $maxAttempts; $attempt++) {
        try {
            $fs = [System.IO.File]::Open(
                $Path,
                [System.IO.FileMode]::Append,
                [System.IO.FileAccess]::Write,
                [System.IO.FileShare]::ReadWrite
            )
            try {
                $sw = New-Object System.IO.StreamWriter($fs, $utf8)
                $sw.WriteLine($Line)
                $sw.Flush()
            }
            finally {
                $fs.Dispose()
            }
            return
        }
        catch {
            if ($attempt -ge ($maxAttempts - 1)) { throw }
            Start-Sleep -Milliseconds (25 * ($attempt + 1))
        }
    }
}

function Write-FenpodSetupLog {
    [CmdletBinding()]
    param(
        [Parameter(Mandatory)][string]$Message,
        [string]$LogPath,
        [ValidateSet('Info', 'Step', 'Ok', 'Warn', 'Err')]
        [string]$Kind = 'Info'
    )
    $path = Get-FenpodUnattendedInstallLogPath -LogPath $LogPath
    $prefix = switch ($Kind) {
        'Step' { 'STEP' }
        'Ok' { 'OK' }
        'Warn' { 'WARN' }
        'Err' { 'ERR' }
        default { 'INFO' }
    }
    $line = '{0} [{1}] {2}' -f (Get-Date -Format o), $prefix, $Message
    Add-FenpodSharedLogLine -Path $path -Line $line
}
