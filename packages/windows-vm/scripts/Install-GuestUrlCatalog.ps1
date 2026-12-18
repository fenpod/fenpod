#Requires -Version 5.1
<#
.SYNOPSIS
  Download and silently install artifacts listed in a guest URL catalog manifest (JSON).

.PARAMETER ManifestPath
  Path to guest-url-catalog v1 JSON on the guest (copied via catalog copy[] or materialized inline).

.PARAMETER StagingDir
  Directory for downloaded installers (default C:\ProgramData\fenpod\url-catalog-staging).

.PARAMETER SkipSha256
  Skip SHA-256 verification when manifest omits hashes or verification fails on old files.

.NOTES
  Manifest schema: packages/fenpod/share/schema/guest-url-catalog-v1.schema.json
  Catalog provider: guest_url_catalog
#>
param(
    [Parameter(Mandatory = $true)]
    [string]$ManifestPath,
    [string]$StagingDir = 'C:\ProgramData\fenpod\url-catalog-staging',
    [switch]$SkipSha256,
    [string]$ProgressDir = '',
    [string]$RunId = '',
    [int]$Step = 0,
    [int]$Total = 0,
    [string]$PackageId = ''
)

Set-ExecutionPolicy -Scope Process -ExecutionPolicy Bypass -Force -ErrorAction SilentlyContinue
$ErrorActionPreference = 'Stop'
# Invoke-WebRequest renders a progress bar per chunk in Windows PowerShell 5.1, which
# throttles downloads to ~1 MB/s even with no console attached.
$ProgressPreference = 'SilentlyContinue'

$script:GuestUrlCatalogLogPath = Join-Path 'C:\ProgramData\fenpod\logs' 'guest-url-catalog.log'
function Write-LogEarly([string]$Message) {
    $line = ((Get-Date -Format o).ToString()) + ' ' + $Message
    Write-Host $line
    try {
        $logDir = Split-Path -Parent $script:GuestUrlCatalogLogPath
        if (-not (Test-Path -LiteralPath $logDir)) {
            New-Item -ItemType Directory -Path $logDir -Force | Out-Null
        }
        Add-Content -LiteralPath $script:GuestUrlCatalogLogPath -Value $line -Encoding utf8
    }
    catch { }
}
Write-LogEarly 'Install-GuestUrlCatalog.ps1 process start'

$unattended = Join-Path 'C:\ProgramData\fenpod' 'lib\powershell\Fenpod-UnattendedInstall.ps1'
if (Test-Path -LiteralPath $unattended) {
    . $unattended
}

