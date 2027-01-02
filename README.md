# CS2 个人配置备份工具（CS2 Config Backup & Sync）

平时在家里电脑、宿舍、网吧之间来回切，或者重装系统、换新显示器、大小号之间倒腾配置的时候，CS2 的准星、键位、启动项、持枪视角和 `autoexec.cfg` 很容易被覆盖或者直接找不回来。

这个工具用 Go（Wails v2）+ Vue 3 写成一个单文件桌面程序（`cs2backup.exe`，双击即用，不用装运行库），把平时折腾 CS2 配置最容易踩坑的事收进一个界面里。

---

## 核心功能

### 账号、备份与安全防护

- **多账号管理、标签筛选、免密切换账号与直启 CS2**：自动识别本机 Steam 目录与记住密码的账号，不存明文密码；账号卡片显示上次备份时间与自定义标签筛选。检测到 `cs2.exe` 正在运行时拦截切换账号；切换账号直启支持选择**国服（`-perfectworld`）**、**国际服（`-worldwide`）**或沿用账号启动项，并提前提示账号原有启动项里可能冲突的区服参数。
- **双轨备份、快照完整性校验与退出自动备份**：同时管理 `userdata/<AccountID>/730`、`game/csgo/cfg`（支持最多 3 级子目录）和账号 CS2 启动项；快照按文件内容 SHA-256 去重与硬链接存储，支持在快照管理里一键做 **SHA-256 完整性校验**。关闭 CS2 后后台静默检测改动并自动创建快照，收进托盘也不弹窗打扰。
- **选择性还原、云同步识别与一键撤销**：跨机器或跨账号同步时支持按 **6 大分类**自由勾选（按键绑定、游戏参数、画质设置、机器参数、CS2 启动项、其他文件），支持按需跳过画质或启动项；还原前自动留底快照与回滚点，同时识别 Steam 云同步状态防止覆盖。
- **系统托盘快捷操作与日常空间清理**：托盘右键可直接触发当前账号快捷备份，或快捷切换前 3 个常用账号（CS2 运行时自动拦截）；支持扫描并清理 `replays/*.dem` 录像释放磁盘空间，设置页还提供 `.bak.*` 与 `deleted_cfg/` 历史留底的按天预览与安全清理。

### 多场景、小号克隆与网吧临时模式

- **多场景方案切换**：支持保存并一键切换**天梯实战**、**练枪跑图**、**录集锦**等多套常用配置方案（涵盖准星、持枪、键位/脚本、画质等组合），不用再手动改来改去。
- **一键克隆到小号向导**：把大号的准星、键位、游戏参数和启动项一键同步到指定小号，可按需跳过画质或自定义勾选分类，克隆前自动给目标小号留底回滚点。
- **网吧临时模式**：去网吧或借别人电脑玩时，一键进入临时会话并套用你的便携包或备份配置；玩完点击退出时自动恢复原机配置并清理临时痕迹，不怕把别人的号搞乱。

### 配置编辑、导入与可视化调校

