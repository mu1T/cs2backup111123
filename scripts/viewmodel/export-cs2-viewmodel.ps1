<#
.SYNOPSIS
  自动检测本机 CS2 pak01_dir.vpk 并调用 Source2Viewer-CLI 导出 AK-47 第一人称持枪 5 项中间资产（GLB + 动画）。

.EXAMPLE
  .\scripts\viewmodel\export-cs2-viewmodel.ps1 -DownloadCli
  .\scripts\viewmodel\export-cs2-viewmodel.ps1 -CliPath "C:\tools\Source2Viewer-CLI.exe"
#>
[CmdletBinding()]
param(
    [string]$VpkPath = "",
    [string]$CliPath = "",
    [string]$OutDir = "",
    [switch]$DownloadCli
)

Set-StrictMode -Version Latest
$ErrorActionPreference = "Stop"

$RepoRoot = (Resolve-Path (Join-Path $PSScriptRoot "..\..")).Path
if ([string]::IsNullOrWhiteSpace($OutDir)) {
    $OutDir = Join-Path $RepoRoot ".tmp\viewmodel-export\ak47"
}

function Find-CS2Vpk {
    $steamPath = (Get-ItemProperty -Path "HKCU:\Software\Valve\Steam" -ErrorAction SilentlyContinue).SteamPath
    $candidates = New-Object System.Collections.Generic.List[string]
    if ($steamPath) {
        $normSteam = $steamPath -replace '/', '\'
        $candidates.Add((Join-Path $normSteam "steamapps\common\Counter-Strike Global Offensive\game\csgo\pak01_dir.vpk"))
        $vdf = Join-Path $normSteam "steamapps\libraryfolders.vdf"
        if (Test-Path $vdf) {
            Select-String -Path $vdf -Pattern '"path"\s+"([^"]+)"' | ForEach-Object {
                $lib = $_.Matches[0].Groups[1].Value -replace '\\\\', '\'
                $candidates.Add((Join-Path $lib "steamapps\common\Counter-Strike Global Offensive\game\csgo\pak01_dir.vpk"))
            }
        }
    }
    foreach ($drive in @("C", "D", "E", "F")) {
        $candidates.Add("${drive}:\SteamLibrary\steamapps\common\Counter-Strike Global Offensive\game\csgo\pak01_dir.vpk")
        $candidates.Add("${drive}:\Program Files (x86)\Steam\steamapps\common\Counter-Strike Global Offensive\game\csgo\pak01_dir.vpk")
    }
    foreach ($cand in ($candidates | Select-Object -Unique)) {
        if (Test-Path $cand) {
            return $cand
        }
    }
    return $null
}

function Resolve-Source2ViewerCli {
    param([string]$ExplicitPath, [switch]$AllowDownload)

    if (-not [string]::IsNullOrWhiteSpace($ExplicitPath)) {
        if (Test-Path $ExplicitPath) { return (Resolve-Path $ExplicitPath).Path }
        throw "指定的 Source2Viewer-CLI 不存在: $ExplicitPath"
    }

    $inPath = Get-Command "Source2Viewer-CLI.exe" -ErrorAction SilentlyContinue
    if ($inPath) { return $inPath.Source }

    $localToolDir = Join-Path $RepoRoot ".tmp\tools\s2v"
    $localExe = Join-Path $localToolDir "Source2Viewer-CLI.exe"
    if (Test-Path $localExe) { return $localExe }

    if (-not $AllowDownload) {
        Write-Host ""
        Write-Host "[ERROR] 未找到 Source2Viewer-CLI.exe。" -ForegroundColor Red
        Write-Host "请任选一种方式："
        Write-Host "  1. 追加 -DownloadCli 参数自动下载官方发布版到 .tmp\tools\s2v\"
        Write-Host "  2. 手动下载 cli-windows-x64.zip: https://github.com/ValveResourceFormat/ValveResourceFormat/releases"
        Write-Host "     解压后通过 -CliPath <路径> 传入。"
        exit 1
    }

    New-Item -ItemType Directory -Path $localToolDir -Force | Out-Null
    Write-Host "[1/3] 正在查询 ValveResourceFormat 最新 CLI 发布版本..."
    $headers = @{ "User-Agent" = "cs2backup-viewmodel-exporter" }
    $release = Invoke-RestMethod -Uri "https://api.github.com/repos/ValveResourceFormat/ValveResourceFormat/releases/latest" -Headers $headers
    $asset = $release.assets | Where-Object { $_.name -match "^cli-windows-x64.*\.zip$" } | Select-Object -First 1
    if (-not $asset) {
        throw "未能从最新 Release 中找到 cli-windows-x64.zip 资产。"
    }

    $zipPath = Join-Path $localToolDir $asset.name
    Write-Host "[1/3] 正在下载 $($asset.name) ($([math]::Round($asset.size / 1MB, 2)) MB)..."
    $prevProgress = $ProgressPreference
    $ProgressPreference = "SilentlyContinue"
    try {
        Invoke-WebRequest -Uri $asset.browser_download_url -OutFile $zipPath -UseBasicParsing
    } finally {
        $ProgressPreference = $prevProgress
    }
    Expand-Archive -Path $zipPath -DestinationPath $localToolDir -Force
    Remove-Item $zipPath -Force -ErrorAction SilentlyContinue

    $found = Get-ChildItem -Path $localToolDir -Recurse -Filter "Source2Viewer-CLI.exe" | Select-Object -First 1
    if (-not $found) {
        throw "解压完成但未在 $localToolDir 中找到 Source2Viewer-CLI.exe。"
    }
    return $found.FullName
}

