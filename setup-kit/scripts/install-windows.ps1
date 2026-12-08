param(
    [ValidateSet("auto", "usb", "mtp", "ssh")]
    [string]$Mode = "auto",
    [string]$Drive = "",
    [string]$HostIp = "",
    [string]$User = "root",
    [string]$Password = "kindle",
    [switch]$Restart,
    [switch]$NoPause
)

$ErrorActionPreference = "Stop"
[Console]::OutputEncoding = [System.Text.Encoding]::UTF8

$pkgRoot = Split-Path -Parent $PSScriptRoot
$srcLegadoBox = Join-Path $pkgRoot "legado-box"
$srcBin       = Join-Path $srcLegadoBox "bin\legado-box"
$srcStart     = Join-Path $srcLegadoBox "start.sh"
$srcAssetsDir = Join-Path $srcLegadoBox "assets"
$srcExtDir    = Join-Path $pkgRoot "extensions\legado-box"
$srcDocSh     = Join-Path $pkgRoot "documents\LegadoBox.sh"

foreach ($req in @($srcBin, $srcStart, $srcExtDir, $srcDocSh)) {
    if (-not (Test-Path $req)) {
        throw "安装包不完整，缺少文件：$req（请确认已完整解压压缩包）"
    }
}

Write-Host "=========================================="
Write-Host "  LegadoBox v1.2.0 - Kindle 一键安装工具"
Write-Host "  默认端口: 9527 | 默认开启 4 位验证码保护"
Write-Host "=========================================="
Write-Host ""