- **外部 CFG / 控制台片段安全精选导入器**：直接导入外部 `.cfg` 文件或粘贴别人分享的控制台片段，自动剥离高风险/外部调用、作弊参数、违规自动化宏、硬件/驱动参数与 CS2 已移除旧指令，按准星、持枪视角、雷达、灵敏度、键位、脚本分类自由勾选，预览差异确认后再安全写入 `autoexec.cfg` 受管区。
- **账号配置总览、四分区可视化调节与「配置名片」**：聚合读取四层配置优先级（默认 < 机器 < 账号 < `autoexec.cfg`/启动项），支持鼠标灵敏度（含实时 `eDPI` / `360° 距离`）、雷达与 HUD、网络与帧率显示、音频与视觉共 32 项参数的可视化调节（只写 `autoexec.cfg` 受管区，不改游戏原 `.vcfg`）；支持一键导出高清 PNG 名片、纯文本或 Markdown 清单发群分享。
- **按键绑定、自定义脚本与模糊搜索**：直观查看并管理所有按键与 `alias`/`toggle`/按住释放等自定义脚本，内置模糊中文搜索（搜「前进」「跳投」「烟雾」即可命中对应指令），改键与脚本统一写入 `autoexec.cfg` 受管区并自动检测手写冲突与官服合规限制。
- **配置检查（Config Doctor）、显示器兼容性检查与 Windows 鼠标只读检查**：自动排查 `.cfg.txt` 双后缀、UTF-8 BOM 头、缺 `+exec autoexec.cfg`、过时 CS:GO 启动参数、SOCD/多动作违规链、Steam 云冲突，以及当前画质分辨率/刷新率与本机显示器的兼容性风险，前 4 类机械问题支持二次确认后带 `.bak` 留底一键修复；同时只读检查 Windows 鼠标灵敏度档位与「提高指针精确度」指针加速状态。
- **1:1 持枪视角工坊 & 2026 像素制准星工坊**：基于实机标定的 Source 2 Hor+ 投影和 Three.js 3D 预览持枪位置、4:3 拉伸、左右手镜像与 A/B 虚影对比（含 `F11` 全屏预览）；准星工坊支持新旧分享码互转与五张主流竞技地图实景缩放预览。
- **内置 CFG 编辑器（5,800+ 指令词典 + 跑图模板）**：基于 CodeMirror 6，支持中文反查与自动补全、高亮提示 `sv_cheats 1` 指令；支持自定义 CFG 的新建、重命名、留底删除，以及一键生成离线跑图练习模板 `practice.cfg`。

### 跨设备同步、便携包与诊断

- **WebDAV 增量快照云同步**：独立云同步页支持**坚果云、Alist、Nextcloud 与自建 NAS**，按快照增量上传/拉取，换电脑随时把备份库拉回来；WebDAV 密码使用 **Windows DPAPI** 本机加密保存，不落明文且在诊断包中自动脱敏；双端同时改动时自动保留冲突副本，不静默覆盖任何一方。
- **主工作台便携包 & 局域网扫码共享**：主工作台顶栏可直接一键导出/导入带 `restore.bat` 的离线便携 ZIP 包；局域网共享开启后生成 **SVG 二维码**供手机/网吧扫码直达，支持 6 位 PIN 保护、限速、指定虚拟网卡（ZeroTier / Tailscale）、断点续传与浏览器原生流式落盘。
- **滚动落盘日志、脱敏诊断包与轻量版本检查**：运行日志精确到单条指令与前后值对比并自动滚动落盘（重启不丢），支持一键导出脱敏诊断包（自动隐藏系统用户名、Steam64、PIN、令牌与 WebDAV 凭据）；设置页内置轻量 GitHub 新版检查，只提示并跳转官方发布页，不静默替换程序。

---

## 安装与获取

### 1. 直接下载单文件（推荐）

