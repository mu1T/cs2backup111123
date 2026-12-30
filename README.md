# CS2 个人配置备份工具（CS2 Config Backup & Sync）

平时在家里电脑、宿舍、网吧之间来回切，或者重装系统、换新显示器、大小号之间倒腾配置的时候，CS2 的准星、键位、启动项、持枪视角和 `autoexec.cfg` 很容易被覆盖或者直接找不回来。

这个工具用 Go（Wails v2）+ Vue 3 写成一个单文件桌面程序（`cs2backup.exe`，双击即用，不用装运行库），把平时折腾 CS2 配置最容易踩坑的事收进一个界面里。

---

## 核心功能

- **多账号管理、免密切号与直启 CS2**：自动识别本机 Steam 目录与记住密码的账号，不存明文密码；检测到 `cs2.exe` 正在运行时拦截切号。支持在设置里开启「切号后默认启动 CS2」，切号弹窗可直接勾选并选择启动**国服（`-perfectworld`）**、**国际服（`-worldwide`）**或沿用账号启动项。
- **双轨备份 + 启动项同步 + CS2 退出自动备份**：同时管理 `userdata/<AccountID>/730`、`game/csgo/cfg`（支持最多 3 级子目录）和账号 CS2 启动项；支持把一套启动项一键同步到多个小号。关闭 CS2 后后台静默检测改动并自动创建快照，收进托盘也不弹窗打扰。
- **选择性还原、Steam 云状态提示与一键撤销**：跨机器或跨账号同步时支持按 **6 大分类**自由勾选（按键绑定、游戏参数、画质设置、机器参数、CS2 启动项、其他文件），还原前自动留底快照与回滚点，同时识别该账号的 Steam 云同步状态并给出防覆盖提醒。
- **账号配置总览、四分区可视化调节与「配置名片」**：聚合读取四层配置优先级（默认 < 机器 < 账号 < `autoexec.cfg`/启动项），支持鼠标灵敏度（含实时 `eDPI` / `360° 距离`）、雷达与 HUD、网络与帧率显示、音频与视觉共 32 项参数的可视化滑杆/开关调节（只写 `autoexec.cfg` 受管区，绝不改游戏原 `.vcfg`）；支持一键导出高清 PNG 图片名片、纯文本或 Markdown 清单发群分享。
- **按键绑定、自定义脚本与模糊搜索**：直观查看并管理所有按键与 `alias`/`toggle`/按住释放等自定义脚本，内置模糊中文搜索（搜「前进」「跳投」「烟雾」即可命中对应指令），改键与脚本统一写入 `autoexec.cfg` 受管区并自动检测手写冲突与官服合规限制。
- **配置检查（Config Doctor）与确认式一键修复**：自动排查 `.cfg.txt` 双后缀、UTF-8 BOM 头、有 `autoexec.cfg` 但缺 `+exec autoexec.cfg`、过时 CS:GO 启动参数、SOCD/多动作违规链与 Steam 云冲突；对前 4 类机械问题支持二次确认后带 `.bak` 留底一键修复。
- **1:1 持枪视角工坊 & 2026 像素制准星工坊**：基于实机标定的 Source 2 Hor+ 投影和 Three.js 3D 预览持枪位置、4:3 拉伸、左右手与 A/B 虚影对比；准星工坊支持新旧分享码转换与五张主流竞技地图实景缩放预览。
- **内置 CFG 编辑器（5,800+ 指令词典 + 跑图模板）**：基于 CodeMirror 6，支持中文反查与自动补全、高亮提示 `sv_cheats 1` 指令；支持自定义 CFG 的新建、重命名、留底删除，以及一键生成离线跑图练习模板 `practice.cfg`。
- **主工作台便携包 & 局域网扫码共享**：主工作台顶栏可直接一键导出/导入带 `restore.bat` 的离线便携 ZIP 包；局域网共享开启后直接生成 **SVG 二维码**供手机/网吧扫码直达，支持 6 位 PIN 保护、限速、指定虚拟网卡（ZeroTier / Tailscale）、断点续传，网页端下载大包直接走浏览器原生流式落盘，不吃满内存。
- **滚动落盘日志、脱敏诊断包与轻量版本检查**：运行日志精确到单条指令与前后值对比并自动滚动落盘（重启不丢），支持一键导出脱敏诊断包（自动隐藏系统用户名、Steam64、PIN 与令牌）；设置页内置轻量 GitHub 新版检查，只提示并跳转官方发布页，不静默替换程序。

---

## 界面一览

### 1. 主工作台与明细级运行日志

打开软件自动探测本地 Steam 安装路径与账号，顶栏一键打开配置编辑器、历史快照对比，以及便携 ZIP 导出/导入；底部日志抽屉支持按类别筛选、展开前后值明细或一键导出脱敏诊断包。