$progressLib = Join-Path 'C:\ProgramData\fenpod' 'lib\powershell\Fenpod-Progress.ps1'
if (-not (Test-Path -LiteralPath $progressLib)) {
    $progressLib = Join-Path $PSScriptRoot '..\lib\powershell\Fenpod-Progress.ps1'
}
if (Test-Path -LiteralPath $progressLib) {
    . $progressLib
    Initialize-FenpodProgress -ProgressDir $ProgressDir -RunId $RunId -Step $Step -Total $Total `
        -PackageId $(if ($PackageId) { $PackageId } else { 'guest_url_catalog' }) -Provider 'guest_url_catalog'
}
# Fenpod-Progress.ps1 aliases Send-FenpodProgress -> Send-FenpodProgressEvent (no -ItemStep).
Remove-Item -Path alias:Send-FenpodProgress -Force -ErrorAction SilentlyContinue

trap {
    if (Get-Command Send-FenpodProgressError -ErrorAction SilentlyContinue) {
        Send-FenpodProgressError -ErrorRecord $_ -Context 'guest-url-catalog' -Operation 'trap'
    }
    elseif (Get-Command Send-FenpodProgress -ErrorAction SilentlyContinue) {
        Send-FenpodProgress -Status error -Message $_.Exception.Message
    }
    exit 1
}


function Get-CatalogItemOptionalString {
    param(
        [Parameter(Mandatory = $true)]$Item,
        [Parameter(Mandatory = $true)][string]$Name
    )
    if ($null -eq $Item -or $null -eq $Item.PSObject) { return '' }
    if ($Item.PSObject.Properties.Name -contains $Name) {
        return [string]$Item.$Name
    }
    return ''
}

function Test-CatalogItemProperty {
    param(
        [Parameter(Mandatory = $true)]$Item,
        [Parameter(Mandatory = $true)][string]$Name
    )
    return ($null -ne $Item -and $null -ne $Item.PSObject -and ($Item.PSObject.Properties.Name -contains $Name))
}

function Write-Log([string]$Message) {
    $line = ((Get-Date -Format o).ToString()) + ' ' + $Message
    Write-Host $line
    try {
        $logDir = Split-Path -Parent $script:GuestUrlCatalogLogPath
        if (-not (Test-Path -LiteralPath $logDir)) {
            New-Item -ItemType Directory -Path $logDir -Force | Out-Null
        }
        Add-Content -LiteralPath $script:GuestUrlCatalogLogPath -Value $line -Encoding utf8
    }
    catch {
        # File log is best-effort; guest job stdout remains the primary stream.
    }
}

function Send-FenpodProgress {
    param(
        [Parameter(Mandatory = $true)]
        [ValidateSet('running', 'ok', 'error', 'skipped')]
        [string]$Status,
        [Parameter(Mandatory = $true)]
        [string]$Message,
        [int]$ItemStep = -1,
        [int]$ItemTotal = -1
    )
    $pkg = if ($PackageId) { $PackageId } else { 'guest_url_catalog' }
    if (Get-Command Send-FenpodProgressItem -ErrorAction SilentlyContinue) {
        try {
            Send-FenpodProgressItem `
                -Status $Status -Message $Message `
                -ItemStep $(if ($ItemStep -ge 0) { $ItemStep } else { $Step }) `
                -ItemTotal $(if ($ItemTotal -ge 0) { $ItemTotal } else { $Total }) `
                -PackageId $pkg -Provider 'guest_url_catalog' `
                -ProgressDir $ProgressDir -RunId $RunId -Phase 'guest-url-catalog'
            return
        }
        catch { }
    }
    if (-not $ProgressDir -or -not $RunId) { return }
    $helper = Join-Path $PSScriptRoot 'Write-FenpodProgress.ps1'
    if (-not (Test-Path -LiteralPath $helper)) { return }
    $stepVal = if ($ItemStep -ge 0) { $ItemStep } else { $Step }
    $totalVal = if ($ItemTotal -ge 0) { $ItemTotal } else { $Total }
    try {
        & $helper -ProgressDir $ProgressDir -RunId $RunId -Step $stepVal -Total $totalVal `
            -PackageId $pkg -Provider 'guest_url_catalog' -Status $Status -Message $Message `
            -Phase 'guest-url-catalog'
    }
    catch { }
}



$script:FenpodItemDeadline = $null

function Get-FenpodTimeoutSec {
    param(
        [Parameter(Mandatory = $true)][string]$EnvVar,
        [Parameter(Mandatory = $true)][int]$DefaultSec
    )
    $entry = Get-Item -Path "Env:$EnvVar" -ErrorAction SilentlyContinue
    if (-not $entry) { return $DefaultSec }
    $raw = [string]$entry.Value
    if (-not $raw) { return $DefaultSec }
    $parsed = 0
    if ([int]::TryParse($raw, [ref]$parsed) -and $parsed -gt 0) {
        return $parsed
    }
    return $DefaultSec
}

function Set-FenpodItemDeadline {
    param([Parameter(Mandatory = $true)][int]$TimeoutSec)
    $script:FenpodItemDeadline = (Get-Date).AddSeconds($TimeoutSec)
}

function Get-FenpodRemainingItemSec {
    if (-not $script:FenpodItemDeadline) { return [int]::MaxValue }
    $rem = ($script:FenpodItemDeadline - (Get-Date)).TotalSeconds
    if ($rem -le 0) { return 0 }
    return [int][Math]::Ceiling($rem)
}

function Assert-FenpodItemDeadline {
    param(
        [Parameter(Mandatory = $true)][string]$Operation,
        [Parameter(Mandatory = $true)][string]$Label
    )
    if ((Get-FenpodRemainingItemSec) -le 0) {
        throw "item timeout after ${Operation} for $Label"
    }
}

function Get-FenpodBoundedTimeoutSec {
    param(
        [Parameter(Mandatory = $true)][string]$EnvVar,
        [Parameter(Mandatory = $true)][int]$DefaultSec
    )
    $configured = Get-FenpodTimeoutSec -EnvVar $EnvVar -DefaultSec $DefaultSec
    $remaining = Get-FenpodRemainingItemSec
    if ($remaining -le 0) { return 1 }
    return [Math]::Min($configured, $remaining)
}

