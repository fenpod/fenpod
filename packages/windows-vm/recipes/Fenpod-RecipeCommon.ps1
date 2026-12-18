#Requires -Version 5.1
<#
.SYNOPSIS
  Shared helpers for fenpod guest recipes: timestamped file log + coloured console.

.DESCRIPTION
  Dot-source from a recipe in this folder:
    . (Join-Path $PSScriptRoot 'Fenpod-RecipeCommon.ps1')
  Output is still plain text for host transcripts; colour applies in an interactive guest console.
#>

function Write-FenpodRecipeLog {
    param(
        [Parameter(Mandatory)][string]$Message,
        [Parameter(Mandatory)][string]$LogPath,
        [ValidateSet('Info', 'Step', 'Ok', 'Warn', 'Err')]
        [string]$Kind = 'Info'
    )
    $line = (Get-Date -Format o).ToString() + ' ' + $Message
    if ($LogPath) {
        Add-Content -LiteralPath $LogPath -Value $line -Encoding utf8
    }
    $tagColor = switch ($Kind) {
        'Step' { 'Cyan' }
        'Ok' { 'Green' }
        'Warn' { 'Yellow' }
        'Err' { 'Red' }
        default { 'DarkGray' }
    }
    $msgColor = switch ($Kind) {
        'Step' { 'White' }
        'Ok' { 'Gray' }
        'Warn' { 'White' }
        'Err' { 'White' }
        default { 'Gray' }
    }
    Write-Host '[fenpod] ' -NoNewline -ForegroundColor $tagColor
    Write-Host $Message -ForegroundColor $msgColor
}

function Write-FenpodStep {
    param(
        [Parameter(Mandatory)][string]$Message,
        [Parameter(Mandatory)][string]$LogPath
    )
    Write-FenpodRecipeLog -Message $Message -LogPath $LogPath -Kind Step
}

function Write-FenpodOk {
    param(
        [Parameter(Mandatory)][string]$Message,
        [Parameter(Mandatory)][string]$LogPath
    )
    Write-FenpodRecipeLog -Message $Message -LogPath $LogPath -Kind Ok
}

function Write-FenpodWarn {
    param(
        [Parameter(Mandatory)][string]$Message,
        [Parameter(Mandatory)][string]$LogPath
    )
    Write-FenpodRecipeLog -Message $Message -LogPath $LogPath -Kind Warn
}