前往 [GitHub Releases](https://github.com/mu1T/cs2backup111123/releases) 下载最新版的 `cs2backup.exe`（可对照同页面的 `SHA256SUMS.txt` 校验文件完整性），放到任意文件夹双击即可运行。

### 2. Scoop 与 Winget 分发清单模板

仓库内置了面向 `v2.5.0` 的包管理器清单模板（发布正式版后将 `SHA256SUMS.txt` 中的真实 SHA-256 填入模板即可启用）：

- **Scoop 清单模板**：[`bucket/cs2backup.json`](bucket/cs2backup.json)（已配置 `checkver` 与 `autoupdate` 对接 Release 的 `SHA256SUMS.txt`）
  ```powershell
  # 填入正式版 SHA-256 后，可从本仓库或自建 bucket 安装：
  scoop bucket add cs2backup https://github.com/mu1T/cs2backup111123
  scoop install cs2backup/cs2backup
  ```
- **Winget 清单模板**：[`packaging/winget/`](packaging/winget/)（包含 `mu1T.CS2Backup.yaml`、`installer` 及 `en-US`/`zh-CN` 本地化清单，遵循 Manifest Schema 1.6.0）
  ```powershell
  # 本地校验或测试安装（发布并填入真实 SHA-256 后）：
  winget validate --manifest packaging/winget
  winget install --manifest packaging/winget
  ```

---

## 界面一览

### 1. 主工作台与明细级运行日志

打开软件自动探测本地 Steam 安装路径与账号，账号卡片展示上次备份时间与标签筛选；顶栏一键打开配置编辑器、外部 CFG 安全导入、多场景方案 / 小号克隆 / 网吧临时模式、Demo 录像清理、历史快照对比与便携 ZIP 导入导出；底部日志抽屉支持按类别筛选、展开前后值明细或一键导出脱敏诊断包。

![主工作台与结构化运行日志](img/screenshots/01-main-workbench.png)

### 2. 1:1 持枪视角工坊（Viewmodel）

实机对位标定的 3D 持枪工坊，支持 `16:9` / `4:3 拉伸` / `16:10`、左右手镜像切换、叠加当前账号准星、A/B 虚影对比和 `F11` 全屏预览，写入 `autoexec.cfg` 独立受管区块不破坏手写配置。

![1:1 持枪视角工坊](img/screenshots/02-viewmodel-workshop.png)

### 3. 2026 像素制准星工坊

内置 Dust II、Mirage、Inferno、Ancient、Nuke 五张实景地图底图和 `1x / 2x / 4x / 8x` 缩放，支持现役职业选手预设与新旧准星分享码互转。

![准星工坊](img/screenshots/03-crosshair-workshop.png)

### 4. 选择性还原与安全留底

换电脑、去网吧或大小号同步时，按 6 类自由勾选还原内容（可一键跳过画质或启动项），还原前自动留底快照与回滚点，同时识别 Steam 云同步状态，随时一键撤回。

![选择性还原](img/screenshots/04-selective-restore.png)

### 5. 画质设置与只读锁

枚举当前显示器真实支持的分辨率与刷新率，支持保存/套用画质预设与 Windows 只读防覆盖锁。

![画质设置](img/screenshots/05-video-settings.png)

### 6. 内置 CFG 编辑器

内置 5,800+ 条 CS2 指令中文说明与模糊补全，支持自定义 CFG 增删改与一键生成 `practice.cfg` 跑图模板。

![内置 CFG 编辑器与作弊提示](img/screenshots/06-config-editor.png)

### 7. 快照管理、完整性校验与差异对比

按文件内容 SHA-256 去重并以硬链接存储，支持快照备注、置顶豁免清理、一键 SHA-256 完整性校验，以及文本行级对比与语义级配置对比。

![快照差异对比](img/screenshots/07-snapshot-diff.png)

### 8. 局域网免 U 盘扫码共享

一键开启局域网服务并展示访问地址与 SVG 二维码，客户端自动发现或浏览器扫码流式下载（支持 6 位 PIN 保护、限速、指定网卡与断点续传）。

![局域网共享](img/screenshots/08-lan-sync.png)

### 9. WebDAV 增量快照云同步

独立云同步页支持坚果云、Alist、Nextcloud 与自建 NAS，密码经 Windows DPAPI 本机加密存储并在诊断包中自动脱敏；支持同步前差异预览、增量上传/拉取以及冲突自动保留副本。

![WebDAV 云同步](img/screenshots/09-cloud-sync.png)

---

## 开发与构建

### 环境要求

- **操作系统**：Windows 10 / 11 64-bit
- **Go**：1.22 及以上
- **Node.js**：22（推荐 `pnpm` 11）
- **Wails CLI**（修改 Go 绑定接口后重新生成 `frontend/wailsjs/` 时需要）：
  ```bash
  go install github.com/wailsapp/wails/v2/cmd/wails@v2.17.1
  ```

### 本地开发

```bash
git clone https://github.com/mu1T/cs2backup111123.git
cd cs2backup111123

# 安装前端依赖
cd frontend
pnpm install
cd ..

# 启动 Wails 热重载调试
wails dev
```

只预览前端交互（使用内置模拟数据，不碰本机真实 Steam 目录）：

```bash
cd frontend
pnpm dev
```

### 生产打包

根目录提供了 `build.bat`，自动完成前端构建、图标与版本号注入并编译为单文件程序：

```cmd
.\build.bat
```

### 本地门禁与浏览器冒烟测试

仓库内置 [`scripts/verify.ps1`](scripts/verify.ps1)，与 `.github/workflows/ci.yml` 保持一致，在提交前可一键运行完整本地门禁：

```powershell
# 快速循环检查（vue-tsc、vitest、go vet、go test）
powershell -ExecutionPolicy Bypass -File scripts/verify.ps1 -Fast

# 全量门禁（含前端生产构建、Go -race 竞态测试与 Windows 生产编译检查）
powershell -ExecutionPolicy Bypass -File scripts/verify.ps1
```

如需运行无头浏览器冒烟测试（验证前端页面首屏加载、关键面板交互与零控制台报错）：

```bash
cd frontend
pnpm run test:smoke
```

---

## 目录结构

```text
cs2backup111123/
├── app.go                      # Wails 暴露给前端的绑定接口
├── main.go                     # 应用入口与窗口配置
├── build.bat                   # 生产环境一键打包脚本
├── bucket/                     # Scoop 分发清单模板（cs2backup.json）
├── packaging/
│   └── winget/                 # Winget 多文件分发清单模板（1.6.0）
├── scripts/
│   ├── verify.ps1              # 本地门禁验证脚本（镜像 CI 检查）
│   └── viewmodel/              # AK-47 3D 模型打包与无损优化脚本
├── internal/
│   ├── app/                    # 业务协调、配置总览、鼠标检查、诊断包与自动备份监听
│   ├── atomicfile/             # 原子写盘、只读处理与路径安全校验
│   ├── backup/                 # Userdata/通用 CFG 备份、快照校验、留底清理与 Demo 清理
│   ├── cfgimport/              # 外部 CFG / 控制台片段安全精选解析、过滤与导入
│   ├── crosshair/              # 2026 像素制准星模型、分享码编解码与预设
│   ├── lan/                    # 局域网 HTTP 传输、断点续传、限速与 UDP 发现
│   ├── logger/                 # 结构化运行日志缓冲与滚动落盘文件输出
│   ├── profiles/               # 多场景方案、一键克隆到小号与网吧临时模式
│   ├── settings/               # 常规设置持久化与开机自启
│   ├── steam/                  # Steam 探测、账号标签、云状态、区服冲突提示与切换账号直启
│   ├── tray/                   # 系统托盘右键快捷备份与前 3 账号快捷切换
│   ├── vcfg/                   # .vcfg/.cfg 解析、受管区编辑、配置检查与确认式修复
│   ├── version/                # 编译期版本号与轻量 GitHub 新版检查
│   ├── video/                  # cs2_video.txt 读写、显示器兼容性检查与画质预设
│   ├── viewmodel/              # 持枪视角四层读取、autoexec 受管写回与预设
│   └── webdav/                 # WebDAV 增量快照同步、DPAPI 凭据加密与冲突保留
├── frontend/
│   ├── public/models/ak47/     # 精简自包含 AK-47 3D 持枪模型与姿态资产
│   ├── src/
│   │   ├── components/         # 配置总览、外部导入、多场景、Demo 清理、云同步与编辑器组件
│   │   ├── composables/        # 业务逻辑组合式函数
│   │   ├── utils/              # 纯函数工具（二维码、名片渲染、模糊搜索、3D 投影等）
│   │   └── views/              # 主工作台、局域网共享、WebDAV 云同步与网页下载页
│   └── wailsjs/                # wails generate module 自动生成的绑定层
└── img/
    ├── app_icon.ico            # 应用图标
    └── screenshots/            # README 功能截图
```

---

## 开源协议

本项目基于 [MIT](LICENSE) 许可证开源。