function Wait-FenpodProcessExit {
    param(
        [Parameter(Mandatory = $true)][System.Diagnostics.Process]$Process,
        [Parameter(Mandatory = $true)][int]$TimeoutSec
    )
    if (-not $Process.WaitForExit($TimeoutSec * 1000)) {
        try { $Process.Kill() } catch { }
        throw "process still running after ${TimeoutSec}s (pid $($Process.Id))"
    }
    return $Process.ExitCode
}

function Get-Sha256Hex([string]$Path) {
    $h = Get-FileHash -LiteralPath $Path -Algorithm SHA256
    return $h.Hash.ToLowerInvariant()
}

function Get-StagingSidecarPath {
    param([string]$StagingDir, [string]$Id)
    Join-Path $StagingDir (".fenpod-staged-$Id.json")
}

function Read-StagingSidecar {
    param([string]$Path)
    if (-not (Test-Path -LiteralPath $Path)) { return $null }
    try {
        return Get-Content -LiteralPath $Path -Raw -Encoding UTF8 | ConvertFrom-Json
    }
    catch {
        return $null
    }
}

function Write-StagingSidecar {
    param(
        [string]$StagingDir,
        [string]$Id,
        [string]$Filename,
        [long]$Bytes,
        [string]$Sha256 = ''
    )
    $doc = [ordered]@{
        id       = $Id
        filename = $Filename
        bytes    = $Bytes
        saved_at = (Get-Date -Format o)
    }
    if ($Sha256) { $doc.sha256 = $Sha256 }
    $path = Get-StagingSidecarPath -StagingDir $StagingDir -Id $Id
    ($doc | ConvertTo-Json -Compress) | Set-Content -LiteralPath $path -Encoding UTF8
}

function Test-StagedFileValid {
    param(
        [Parameter(Mandatory = $true)][string]$Path,
        $Item,
        [switch]$SkipSha256
    )
    if (-not (Test-Path -LiteralPath $Path)) { return $false }
    $len = (Get-Item -LiteralPath $Path).Length
    if ($len -lt 1024) { return $false }
    if ((Get-CatalogItemOptionalString -Item $Item -Name 'sha256') -and -not $SkipSha256) {
        $hex = Get-Sha256Hex $Path
        $want = (Get-CatalogItemOptionalString -Item $Item -Name 'sha256').ToLowerInvariant()
        if ($hex -ne $want) { return $false }
    }
    return $true
}

function Resolve-ExistingStagedFile {
    param(
        [Parameter(Mandatory = $true)]$Item,
        [Parameter(Mandatory = $true)][string]$StagingDir
    )
    $itemFilename = Get-CatalogItemOptionalString -Item $Item -Name 'filename'
    if ($itemFilename) {
        $dest = Join-Path $StagingDir $itemFilename
        if (Test-Path -LiteralPath $dest) { return $dest }
    }
    $id = Get-CatalogItemOptionalString -Item $Item -Name 'id'
    if ($id) {
        $sidecar = Read-StagingSidecar (Get-StagingSidecarPath -StagingDir $StagingDir -Id $id)
        if ($sidecar -and $sidecar.filename) {
            $dest = Join-Path $StagingDir ([string]$sidecar.filename)
            if (Test-Path -LiteralPath $dest) { return $dest }
        }
        $glob = "${id}Validator*_*.exe"
        $hit = Get-ChildItem -LiteralPath $StagingDir -Filter $glob -File -ErrorAction SilentlyContinue |
            Select-Object -First 1
        if ($hit) { return $hit.FullName }
    }
    return $null
}