![主工作台与结构化运行日志](img/screenshots/01-main-workbench.png)

### 2. 1:1 持枪视角工坊（Viewmodel）

实机对位标定的 3D 持枪工坊，支持 `16:9` / `4:3 拉伸` / `16:10`、左右手切换、叠加当前账号准星、A/B 虚影对比和 `F11` 全屏预览，写入 `autoexec.cfg` 独立受管区块不破坏手写配置。

![1:1 持枪视角工坊](img/screenshots/02-viewmodel-workshop.png)

### 3. 2026 像素制准星工坊

内置 Dust II、Mirage、Inferno、Ancient、Nuke 五张实景地图底图和 `1x / 2x / 4x / 8x` 缩放，支持现役职业选手预设与新旧准星分享码互转。

![准星工坊](img/screenshots/03-crosshair-workshop.png)

### 4. 选择性还原与安全留底

换电脑、去网吧或大小号同步时，按 6 类自由勾选还原内容（可一键跳过画质），还原前自动留底快照与回滚点，随时一键撤回。

![选择性还原](img/screenshots/04-selective-restore.png)

### 5. 画质设置与只读锁

枚举当前显示器真实支持的分辨率与刷新率，支持保存/套用画质预设与 Windows 只读防覆盖锁。

![画质设置](img/screenshots/05-video-settings.png)

### 6. 内置 CFG 编辑器

内置 5,800+ 条 CS2 指令中文说明与模糊补全，支持自定义 CFG 增删改与一键生成 `practice.cfg` 跑图模板。

![内置 CFG 编辑器与作弊提示](img/screenshots/06-config-editor.png)

### 7. 快照管理、置顶保护与差异对比

按文件内容 SHA-256 去重并以硬链接存储，支持快照备注、置顶豁免清理，以及文本行级对比与语义级配置对比。

![快照差异对比](img/screenshots/07-snapshot-diff.png)

### 8. 局域网免 U 盘扫码共享

一键开启局域网服务并展示访问地址与 SVG 二维码，客户端自动发现或浏览器扫码流式下载（支持 6 位 PIN 保护、限速、指定网卡与断点续传）。

![局域网共享](img/screenshots/08-lan-sync.png)

---

## 开发与构建

### 环境要求

- **操作系统**：Windows 10 / 11 64-bit
- **Go**：1.22 及以上
- **Node.js**：18 及以上（推荐 `pnpm`）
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

### 测试与检查

```bash
# Go 静态检查与全量测试
go vet ./...
go test -count=1 ./...

# 前端类型检查（含 Go <-> TS 绑定契约校验）、单元测试与生产构建
cd frontend
npx vue-tsc --noEmit
npx vitest run
npx vite build
```

---

## 目录结构

```text
cs2backup111123/
├── app.go                      # Wails 暴露给前端的绑定接口
├── main.go                     # 应用入口与窗口配置
├── build.bat                   # 生产环境一键打包脚本
├── internal/
│   ├── app/                    # 业务协调、配置总览、诊断包导出与自动备份监听
│   ├── atomicfile/             # 原子写盘、只读处理与路径安全校验
│   ├── backup/                 # Userdata/通用 CFG 备份、3级子目录、快照、选择性还原与编辑器
│   ├── crosshair/              # 2026 像素制准星模型、分享码编解码与预设
│   ├── lan/                    # 局域网 HTTP 传输、断点续传、限速与 UDP 发现
│   ├── logger/                 # 结构化运行日志缓冲与滚动落盘文件输出
│   ├── settings/               # 常规设置持久化与开机自启
│   ├── steam/                  # Steam 探测、账号扫描、云状态识别、启动项与切号直启
│   ├── vcfg/                   # .vcfg/.cfg 解析、受管区编辑、配置检查与确认式修复
│   ├── version/                # 编译期版本号与轻量 GitHub 新版检查
│   ├── video/                  # cs2_video.txt 读写、显示模式枚举与画质预设
│   └── viewmodel/              # 持枪视角四层读取、autoexec 受管写回与预设
├── frontend/
│   ├── src/
│   │   ├── components/         # 配置总览、名片导出、编辑器、设置、日志抽屉等组件
│   │   ├── composables/        # 业务逻辑组合式函数
│   │   ├── utils/              # 纯函数工具（二维码、名片渲染、模糊搜索、3D 投影等）
│   │   └── views/              # 主工作台、局域网共享与网页流式下载页
│   └── wailsjs/                # wails generate module 自动生成的绑定层
└── img/
    ├── app_icon.ico            # 应用图标
    └── screenshots/            # README 功能截图
```

---

## 开源协议

本项目基于 [MIT](LICENSE) 许可证开源。