function Find-KindleDrive {
    param([string]$ExplicitDrive)
    if ($ExplicitDrive) {
        $d = $ExplicitDrive.TrimEnd('\', '/')
        if ($d.Length -eq 1) { $d += ":" }
        if (Test-Path "$d\") { return $d }
        return $null
    }
    $drives = Get-CimInstance Win32_LogicalDisk -Filter "DriveType=2 OR DriveType=3" -ErrorAction SilentlyContinue
    foreach ($disk in $drives) {
        $root = "$($disk.DeviceID)\"
        if (-not (Test-Path $root)) { continue }
        if ($disk.VolumeName -match "Kindle") { return $disk.DeviceID }
        if ((Test-Path (Join-Path $root "documents")) -and (
                (Test-Path (Join-Path $root "extensions")) -or
                (Test-Path (Join-Path $root "system")) -or
                (Test-Path (Join-Path $root "kindle-legado"))
            )) {
            return $disk.DeviceID
        }
    }
    return $null
}

function Install-ViaUsbDrive {
    param([string]$TargetDrive)
    $root = "$TargetDrive\"
    Write-Host "[USB 磁盘] 已检测到 Kindle：$root"

    $dstLegadoBox = Join-Path $root "legado-box"
    $dstBinDir    = Join-Path $dstLegadoBox "bin"
    $dstExt       = Join-Path $root "extensions\legado-box"
    $dstDocs      = Join-Path $root "documents"

    New-Item -ItemType Directory -Force -Path $dstBinDir | Out-Null
    New-Item -ItemType Directory -Force -Path $dstExt    | Out-Null
    New-Item -ItemType Directory -Force -Path $dstDocs   | Out-Null

    Write-Host "正在复制 legado-box 主程序与脚本..."
    Copy-Item $srcBin   (Join-Path $dstBinDir "legado-box") -Force
    Copy-Item $srcStart (Join-Path $dstLegadoBox "start.sh") -Force
    if (Test-Path $srcAssetsDir) {
        $dstAssetsDir = Join-Path $dstLegadoBox "assets"
        New-Item -ItemType Directory -Force -Path $dstAssetsDir | Out-Null
        Copy-Item (Join-Path $srcAssetsDir "*") $dstAssetsDir -Force
    }

    Write-Host "正在复制 KUAL 扩展入口 (extensions/legado-box)..."
    Copy-Item (Join-Path $srcExtDir "*") $dstExt -Recurse -Force

    Write-Host "正在复制书库快捷入口 (documents/LegadoBox.sh)..."
    Copy-Item $srcDocSh (Join-Path $dstDocs "LegadoBox.sh") -Force

    $expectedBinSize = (Get-Item $srcBin).Length
    $actualBinSize   = (Get-Item (Join-Path $dstBinDir "legado-box")).Length
    if ($actualBinSize -ne $expectedBinSize) {
        throw "文件校验失败：legado-box 大小不匹配 ($actualBinSize != $expectedBinSize)"
    }
    Write-Host ""
    Write-Host "[成功] USB 安装与文件校验完成！" -ForegroundColor Green
    Write-Host "下一步：请安全弹出 Kindle，然后打开 KUAL ->「LegadoBox 开源阅读管家」或书库「LegadoBox」启动。"
}

function Get-KindleMtpInternal {
    try {
        $shell = New-Object -ComObject Shell.Application
        $comp = $shell.Namespace(17)
        $k = $comp.Items() | Where-Object { $_.Name -match 'Kindle' } | Select-Object -First 1
        if (-not $k) { return $null }
        return ($k.GetFolder.Items() | Where-Object { $_.Name -eq 'Internal Storage' -or $_.Name -eq '内部存储' } | Select-Object -First 1)
    } catch { return $null }
}

function Get-MtpSubFolder($root, [string[]]$segs) {
    $c = $root
    foreach ($s in $segs) {
        if (-not $c) { return $null }
        $c = $c.GetFolder.Items() | Where-Object { $_.Name -eq $s -and $_.IsFolder } | Select-Object -First 1
    }
    return $c
}

function Wait-MtpFileSize([string[]]$folderSegs, [string]$fileName, [int64]$expectedSize, [int]$timeoutSec = 90) {
    $sw = [System.Diagnostics.Stopwatch]::StartNew()
    while ($sw.Elapsed.TotalSeconds -lt $timeoutSec) {
        $int = Get-KindleMtpInternal
        if ($int) {
            $f = Get-MtpSubFolder $int $folderSegs
            if ($f) {
                $it = $f.GetFolder.Items() | Where-Object { -not $_.IsFolder -and $_.Name -eq $fileName } | Select-Object -First 1
                if ($it -and [int64]$it.ExtendedProperty("System.Size") -eq $expectedSize) {
                    return
                }
            }
        }
        Start-Sleep -Seconds 1
    }
    throw "等待 MTP 传输超时：$($folderSegs -join '/')/$fileName ($expectedSize 字节)"
}

function Install-ViaMtp {
    $internal = Get-KindleMtpInternal
    if (-not $internal) { return $false }

    Write-Host "[MTP 模式] 已检测到 Kindle 内部存储，开始传输文件..."
    $internal.GetFolder.CopyHere($srcLegadoBox, 1044)
    Wait-MtpFileSize @("legado-box", "bin") "legado-box" (Get-Item $srcBin).Length 90
    Wait-MtpFileSize @("legado-box") "start.sh" (Get-Item $srcStart).Length 30

    $extRoot = Get-MtpSubFolder $internal @("extensions")
    if ($extRoot) {
        Write-Host "正在传输 KUAL 扩展入口..."
        $extRoot.GetFolder.CopyHere($srcExtDir, 1044)
        Wait-MtpFileSize @("extensions", "legado-box") "menu.json" (Get-Item (Join-Path $srcExtDir "menu.json")).Length 30
        Wait-MtpFileSize @("extensions", "legado-box") "config.xml" (Get-Item (Join-Path $srcExtDir "config.xml")).Length 30
    } else {
        Write-Warning "Kindle 根目录未找到 extensions/ 文件夹（如使用 KUAL 请先创建该文件夹后再手动复制 extensions/legado-box）。"
    }

    $docsRoot = Get-MtpSubFolder $internal @("documents")
    if ($docsRoot) {
        Write-Host "正在传输书库快捷入口..."
        $docsRoot.GetFolder.CopyHere($srcDocSh, 1044)
        Wait-MtpFileSize @("documents") "LegadoBox.sh" (Get-Item $srcDocSh).Length 30
    }

    Write-Host ""
    Write-Host "[成功] MTP 安装与大小校验完成！" -ForegroundColor Green
    Write-Host "下一步：请拔掉数据线，打开 KUAL ->「LegadoBox 开源阅读管家」或书库「LegadoBox」启动。"
    return $true
}

function Install-ViaSsh {
    param([string]$TargetIp, [string]$SshUser, [string]$SshPass, [bool]$DoRestart)
    if (-not (Get-Command ssh -ErrorAction SilentlyContinue) -or -not (Get-Command scp -ErrorAction SilentlyContinue)) {
        throw "当前系统未找到 ssh / scp 命令，请启用 Windows OpenSSH 客户端或使用 USB 连接安装。"
    }
    if (-not $TargetIp) {
        if ($NoPause) { throw "SSH 模式必须传入 -HostIp 参数" }
        $TargetIp = Read-Host "请输入 Kindle 局域网 IP（例如 192.168.31.150）"
        if (-not $TargetIp) { throw "未提供 Kindle IP 地址" }
    }

    $tmpDir = Join-Path $env:TEMP ("lb-ssh-" + [guid]::NewGuid().ToString("N").Substring(0, 8))
    New-Item -ItemType Directory -Force -Path $tmpDir | Out-Null
    try {
        if ($SshPass) {
            $askpass = Join-Path $tmpDir "askpass.cmd"
            [System.IO.File]::WriteAllText($askpass, "@echo $SshPass`r`n", [System.Text.Encoding]::ASCII)
            $env:SSH_ASKPASS = $askpass
            $env:SSH_ASKPASS_REQUIRE = "force"
            $env:DISPLAY = "1"
        }

        $prevPref = $ErrorActionPreference
        $ErrorActionPreference = "Continue"
        try {
            Write-Host "[SSH 模式] 正在连接 ${SshUser}@${TargetIp} 并准备目标目录..."
            ssh -o StrictHostKeyChecking=no -o UserKnownHostsFile=NUL -o ConnectTimeout=10 "${SshUser}@${TargetIp}" "mkdir -p /mnt/us/legado-box/bin /mnt/us/extensions/legado-box /mnt/us/documents"
            if ($LASTEXITCODE -ne 0) { throw "SSH 连接失败（退出码 $LASTEXITCODE）" }

            Write-Host "正在上传 legado-box..."
            scp -O -r -o StrictHostKeyChecking=no -o UserKnownHostsFile=NUL "$srcLegadoBox\*" "${SshUser}@${TargetIp}:/mnt/us/legado-box/"
            if ($LASTEXITCODE -ne 0) { throw "SCP 上传 legado-box 失败" }

            Write-Host "正在上传 extensions/legado-box..."
            scp -O -r -o StrictHostKeyChecking=no -o UserKnownHostsFile=NUL "$srcExtDir\*" "${SshUser}@${TargetIp}:/mnt/us/extensions/legado-box/"
            if ($LASTEXITCODE -ne 0) { throw "SCP 上传 extensions 失败" }

            Write-Host "正在上传 documents/LegadoBox.sh..."
            scp -O -o StrictHostKeyChecking=no -o UserKnownHostsFile=NUL "$srcDocSh" "${SshUser}@${TargetIp}:/mnt/us/documents/LegadoBox.sh"
            if ($LASTEXITCODE -ne 0) { throw "SCP 上传 LegadoBox.sh 失败" }

            Write-Host "正在设置可执行权限并校验..."
            ssh -o StrictHostKeyChecking=no -o UserKnownHostsFile=NUL "${SshUser}@${TargetIp}" "chmod 0755 /mnt/us/legado-box/bin/legado-box /mnt/us/legado-box/start.sh /mnt/us/documents/LegadoBox.sh && ls -l /mnt/us/legado-box/bin/legado-box /mnt/us/legado-box/start.sh /mnt/us/extensions/legado-box/menu.json /mnt/us/documents/LegadoBox.sh"
            if ($LASTEXITCODE -ne 0) { throw "远程权限校验失败" }

            if (-not $DoRestart -and -not $NoPause) {
                $ans = Read-Host "是否立即在 Kindle 上启动/重启 LegadoBox？(Y/n)"
                if ($ans -eq "" -or $ans -match "^[Yy]") { $DoRestart = $true }
            }
            if ($DoRestart) {
                Write-Host "正在重启 Kindle 上的 LegadoBox..."
                ssh -o StrictHostKeyChecking=no -o UserKnownHostsFile=NUL "${SshUser}@${TargetIp}" "/bin/sh /mnt/us/legado-box/start.sh restart manual"
                Write-Host "已触发启动！请查看 Kindle 屏幕二维码与 4 位数字验证码，浏览器访问 http://${TargetIp}:9527" -ForegroundColor Green
            } else {
                Write-Host "[成功] SSH 安装完成！请在 Kindle 启动后访问 http://${TargetIp}:9527" -ForegroundColor Green
            }
        } finally {
            $ErrorActionPreference = $prevPref
        }
    } finally {
        Remove-Item -Recurse -Force $tmpDir -ErrorAction SilentlyContinue
    }
}

switch ($Mode) {
    "usb" {
        $d = Find-KindleDrive -ExplicitDrive $Drive
        if (-not $d) { throw "未检测到 Kindle USB 盘符，请确认数据线连接或改用 -Mode mtp / -Mode ssh。" }
        Install-ViaUsbDrive -TargetDrive $d
    }
    "mtp" {
        if (-not (Install-ViaMtp)) {
            throw "未在 Windows 便携设备中检测到 Kindle (MTP)，请解锁 Kindle 屏幕并连接 USB。"
        }
    }
    "ssh" {
        Install-ViaSsh -TargetIp $HostIp -SshUser $User -SshPass $Password -DoRestart ([bool]$Restart)
    }
    "auto" {
        while ($true) {
            $d = Find-KindleDrive -ExplicitDrive $Drive
            if ($d) {
                Install-ViaUsbDrive -TargetDrive $d
                break
            }
            if (Install-ViaMtp) {
                break
            }
            if ($NoPause) {
                throw "未检测到 USB 或 MTP 连接的 Kindle，且未指定 SSH 模式。"
            }
            Write-Host "未检测到通过 USB 连接的 Kindle（请确认数据线已插稳且 Kindle 已解锁屏幕）。" -ForegroundColor Yellow
            Write-Host "  [1] 重新检测 USB / MTP 连接"
            Write-Host "  [2] 改用 Wi-Fi SSH 无线安装"
            Write-Host "  [3] 退出"
            $choice = Read-Host "请选择 [1/2/3]"
            if ($choice -eq "1" -or $choice -eq "") {
                continue
            } elseif ($choice -eq "2") {
                Install-ViaSsh -TargetIp $HostIp -SshUser $User -SshPass $Password -DoRestart ([bool]$Restart)
                break
            } else {
                exit 1
            }
        }
    }
}