function Invoke-WebRequestWithDeadline {
    param(
        [Parameter(Mandatory = $true)][string]$Uri,
        [Parameter(Mandatory = $true)][int]$TimeoutSec,
        [string]$OutFile = '',
        [string]$UserAgent = ''
    )
    $job = Start-Job -ArgumentList @($Uri, $OutFile, $UserAgent, $TimeoutSec) -ScriptBlock {
        param($u, $out, $ua, $t)
        $sp = @{ Uri = $u; UseBasicParsing = $true; TimeoutSec = $t }
        if ($ua) { $sp['UserAgent'] = $ua }
        if ($out) { $sp['OutFile'] = $out; Invoke-WebRequest @sp | Out-Null }
        else { return (Invoke-WebRequest @sp).Content }
    }
    if (-not (Wait-Job -Job $job -Timeout $TimeoutSec)) {
        Stop-Job -Job $job -Force -ErrorAction SilentlyContinue
        Remove-Job -Job $job -Force -ErrorAction SilentlyContinue
        throw "HTTP request timeout after ${TimeoutSec}s: $Uri"
    }
    try {
        $result = Receive-Job -Job $job -ErrorAction Stop
        if ($OutFile) { return }
        return $result
    }
    finally {
        Remove-Job -Job $job -Force -ErrorAction SilentlyContinue
    }
}

function Invoke-DownloadUrl {
    param(
        [Parameter(Mandatory = $true)][string]$Url,
        [Parameter(Mandatory = $true)][string]$Dest,
        [string]$UserAgent
    )
    $ua = if ($UserAgent) { $UserAgent } else { 'Mozilla/5.0 (compatible; fenpod-guest-url-catalog/1.0)' }
    $timeoutSec = Get-FenpodBoundedTimeoutSec -EnvVar 'FENPOD_GUEST_URL_CATALOG_DOWNLOAD_TIMEOUT_SEC' -DefaultSec 900
    Write-Log ('GET ' + $Url + ' (timeout ' + $timeoutSec + 's)')
    Invoke-WebRequestWithDeadline -Uri $Url -OutFile $Dest -UserAgent $ua -TimeoutSec $timeoutSec
}


function Get-ArtifactHttpBase {
    $raw = $env:FENPOD_ARTIFACT_HTTP_BASE
    if ($raw) { return $raw.Trim().TrimEnd('/') }
    if ($env:FENPOD_HOST_MIRROR -eq '0') { return '' }
    $hostAddr = if ($env:FENPOD_ARTIFACT_HTTP_GUEST_HOST) { $env:FENPOD_ARTIFACT_HTTP_GUEST_HOST.Trim() } else { '10.0.2.2' }
    $port = if ($env:FENPOD_ARTIFACT_HTTP_PORT) { $env:FENPOD_ARTIFACT_HTTP_PORT.Trim() } else { '18765' }
    return "http://${hostAddr}:${port}"
}

$script:MirrorIndexDoc = $null
function Get-HostMirrorIndex {
    if ($null -ne $script:MirrorIndexDoc) { return $script:MirrorIndexDoc }
    if ($env:FENPOD_HOST_MIRROR -eq '0') { return $null }
    $base = Get-ArtifactHttpBase
    if (-not $base) { return $null }
    try {
        $timeoutSec = Get-FenpodBoundedTimeoutSec -EnvVar 'FENPOD_GUEST_URL_CATALOG_DISCOVER_TIMEOUT_SEC' -DefaultSec 60
        $json = Invoke-WebRequestWithDeadline -Uri ($base + '/mirror/mirror-index.json') -TimeoutSec $timeoutSec
        $script:MirrorIndexDoc = ($json | ConvertFrom-Json)
    }
    catch {
        Write-Log ('WARN host mirror index unavailable: ' + $_.Exception.Message)
        $script:MirrorIndexDoc = $null
    }
    return $script:MirrorIndexDoc
}

function Get-MirrorEntryForLabel {
    param([Parameter(Mandatory = $true)][string]$Label)
    $idx = Get-HostMirrorIndex
    if (-not $idx) { return $null }
    $bucket = $idx.url_catalog
    if (-not $bucket) { return $null }
    $prop = $bucket.PSObject.Properties | Where-Object { $_.Name -eq $Label } | Select-Object -First 1
    if ($prop) { return $prop.Value }
    return $null
}

