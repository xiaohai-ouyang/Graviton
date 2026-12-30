# Graviton · 轻量级 Antigravity 额度查询与多账号管理工具

[![Go](https://img.shields.io/badge/Go-1.27+-00ADD8?style=flat&logo=go)](https://go.dev/)
[![Wails v2](https://img.shields.io/badge/Wails-v2.17+-DF1A29?style=flat)](https://wails.io/)
[![React 19](https://img.shields.io/badge/React-19-61DAFB?style=flat&logo=react)](https://react.dev/)
[![License: CC BY-NC-SA 4.0](https://img.shields.io/badge/License-CC_BY--NC--SA_4.0-lightgrey.svg)](https://creativecommons.org/licenses/by-nc-sa/4.0/)

**Graviton** 是一款专为 Windows 桌面打造的**轻量、纯粹合规**的 Antigravity 额度查询与多账号管理工具（同时内置轻量本地开发环境托管与桌面悬浮窗）。你可以一键收录本机已登录账号、通过 OAuth 或 Refresh Token 导入账号、切换客户端账号，并实时监控各模型组及计费窗口的剩余额度与重置时间。

> **定位说明**：与 [Antigravity-Manager](https://github.com/lbjlaq/Antigravity-Manager) 相比，Graviton **严格不包含任何反向代理（反代）功能**（遵守 Antigravity 使用规范），专注本地账号切换、导入与配额查询，并基于 Go + Wails 原生架构实现更低的体积与内存占用。

### 下载与版本渠道说明

请前往 GitHub **Releases** 页面下载对应版本：

| 渠道 | GitHub 标签 | 版本号格式 | 适用人群与特征 |
| --- | --- | --- | --- |
| **正式版（Stable）** | `Latest` | `vX.Y.Z`（如 `v0.1.0`） | 推荐大多数用户日常稳定使用；应用窗口标题为 `Graviton` |
| **候选测试版（RC）** | `Pre-release` | `vX.Y.Z-rc.N`（如 `v0.1.0-rc.3`） | 正式发布前的功能冻结验收版，适合提前体验与反馈；窗口标题带 `(RC)` 标识，侧边栏与设置页显示 `RC 候选版` 徽章 |

每个版本均同时提供：
- `Graviton-v<版本>-windows-amd64-installer.exe`：标准 Windows 安装包（自动检测 WebView2 运行时并创建快捷方式）
- `Graviton-v<版本>-windows-amd64-portable.exe`：免安装单文件便携版（开箱即用）
- `SHA256SUMS.txt`：可执行文件 SHA-256 校验和

#### 产物防篡改验真
所有 GitHub Release 产物均由公开 CI 自动构建并签发 **GitHub SLSA 构建来源证明（Artifact Attestation）**。下载后可通过以下命令验证安装包确由本仓库源码直接编译、未被二次打包篡改（详见 [SECURITY.md](./SECURITY.md)）：

```powershell
# 密码学验证构建来源（需安装 gh CLI）
gh attestation verify Graviton-v<版本>-windows-amd64-installer.exe --repo xiaohai-ouyang/Graviton

# 或核对 SHA-256 校验和（与 Release 附件 SHA256SUMS.txt 比对）
Get-FileHash .\Graviton-v<版本>-windows-amd64-installer.exe -Algorithm SHA256
```

---

## 1. 技术栈与架构设计

- **后端桌面框架**：Go + [Wails v2](https://wails.io/)。Go 负责 Windows 凭据管理、原子持久化、OAuth 刷新、额度聚合与进程生命周期控制。启用 Wails 单实例锁与 Windows WebView2 集成。
- **前端技术栈**：React 19、TypeScript、Vite 7、pnpm、Tailwind CSS v4。
  - 组件库遵循 **shadcn/ui Nova** 风格与 Radix 基础组件，Neutral 中性色彩，自适应系统深浅色主题。
  - 图标采用 **Lucide**。
  - 过渡动效使用 `motion/react`，严格遵循系统 `prefers-reduced-motion` 减少动态效果设置。
  - 状态管理采用 **Zustand**，集中纳管账号展示、并发刷新与操作锁状态。
- **存储方案**：
  - 应用配置与快照：TOML（`github.com/pelletier/go-toml/v2`）。
  - 敏感凭据：Windows 凭据管理器（Win32 Credential API `advapi32.dll`），凭据始终留在 Go 进程与系统受保护凭据库中，绝不透传至前端界面。
  - 旧版客户端存储：SQLite 数据库（`modernc.org/sqlite` + `database/sql`），纯 Go 实现，无 CGO 依赖。

---

### 运营商与流量

在「设置 → 运营商与流量」选择运营商并添加本人或已获授权的号码。添加成功后可在「流量」查看套餐余量、语音、话费与资源包。各省和套餐返回的明细可能不同。

| 运营商 | 验证方式 | GitHub 协议参考 |
| --- | --- | --- |
| 中国广电 | 短信验证码 | [ha-china-broadnet](https://github.com/aixmoyu/ha-china-broadnet) |
| 中国移动 | 短信验证码或网上营业厅 Cookie | [cn-carrier-monitor](https://github.com/yahooor/cn-carrier-monitor)、[2TS-Flow-Monitor](https://github.com/lidapao1/2TS-Flow-Monitor) |
| 中国联通 | 短信验证码或网上营业厅 Cookie | [2TS-Flow-Monitor](https://github.com/lidapao1/2TS-Flow-Monitor)、[carrier-usage-skill](https://github.com/weieast1314/carrier-usage-skill) |
| 中国电信 | 短信验证码、6 位服务密码或已有掌上营业厅登录 Token | [ChinaTelecomAssistant](https://github.com/MADAO-NW/ChinaTelecomAssistant)、[ha_china_comm](https://github.com/sfairy/ha_china_comm) |

移动短信登录时，点击「获取验证码」后按图输入文字，再点「验证并发送」。图形码看不清可以换一张，取图和输错图形码都不会占用短信重发倒计时。

电信默认使用短信登录。若发码或登录时出现拼图，请拖动拼图对齐缺口后松开，也可用方向键调整位置并按回车确认。验证通过后会继续刚才的操作。

若移动或联通要求额外验证，可切换为「改用 Cookie」，从表单打开官方营业厅。登录后按 F12，在「网络」中找到套餐余量查询请求，复制请求头中的 Cookie 值到本机表单。请勿向他人发送 Cookie、Token 或验证码。

这些查询使用社区整理的营业厅接口，可能因服务调整或设备验证而暂时不可用。应用每 30 分钟刷新一次，过期号码会保留最近一次成功的余量，并暂停后台查询，直至重新验证。

## 2. 数据存储位置

- **数据根目录**：`%LOCALAPPDATA%\Graviton`（首次启动会自动兼容迁移旧版 `%LOCALAPPDATA%\CodeTool` 数据文件）
- **账号列表文件**：`%LOCALAPPDATA%\Graviton\accounts.toml`
  - 保存格式版本（`format_version`）、账号 ID、邮箱、显示名称、创建时间、最近切换记录以及最新额度快照（分组窗口、模型列表、总剩余比例、重置时间）。
  - 账号严格按照收录顺序展示。
- **设置文件**：`%LOCALAPPDATA%\Graviton\settings.toml`
  - 保存客户端自定义覆盖路径（`client_path`）、悬浮窗与可选 AI 助手配置。
- **运营商号码**保存在 `%LOCALAPPDATA%\Graviton\telecom_accounts.toml`，包含完整手机号、备注、用量快照和短信冷却记录。界面脱敏仅影响显示。
- **系统凭据库**：
  - 运营商会话保存在 `Graviton/Telecom/<account-id>`。应用不保存短信验证码和服务密码。
  - 各收录账号独立凭据：`Graviton/Antigravity/<account-id>`（自动兼容读取并迁移旧版 `CodeTool/Antigravity/<account-id>`）
  - 现代客户端（≥ 2.0.0）当前激活凭据为 `gemini:antigravity-unified` 或 `gemini:antigravity`
- **旧版客户端本地数据库**：
  - `%APPDATA%\Antigravity\User\globalStorage\state.vscdb`
  - 便携版路径：`<client_dir>\..\data\user-data\User\globalStorage\state.vscdb`

---

## 3. 客户端兼容性与切换机制

首版全面兼容经典桌面版 Antigravity 的新旧登录体系：

### 3.1 新版经典客户端（≥ 2.0.0）
- **切换前请保存工作。** Graviton 先请求 Antigravity 退出。若客户端驻留在托盘或未及时响应，Graviton 会结束已确认的旧客户端和随它启动的语言服务。若检测到多个主实例，请先退出多余实例。
- 普通「切换」与桌面快捷方式共用默认环境。要使用账号专属的偏好、窗口状态、会话和缓存，请在「额度 → Antigravity → 当前账号 → 查看明细」中选择「打开独立环境」。原有目录 `%LOCALAPPDATA%\Graviton\profiles\antigravity\<账号 ID>` 会继续保留。
- 对于 2.40 及以上的经典客户端，Graviton 会在旧进程退出后同步 Windows 里的统一会话和兼容会话。首次切换时，写入并校验成功后才创建统一会话标记。不会把账号令牌另存为明文文件。
- 首次出现安装向导请完成或跳过。首次启动最多等待 5 分钟，已显示过向导时最多等待 20 秒。若启动后暂时无法确认登录状态，请在客户端中核对账号。
- Windows 登录凭据、项目文件和 `~/.gemini` 下的语言服务数据仍由客户端共享。请勿同时运行多个账号环境。删除账号记录会保留本地环境，删除后重新收录将分配新目录。
- **Gemini 额度**优先显示官方分组。若汇总中缺少 Gemini 窗口，刷新后显示可用 Gemini 文本模型中最低的剩余额度及对应重置时间，不推算周限额或 5 小时限额。
- **AI 账号自动刷新**可在「设置 → 外观与偏好」调整。默认启动后刷新一次，Antigravity 当前账号每 5 分钟、其他账号每 30 分钟刷新，千问、DeepSeek、MiniMax 各自每 5 分钟刷新。普通切号成功后刷新目标账号，有重置时间的额度在重置 30 秒后补查。间隔填 0 可暂停该类自动查询，手动刷新和运营商流量不受影响。

### 3.2 旧版客户端（< 2.0.0）
- **数据库注入**：
  1. 提示并关闭正在运行的 Antigravity 进程；
  2. 验证 `state.vscdb` SQLite 数据库结构（确保 `ItemTable` 存在）；
  3. 使用 SQLite 在线备份在内存中保存数据库快照；
  4. 在事务中更新 `antigravityUnifiedStateSync.oauthToken` 与 `antigravityUnifiedStateSync.userStatus`（Protobuf 序列化结构），并写入 `antigravityOnboarding = true`；
  5. 提交事务后重新启动客户端。

---

## 4. 健壮性与失败恢复机制

1. **TOML 文件损坏保护**：
   - 启动或读取 `accounts.toml` / `settings.toml` 时，若发现文件损坏或格式版本高于当前工具支持上限，工具**不会闪退**，而是自动将损坏文件重命名备份为 `<file>.corrupt.<timestamp>` 并汇报原因，安全初始化空列表。
2. **原子文件写入**：
   - 保存时先写入同目录下的 `.tmp` 临时文件，执行 `Sync()` 强制刷盘后关闭，再通过 Windows `MoveFileExW(MOVEFILE_REPLACE_EXISTING | MOVEFILE_WRITE_THROUGH)` 进行原子替换，杜绝断电或崩溃导致的半写坏文件。
3. **凭据事务保护**：
   - 收录账号时，在资料准备完成后写入独立凭据，再提交 TOML。若保存失败，会清理新凭据或恢复原有凭据。
   - 删除账号：先更新并原子提交 TOML 列表，再清理独立凭据。
4. **切换失败恢复**
   - 无法确认旧实例退出时停止写入。新进程启动前发生错误会尝试恢复原登录凭据和缓存，并在恢复成功后尝试重新打开原客户端。快照仅保留在内存中。
   - 新进程启动后，即使登录校验超时或客户端因更新而重启，也不会主动关闭新实例或覆盖它使用中的会话。若仅切换时间保存失败，会保留已完成的切换并单独提示。
5. **并发操作互斥**：
   - 内部维护全局操作锁，防止收录、刷新、切换和删除请求并发冲突。重叠请求立即返回 `{code: "BUSY", message: "系统正在处理其他操作，请稍候"}`。
   - 每批最多并发查询 3 个账号，全部拉取完成后一次写盘。
6. **网络与接口退避**：
   - 三级候选端点回退机制：`Daily` ➔ `Sandbox` ➔ `Prod`。
   - 401 自动执行一次强制 Token 刷新并重试；403/429/网络中断保留上次成功快照并在界面给出明确提示；`invalid_grant` 引导用户在客户端重新登录。

---

## 5. 编译与打包

### 环境要求
- Windows 10 / 11 64-bit
- Go 1.27+
- Node.js 20+ & pnpm 11+
- Wails CLI v2.17+
- NSIS 3.10+（用于生成安装包）

### 运行测试
```powershell
# 运行全部 Go 单元测试（凭据、持久化、OAuth、额度、客户端注入）
go test -v ./...

# 前端类型检查与生产构建
cd frontend
pnpm build
cd ..
```

### 构建桌面应用与安装包
```powershell
# 1. 本地调试打包（仅验证构建，不产生 Git 提交与 Tag）
.\scripts\release.ps1 -NoGit

# 2. 规范发包（校验 SemVer 与 changelog.json -> 同步配置 -> 跑测试 -> 提交 -> 编译打包 -> 归档 -> 打 Tag，不自动 push）
.\scripts\release.ps1 -Version 0.1.0-rc.1
```

归档产物位于 `dist\v<版本>\`：
- Windows 安装程序：`dist\v<版本>\Graviton-v<版本>-windows-amd64-installer.exe`
- 便携可执行文件：`dist\v<版本>\Graviton-v<版本>-windows-amd64-portable.exe`
- 完整性校验文件：`dist\v<版本>\SHA256SUMS.txt`

---

## 6. 版本规范、更新日志与发包流程

### 6.1 版本号语义（SemVer 双通道）
Graviton 采用 **正式版（`X.Y.Z`）+ 候选版（`X.Y.Z-rc.N`）** 双通道语义化版本规范：

| 格式示例 | 含义与适用场景 |
| --- | --- |
| `0.1.0` -> `0.1.1`（`PATCH`） | 纯 Bug 修复、稳定性或性能小修，不新增大功能、不破坏配置结构 |
| `0.1.0` -> `0.2.0`（`MINOR`） | 新增完整功能模块或明显新特性且向下兼容旧配置 |
| `0.x.y` -> `1.0.0`（`MAJOR`） | 产品进入稳定里程碑，或存在不向后兼容的数据/配置结构大改 |
| `0.1.1-rc.1`（`RC 候选版`） | `0.1.1` 正式发包前的功能冻结验收包；验收通过后转正为 `0.1.1`，若有修复则递增 `0.1.1-rc.2` |

> **Windows 四段版本号映射**：Windows Manifest 与 NSIS `VIProductVersion` 仅支持纯数字 `X.Y.Z.0`。发包脚本会自动从 `VERSION` 提取纯数字 `X.Y.Z` 写入 `wails.json`，同时将完整 SemVer（如 `0.1.0-rc.1`）同步至 `frontend/package.json`、Go `-ldflags`、Git Tag、归档文件名及应用内界面展示。

### 6.2 单一真相源与更新日志维护
- **`VERSION`**：版本号唯一真相源（仅存放一行如 `0.1.0-rc.1`）。
- **`changelog.json`**：结构化更新日志源数据，Go 通过 `//go:embed` 编译期嵌入并向前端提供强类型接口（侧边栏版本徽章与设置页「关于与更新日志」均可查看）。
  - 变更类型（`type`）支持：`feat`（新增）、`fix`（修复）、`perf`（优化）、`change`（变更）、`breaking`（重大变更）。
- **`CHANGELOG.md`**：由 `scripts/release.ps1` 根据 `changelog.json` 自动生成，请勿手动编辑。

### 6.3 标准发包步骤
1. 在根目录 `changelog.json` 的 `releases` 首位新增目标版本条目（如 `0.1.0-rc.1` 或 `0.1.0`）。
2. 执行 `.\scripts\release.ps1 -Version <目标版本>`（可先加 `-DryRun` 预览，或 `-SyncOnly` 仅同步文件与生成 `CHANGELOG.md`）。
3. 验收 `dist\v<版本>\` 中的安装包与便携版；确认无误后手动执行 `git push && git push origin v<版本>`，若已关联 GitHub 仓库，`.github/workflows/release.yml` 将自动构建并发布 GitHub Release（`-rc.` 标签自动标记为 Pre-release）。

---

## 7. 移植来源与开源许可证

本项目核心 OAuth 流程、Google Cloud Code Quota Summary 解析规范、Base64 哨兵机制以及 Antigravity 客户端进程定位/SQLite 注入逻辑移植自开源项目：

- **上游项目**：[lbjlaq/Antigravity-Manager](https://github.com/lbjlaq/Antigravity-Manager)
- **固定基线提交**：[`0067fe045ddd77f4462ea8e2c25384839d869f32`](https://github.com/lbjlaq/Antigravity-Manager/commit/0067fe045ddd77f4462ea8e2c25384839d869f32) (Release v5.0.0)
- **开源许可证**：遵循 [Creative Commons Attribution-NonCommercial-ShareAlike 4.0 International (CC BY-NC-SA 4.0)](https://creativecommons.org/licenses/by-nc-sa/4.0/) 许可证。
