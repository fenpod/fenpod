#Requires -Version 5.1
param(
    [Parameter(Mandatory)]
    [string]$Path
)
$ErrorActionPreference = 'Stop'
$errors = $null
$tokens = $null
$null = [System.Management.Automation.Language.Parser]::ParseFile(
    $Path, [ref]$tokens, [ref]$errors)
if (-not $errors) { exit 0 }
foreach ($e in $errors) {
    $line = $e.Extent.StartLineNumber
    $col = $e.Extent.StartColumnNumber
    Write-Output ("{0}:{1}: {2}" -f $line, $col, $e.Message)
}
exit 1
