# CS2 Viewmodel 本地模型导出与烘焙指南

本目录提供开发期一次性脚本，用于从本机已安装的 CS2 客户端（`game/csgo/pak01_dir.vpk`）提取真实第一人称 AK-47、弹匣、手臂、手套与 `idle_ak` 动画，并烘焙为单个精简的 `frontend/src/assets/models/ak47.glb`。

## 前置工具

1. **Source2Viewer-CLI**（MIT 开源，单文件无需安装 .NET Runtime）：
   - 下载地址：https://github.com/ValveResourceFormat/ValveResourceFormat/releases（选择 `cli-windows-x64.zip`）
   - 或在执行导出脚本时直接加 `-DownloadCli` 参数，自动下载至 `.tmp/tools/s2v/`（已 gitignore）。
2. **Blender**（可选，用于将 4 个解耦 GLB 合并定格为单个静态持枪姿态 GLB）：
   - 下载地址：https://www.blender.org/download/

## 第一步：从本机 CS2 导出 5 个原始资产

在仓库根目录执行：

```powershell
.\scripts\viewmodel\export-cs2-viewmodel.ps1 -DownloadCli
```

脚本会自动通过 Steam 注册表与 `libraryfolders.vdf` 定位 `pak01_dir.vpk`，将以下 5 个资产导出至 `.tmp\viewmodel-export\ak47\`：
- `weapons/models/ak47/weapon_rif_ak47.vmdl_c` → `weapon_rif_ak47.glb`
- `weapons/models/ak47/weapon_rif_ak47_mag.vmdl_c` → `weapon_rif_ak47_mag.glb`
- `weapons/models/shared/arms/weapon_arms.vmdl_c` → `weapon_arms.glb`
- `agents/models/shared/arms/glove_fullfinger/glove_fullfinger.vmdl_c` → `glove_fullfinger.glb`
- `animation/anims/viewmodel/rifle/rifle_ak/idle_ak.vnmclip_c`

## 第二步：合并定格为单个 `ak47.glb`

安装 Blender 后，在仓库根目录执行：

```powershell
blender --background --python scripts/viewmodel/bake-ak47-glb.py -- --input .tmp/viewmodel-export/ak47 --output frontend/src/assets/models/ak47.glb --max-tex-size 1024
```

若需要微调骨骼持枪姿势或手臂贴合，可在 Blender GUI 中打开上述 4 个 `.glb` 手动对齐后导出为 `GLB`（勾选 `WebP` 贴图压缩，取消勾选 `Animation`）并覆盖 `frontend/src/assets/models/ak47.glb`。

## 第三步：1:1 锚点对位验证

将生成的 `ak47.glb` 放入 `frontend/src/assets/models/ak47.glb` 后，使用 `prototype/viewmodel-1to1` 分支的 `viewmodel-1to1-prototype.html` 叠加实机截图核对 `basePos`、`baseRot` 与 `scale`，确认关键特征点误差 ≤ 4 px @ 1080p。
