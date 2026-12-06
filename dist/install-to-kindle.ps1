param(
    [ValidateSet("mtp", "ssh")]
    [string]$Mode = "mtp",
    [string]$HostIp = "192.168.31.150",
    [string]$Password = "kindle",
    [string]$ZipPath = (Join-Path $PSScriptRoot "legado-box-kindle-v1.0.0.zip")
)

$ErrorActionPreference = "Stop"
if (-not (Test-Path $ZipPath)) {
    throw "Package not found: $ZipPath"
}

$tmpDir = Join-Path $env:TEMP ("legado-box-install-" + [guid]::NewGuid().ToString("N").Substring(0, 8))
Add-Type -AssemblyName System.IO.Compression.FileSystem
[System.IO.Compression.ZipFile]::ExtractToDirectory($ZipPath, $tmpDir, [System.Text.Encoding]::UTF8)

try {
    if ($Mode -eq "ssh") {
        $askpass = Join-Path $tmpDir "askpass.cmd"
        [System.IO.File]::WriteAllText($askpass, "@echo $Password`r`n", [System.Text.Encoding]::ASCII)
        $env:SSH_ASKPASS = $askpass
        $env:SSH_ASKPASS_REQUIRE = "force"
        $env:DISPLAY = "1"
        $ErrorActionPreference = "Continue"

        Write-Host "Ensuring target directories on $HostIp..."
        ssh -o StrictHostKeyChecking=no -o UserKnownHostsFile=NUL -o ConnectTimeout=10 "root@$HostIp" "mkdir -p /mnt/us/legado-box/bin /mnt/us/extensions/legado-box /mnt/us/documents"
        if ($LASTEXITCODE -ne 0) { throw "SSH failed ($LASTEXITCODE)" }

        Write-Host "Uploading legado-box..."
        scp -O -r -o StrictHostKeyChecking=no -o UserKnownHostsFile=NUL (Join-Path $tmpDir "legado-box\*") "root@${HostIp}:/mnt/us/legado-box/"
        if ($LASTEXITCODE -ne 0) { throw "SCP legado-box failed ($LASTEXITCODE)" }

        Write-Host "Uploading extensions/legado-box..."
        scp -O -r -o StrictHostKeyChecking=no -o UserKnownHostsFile=NUL (Join-Path $tmpDir "extensions\legado-box\*") "root@${HostIp}:/mnt/us/extensions/legado-box/"
        if ($LASTEXITCODE -ne 0) { throw "SCP extensions failed ($LASTEXITCODE)" }

        Write-Host "Uploading documents/LegadoBox.sh..."
        scp -O -o StrictHostKeyChecking=no -o UserKnownHostsFile=NUL (Join-Path $tmpDir "documents\LegadoBox.sh") "root@${HostIp}:/mnt/us/documents/LegadoBox.sh"
        if ($LASTEXITCODE -ne 0) { throw "SCP document launcher failed ($LASTEXITCODE)" }

        ssh -o StrictHostKeyChecking=no -o UserKnownHostsFile=NUL "root@$HostIp" "ls -l /mnt/us/legado-box/start.sh /mnt/us/legado-box/bin/legado-box /mnt/us/extensions/legado-box/menu.json /mnt/us/documents/LegadoBox.sh"
        Write-Host "SSH installation complete!"
        return
    }

    # MTP mode
    function Get-KindleInternal {
        try {
            $shell = New-Object -ComObject Shell.Application
            $comp = $shell.Namespace(17)
            $k = $comp.Items() | Where-Object { $_.Name -match 'Kindle' } | Select-Object -First 1
            if (-not $k) { return $null }
            return ($k.GetFolder.Items() | Where-Object { $_.Name -eq 'Internal Storage' } | Select-Object -First 1)
        } catch { return $null }
    }

    function Get-SubFolder($root, [string[]]$segs) {
        $c = $root
        foreach ($s in $segs) {
            if (-not $c) { return $null }
            $c = $c.GetFolder.Items() | Where-Object { $_.Name -eq $s -and $_.IsFolder } | Select-Object -First 1
        }
        return $c
    }

    function Wait-FileSize([string[]]$folderSegs, [string]$fileName, [int64]$expectedSize, [int]$timeoutSec = 60) {
        $sw = [System.Diagnostics.Stopwatch]::StartNew()
        while ($sw.Elapsed.TotalSeconds -lt $timeoutSec) {
            $int = Get-KindleInternal
            if ($int) {
                $f = Get-SubFolder $int $folderSegs
                if ($f) {
                    $it = $f.GetFolder.Items() | Where-Object { -not $_.IsFolder -and $_.Name -eq $fileName } | Select-Object -First 1
                    if ($it -and [int64]$it.ExtendedProperty("System.Size") -eq $expectedSize) {
                        return
                    }
                }
            }
            Start-Sleep -Seconds 1
        }
        throw "Timed out waiting for $($folderSegs -join '/')/$fileName ($expectedSize bytes)"
    }

    $internal = Get-KindleInternal
    if (-not $internal) { throw "Kindle not detected in Windows Portable Devices (MTP). Please connect Kindle via USB." }

    Write-Host "Copying legado-box/..."
    $internal.GetFolder.CopyHere((Join-Path $tmpDir "legado-box"), 1044)
    Wait-FileSize @("legado-box", "bin") "legado-box" (Get-Item (Join-Path $tmpDir "legado-box\bin\legado-box")).Length 90
    Wait-FileSize @("legado-box") "start.sh" (Get-Item (Join-Path $tmpDir "legado-box\start.sh")).Length 30

    $extRoot = Get-SubFolder $internal @("extensions")
    if ($extRoot) {
        Write-Host "Copying extensions/legado-box/..."
        $extRoot.GetFolder.CopyHere((Join-Path $tmpDir "extensions\legado-box"), 1044)
        Wait-FileSize @("extensions", "legado-box") "menu.json" (Get-Item (Join-Path $tmpDir "extensions\legado-box\menu.json")).Length 30
        Wait-FileSize @("extensions", "legado-box") "config.xml" (Get-Item (Join-Path $tmpDir "extensions\legado-box\config.xml")).Length 30
    }

    $docsRoot = Get-SubFolder $internal @("documents")
    if ($docsRoot) {
        Write-Host "Copying documents/LegadoBox.sh..."
        $docSrc = Join-Path $tmpDir "documents\LegadoBox.sh"
        $docsRoot.GetFolder.CopyHere($docSrc, 1044)
        Wait-FileSize @("documents") "LegadoBox.sh" (Get-Item $docSrc).Length 30
    }

    Write-Host "MTP installation and verification complete!"
} finally {
    if (Test-Path $tmpDir) { Remove-Item -Recurse -Force $tmpDir }
}