if ([string]::IsNullOrWhiteSpace($VpkPath)) {
    $VpkPath = Find-CS2Vpk
}
if ([string]::IsNullOrWhiteSpace($VpkPath) -or -not (Test-Path $VpkPath)) {
    Write-Host "[ERROR] 未自动检测到 CS2 的 pak01_dir.vpk，请通过 -VpkPath 手动指定路径。" -ForegroundColor Red
    exit 1
}

$cliExe = Resolve-Source2ViewerCli -ExplicitPath $CliPath -AllowDownload:$DownloadCli
New-Item -ItemType Directory -Path $OutDir -Force | Out-Null

Write-Host "[2/3] 使用 VPK: $VpkPath"
Write-Host "[2/3] 使用 CLI: $cliExe"
Write-Host "[2/3] 输出目录: $OutDir"

# AK-47 第一人称 Viewmodel 所需的 5 个解耦资产（CS2 AnimGraph2 架构）
$modelAssets = @(
    "weapons/models/ak47/weapon_rif_ak47.vmdl_c",
    "weapons/models/ak47/weapon_rif_ak47_mag.vmdl_c",
    "weapons/models/shared/arms/weapon_arms.vmdl_c",
    "agents/models/shared/arms/glove_fullfinger/glove_fullfinger.vmdl_c"
)
$animAssets = @(
    "animation/anims/viewmodel/rifle/rifle_ak/idle_ak.vnmclip_c"
)

foreach ($rel in $modelAssets) {
    Write-Host "  -> 导出模型 (GLB + PBR 贴图 + 动画): $rel"
    & $cliExe `
        -i $VpkPath `
        -f $rel `
        -o $OutDir `
        -d `
        --gltf_export_format glb `
        --gltf_textures_adapt `
        --gltf_export_animations `
        --gltf_export_materials
    if ($LASTEXITCODE -ne 0) {
        throw "导出失败 ($LASTEXITCODE): $rel"
    }
}

foreach ($rel in $animAssets) {
    Write-Host "  -> 导出动画数据: $rel"
    & $cliExe `
        -i $VpkPath `
        -f $rel `
        -o $OutDir `
        -d
    if ($LASTEXITCODE -ne 0) {
        Write-Warning "动画资产 $rel 反编译返回非零退出码 ($LASTEXITCODE)，若主模型 GLB 已内含 idle 轨道可忽略。"
    }
}

Write-Host ""
Write-Host "[3/3] 导出完成，产物清单："
Get-ChildItem -Path $OutDir -Recurse -File | Select-Object FullName, @{Name="SizeKB";Expression={[math]::Round($_.Length / 1KB, 1)}} | Format-Table -AutoSize