function Get-MirrorDownloadUrl {
    param([Parameter(Mandatory = $true)][string]$Label)
    $entry = Get-MirrorEntryForLabel -Label $Label
    if (-not $entry) { return $null }
    $rel = [string]$entry.rel_path
    if (-not $rel) { return $null }
    $base = Get-ArtifactHttpBase
    if (-not $base) { return $null }
    return ($base + '/mirror/' + ($rel.Replace('\', '/')))
}

function Resolve-DownloadUrl {
    param(
        [Parameter(Mandatory = $true)]$Item,
        [string]$DefaultUserAgent
    )
    if (Test-CatalogItemProperty -Item $Item -Name 'discover') {
        $discover = $Item.discover
        $ov = Get-CatalogItemOptionalString -Item $discover -Name 'overview_url'
        if (-not $ov) { throw 'discover.overview_url required' }
        $ua = Get-CatalogItemOptionalString -Item $discover -Name 'user_agent'
        if (-not $ua) { $ua = $DefaultUserAgent }
        $re = Get-CatalogItemOptionalString -Item $discover -Name 'link_regex'
        if (-not $re) {
            $re = '//www\.my-sumex1\.ch/install/[a-zA-Z0-9_.-]+\.exe'
        }
        $discoverTimeoutSec = Get-FenpodBoundedTimeoutSec -EnvVar 'FENPOD_GUEST_URL_CATALOG_DISCOVER_TIMEOUT_SEC' -DefaultSec 60
        Write-Log ('Discover ' + $ov + ' (timeout ' + $discoverTimeoutSec + 's)')
        $html = Invoke-WebRequestWithDeadline -Uri $ov -UserAgent $ua -TimeoutSec $discoverTimeoutSec
        $m = [regex]::Match([string]$html, $re)
        if (-not $m.Success) {
            throw ('No installer link on overview: ' + $ov)
        }
        $val = $m.Value
        if ($val -notmatch '^https?://') {
            return 'https:' + $val
        }
        return $val
    }
    if (Test-CatalogItemProperty -Item $Item -Name 'url') {
        return [string]$Item.url
    }
    throw 'Item requires url or discover'
}

function Install-Artifact {
    param(
        [Parameter(Mandatory = $true)][string]$Path,
        [Parameter(Mandatory = $true)][string]$Installer,
        [string[]]$SilentArgs,
        [string]$ArchiveInnerGlob = '*.exe',
        [string]$ExtractSubdir = '',
        [int]$TimeoutSec = 0
    )
    if ($TimeoutSec -le 0) {
        $TimeoutSec = Get-FenpodBoundedTimeoutSec -EnvVar 'FENPOD_GUEST_URL_CATALOG_INSTALL_TIMEOUT_SEC' -DefaultSec 300
    }
    if ((Test-Path -LiteralPath $unattended) -and (Get-Command Invoke-FenpodZipInstall -ErrorAction SilentlyContinue)) {
        if ($Installer -eq 'zip') {
            Invoke-FenpodZipInstall -ZipPath $Path -ArchiveInnerGlob $ArchiveInnerGlob `
                -ExtractSubdir $ExtractSubdir -CatalogArgs @($SilentArgs) | Out-Null
            return
        }
        if ($Installer -eq 'msi') {
            Invoke-FenpodMsiInstall -MsiPath $Path -CatalogArgs @($SilentArgs) | Out-Null
            return
        }
        Invoke-FenpodExeInstall -ExePath $Path -CatalogArgs @($SilentArgs) | Out-Null
        return
    }
    $extra = @()
    if ($SilentArgs) { $extra = @($SilentArgs) }
    if ($Installer -eq 'zip') {
        throw 'zip install requires Fenpod-UnattendedInstall.ps1 on the guest'
    }
    if ($Installer -eq 'msi') {
        $msiArgs = @('/package', $Path, '/quiet', '/norestart') + $extra
        Write-Log ('msiexec.exe ' + ($msiArgs -join ' '))
        $p = Start-Process -FilePath 'msiexec.exe' -ArgumentList $msiArgs -PassThru
        $exitCode = Wait-FenpodProcessExit -Process $p -TimeoutSec $TimeoutSec
        if ($exitCode -ne 0 -and $exitCode -ne 3010) {
            throw ('msiexec exit ' + $exitCode)
        }
        return
    }
    Write-Log ('Start-Process ' + $Path + ' ' + ($extra -join ' ') + " (timeout ${TimeoutSec}s)")
    $p = Start-Process -FilePath $Path -ArgumentList $extra -PassThru
    $exitCode = Wait-FenpodProcessExit -Process $p -TimeoutSec $TimeoutSec
    if ($exitCode -ne 0 -and $exitCode -ne 3010) {
        throw ('installer exit ' + $exitCode)
    }
}

try {
    if (-not (Test-Path -LiteralPath $ManifestPath)) {
        throw "Manifest not found: $ManifestPath"
    }
    $raw = Get-Content -LiteralPath $ManifestPath -Raw | ConvertFrom-Json
    if ([int]$raw.version -ne 1) {
        throw "Unsupported manifest version (expected 1): $($raw.version)"
    }
    if (-not $raw.items -or $raw.items.Count -eq 0) {
        throw 'Manifest items[] is empty'
    }
}
catch {
    if (Get-Command Send-FenpodProgressError -ErrorAction SilentlyContinue) {
        Send-FenpodProgressError -ErrorRecord $_ -Context 'guest-url-catalog manifest' -Operation 'manifest'
    }
    throw
}

$defaultUa = Get-CatalogItemOptionalString -Item $raw -Name 'userAgent'
if (-not $defaultUa) { $defaultUa = $null }
if (-not (Test-Path -LiteralPath $StagingDir)) {
    New-Item -ItemType Directory -Path $StagingDir -Force | Out-Null
}



$failures = 0
$itemTotal = @($raw.items).Count
Write-Log ('guest-url-catalog start manifest=' + $ManifestPath + ' items=' + $itemTotal)
Send-FenpodProgress -Status running -Message "guest-url-catalog start ($itemTotal item(s))" -ItemStep 0 -ItemTotal $itemTotal
$itemIndex = 0
foreach ($item in @($raw.items)) {
    $itemIndex++
    $label = Get-CatalogItemOptionalString -Item $item -Name 'id'
    if (-not $label) { $label = 'item' }
    try {
        $itemTimeoutSec = Get-FenpodTimeoutSec -EnvVar 'FENPOD_GUEST_URL_CATALOG_ITEM_TIMEOUT_SEC' -DefaultSec 1200
        Set-FenpodItemDeadline -TimeoutSec $itemTimeoutSec
        $existing = Resolve-ExistingStagedFile -Item $item -StagingDir $StagingDir
        if ($existing -and (Test-StagedFileValid -Path $existing -Item $item -SkipSha256:$SkipSha256)) {
            $cachedLen = (Get-Item -LiteralPath $existing).Length
            Write-Log ('cache hit ' + $label + ' -> ' + $existing + ' (' + $cachedLen + ' bytes)')
            Send-FenpodProgress -Status skipped -Message "[$itemIndex/$itemTotal] $label cached ($cachedLen bytes)" -ItemStep $itemIndex -ItemTotal $itemTotal
            continue
        }
        $name = Get-CatalogItemOptionalString -Item $item -Name 'filename'
        $mirrorEntry = Get-MirrorEntryForLabel -Label $label
        if ($mirrorEntry -and $mirrorEntry.filename) {
            $name = [string]$mirrorEntry.filename
        }
        $downloaded = $false
        $mirrorUrl = Get-MirrorDownloadUrl -Label $label
        if ($mirrorUrl) {
            if (-not $name) {
                $name = [System.IO.Path]::GetFileName(($mirrorUrl -split '\?')[0])
            }
            if ($name) {
                $dest = Join-Path $StagingDir $name
                Assert-FenpodItemDeadline -Operation download -Label $label
                Send-FenpodProgress -Status running -Message "[$itemIndex/$itemTotal] host mirror $label" -ItemStep $itemIndex -ItemTotal $itemTotal
                try {
                    Invoke-DownloadUrl -Url $mirrorUrl -Dest $dest -UserAgent $defaultUa
                    $downloaded = $true
                    Write-Log ('host mirror hit ' + $label + ' -> ' + $mirrorUrl)
                }
                catch {
                    Write-Log ('WARN host mirror download failed: ' + $mirrorUrl + ' - ' + $_.Exception.Message)
                }
            }
        }
        if (-not $downloaded) {
            Assert-FenpodItemDeadline -Operation discover -Label $label
            Send-FenpodProgress -Status running -Message "[$itemIndex/$itemTotal] discovering $label" -ItemStep $itemIndex -ItemTotal $itemTotal
            $url = Resolve-DownloadUrl -Item $item -DefaultUserAgent $defaultUa
            Assert-FenpodItemDeadline -Operation download -Label $label
            Send-FenpodProgress -Status running -Message "[$itemIndex/$itemTotal] downloading $label" -ItemStep $itemIndex -ItemTotal $itemTotal
            if (-not $name) {
                $name = [System.IO.Path]::GetFileName(($url -split '\?')[0])
            }
            if (-not $name) { throw 'Could not derive filename' }
            $dest = Join-Path $StagingDir $name
            $urls = @($url)
            if (Test-CatalogItemProperty -Item $item -Name 'url_fallbacks') {
                $urls += @($item.url_fallbacks | ForEach-Object { [string]$_ })
            }
            foreach ($u in $urls) {
                if (-not $u) { continue }
                try {
                    Invoke-DownloadUrl -Url $u -Dest $dest -UserAgent $defaultUa
                    $downloaded = $true
                    break
                }
                catch {
                    Write-Log ('WARN download failed: ' + $u + ' - ' + $_.Exception.Message)
                }
            }
        }
        if (-not $downloaded) {
            throw 'All download URLs failed (host mirror and public internet)'
        }
        $len = (Get-Item -LiteralPath $dest).Length
        Write-Log ('saved ' + $dest + ' (' + $len + ' bytes)')
        Send-FenpodProgress -Status running -Message "[$itemIndex/$itemTotal] saved $label ($len bytes)" -ItemStep $itemIndex -ItemTotal $itemTotal
        if ($label -ne 'item') {
            $shaSidecar = Get-CatalogItemOptionalString -Item $item -Name 'sha256'
            Write-StagingSidecar -StagingDir $StagingDir -Id $label -Filename $name -Bytes $len -Sha256 $shaSidecar
        }
        if ((Get-CatalogItemOptionalString -Item $item -Name 'sha256') -and -not $SkipSha256) {
            $hex = Get-Sha256Hex $dest
            $want = (Get-CatalogItemOptionalString -Item $item -Name 'sha256').ToLowerInvariant()
            if ($hex -ne $want) {
                throw ('sha256 mismatch for ' + $name + ' (got ' + $hex + ')')
            }
            Write-Log ('sha256 ok ' + $name)
        }
        if ((Test-CatalogItemProperty -Item $item -Name 'install_only') -and $item.install_only) {
            Write-Log ('install_only - skip silent install for ' + $label)
            Send-FenpodProgress -Status running -Message "[$itemIndex/$itemTotal] $label staged (install_only)" -ItemStep $itemIndex -ItemTotal $itemTotal
            continue
        }
        $inst = Get-CatalogItemOptionalString -Item $item -Name 'installer'
        if (-not $inst) { $inst = 'exe' }
        $args = @()
        if (Test-CatalogItemProperty -Item $item -Name 'silent_args') {
            $args = @($item.silent_args | ForEach-Object { [string]$_ })
        }
        $glob = Get-CatalogItemOptionalString -Item $item -Name 'archive_inner_glob'
        if (-not $glob) { $glob = '*.exe' }
        $subdir = Get-CatalogItemOptionalString -Item $item -Name 'extract_subdir'
        Install-Artifact -Path $dest -Installer $inst -SilentArgs $args -ArchiveInnerGlob $glob -ExtractSubdir $subdir
        Write-Log ('installed ' + $label)
    }
    catch {
        $ctx = "item $label [$itemIndex/$itemTotal]"
        if (Get-Command Send-FenpodProgressError -ErrorAction SilentlyContinue) {
            Send-FenpodProgressError -ErrorRecord $_ -Context $ctx -Operation 'item' `
                -ItemStep $itemIndex -ItemTotal $itemTotal -PackageId $label -Provider 'guest_url_catalog'
            $detail = Get-FenpodErrorDetail -ErrorRecord $_ -Context $ctx
        }
        else {
            $detail = $_.Exception.Message
            Send-FenpodProgress -Status error -Message "[$itemIndex/$itemTotal] $label failed: $detail" `
                -ItemStep $itemIndex -ItemTotal $itemTotal
        }
        Write-Log ('ERR ' + $label + ': ' + $detail)
        $failures++
    }
}

if ($failures -gt 0) {
    Send-FenpodProgress -Status error -Message "$failures catalog item(s) failed" -ItemStep $itemTotal -ItemTotal $itemTotal
    Write-Error "$failures catalog item(s) failed"
}
Send-FenpodProgress -Status ok -Message "guest URL catalog complete ($itemTotal item(s))" -ItemStep $itemTotal -ItemTotal $itemTotal
Write-Log 'guest URL catalog complete'
exit 0
