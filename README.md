<p align="center">
  <img src="https://raw.githubusercontent.com/DGZSbot/ai-icon/refs/heads/main/WorkBuddy.png" alt="WorkBuddy2API" width="120">
</p>

<h1 align="center">WorkBuddy2API Panel</h1>

<p align="center">
  <b>CodeBuddy / WorkBuddy 多账号网关 · Chat Completions、Responses、Messages 与 MCP · 附 React 管理面板</b><br>
  React 19 面板 · OAuth 浏览器登录 · 国内/国际双域账号池 · 熔断与冷却 · 会话粘性 · 定时签到/保活/旅行/成长任务 · <b>SQLite 持久化</b> · 流式 / 非流式
</p>

<p align="center">
  <img alt="Go" src="https://img.shields.io/badge/Go-1.22.5-00ADD8?logo=go&logoColor=white&style=flat-square">
  <img alt="Frontend" src="https://img.shields.io/badge/Frontend-React_19_%2B_Vite-61DAFB?logo=react&logoColor=white&style=flat-square">
  <img alt="Storage" src="https://img.shields.io/badge/Storage-SQLite_(pure_Go)-003B57?logo=sqlite&logoColor=white&style=flat-square">
  <img alt="API" src="https://img.shields.io/badge/API-OpenAI_Compatible-412991?style=flat-square">
  <img alt="Deploy" src="https://img.shields.io/badge/Deploy-Single_Binary%20%7C%20Docker-2496ED?style=flat-square">
</p>

---

## 本仓库说明与演进状态

- **项目渊源**：
  - 原始项目为 `Sliverkiss/workbuddy2api`（已删库）。
  - 直接上游为 [`linguo2625469/workbuddy2api-panel`](https://github.com/linguo2625469/workbuddy2api-panel)，该仓库于 **2026-10-21** 声明停止维护（原版最后一个提交 `73a7560`，面板版本 `1.13.0-panel`；本分支当前版本为 `1.15.1-panel`）。停更原因（上游收紧非官方客户端反代、作者精力有限、非法转卖泛滥）其声明依然适用于整个行业现状，请自行评估账号风控风险。
  - 当前仓库 [`inuyume/workbuddy2api-panel`](https://github.com/inuyume/workbuddy2api-panel) 是在 `linguo2625469` 停更基线之上继续独立演进的个人维护分支。
- **维护方式披露**：本仓库近期代码修改、测试与文档更新由 AI 编码助手辅助完成，合并与发布由仓库所有者决定。
- **许可证**：保持 **MIT License**（详见文末）。

> ⚠️ **使用边界**：仅限本人已授权账号、本机或私有环境自用（签到 / 保活 / 个人工具接入）。**禁止**批量注册小号分发额度、二次加壳捆绑卡密、对外收费售卖中转。详见 [使用声明（必读）](#使用声明必读)。

### 本分支相对 `linguo2625469` 原版（`73a7560`）的改动

| 阶段 | 状态 | 内容 |
|---|---|---|
| 面板迁移 | ✅ 已完成（`25d122e`） | 管理面板从原生 JS 重写为 **React 19 + TypeScript + Vite + Tailwind v4 + shadcn/ui (Base UI)**，构建产物经 `go:embed` 嵌入二进制；保留严格 CSP、密钥鉴权与单文件分发。 |
| 阶段 1：Bug 修复 | ✅ 已完成 | 修复提示词与 `global.enabled` 在线配置「假热生效」；`unapproved channel` 误判内容审核导致全局 system 替换；`{"code":11-128,...}` 非标准 JSON 与 11-128 形态变体漏判；提示词降级全局串扰（改为按 system 指纹分桶）；「保存任何配置都提示一堆需重启字段」（改为新旧差分）；入口 HTML 增加 `Cache-Control: no-cache` 防升级白屏；新增 `prompt.text` 内联提示词与 `GET /panel/api/prompt`。 |
| 阶段 2：清理残留 | ✅ 已完成 | 删除不再参与编译的旧版 `app.js` / `index.html` / `mobile.js` / `mobile.css`（其中旧 `app.js` 还带有社区多个二开都在修的 `rateLimitMeta` 未声明 `detail` 导致账号池整表空白 bug）。 |
| 阶段 3：SQLite 切换 | ✅ 已完成 | 引入纯 Go 驱动 `modernc.org/sqlite`（`CGO_ENABLED=0` 跨平台单文件编译不变）。账号池运行态、用量聚合桶、积分变动流水、请求元数据日志、定时任务执行历史统一存入 **SQLite（`data/workbuddy.db`）**；首次启动自动导入旧 JSON/JSONL 文件并备份为 `.migrated-bak`。`config.json` 与 `auths/*.json` 保持文件存储。 |
| 阶段 4：对话协议 | 已实现 | 增加 Anthropic Messages、OpenAI Responses、Token 本地估算、模型别名、函数调用与托管搜索，共用账号调度、用量统计和错误处理。 |
| 阶段 5：联网与媒体 | 已实现 | 搜索、网页读取、图片生成与编辑、异步视频任务、生成模型目录和无状态 MCP 工具接口。视频任务归属和回执写入 SQLite。 |
| 阶段 6：运维与面板 | 已实现 | 首页双色积分条、按账号查看临期余额、明细表对齐和移动端排序、单账号保活、撤销授权停用、刷新写回保护、后台任务并发控制和日志隐私设置。 |
| 稳定性与排障 | 已实现（`v1.15.1`） | 三协议共享入站保护，明确的上游鉴权与账号限制处置，SQLite 请求失败原因、任务历史筛选和脱敏导出。 |

## 使用声明（必读）

本项目的开发初衷只有一个：**方便个人管理自己的 CodeBuddy / WorkBuddy 账号**——自动签到、保活、给自己的本地工具提供一个 OpenAI 兼容入口。它是免费、开源、按「原样」提供的个人自用工具。

近期我们发现有人将同类项目用于以下行为：

- **批量注册小号 / 收购账号，对外提供付费 API、共享池、代充等业务**；
- **二次加壳、捆绑卡密（授权码）售卖**，或以「公益服」「低价中转」等名义变相收费分发。

我们明确声明：

1. **一切商用 / 售卖行为与本项目及历代作者无关。** 因使用非官方网关产生的账号封禁、条款违约与法律风险由行为人自行承担。
2. **批量注册与转售接口配额违反目标平台服务条款。** 请使用官方客户端与官方开放渠道进行商业接入。
3. **请勿购买任何「收费版」「卡密版」「公益中转版」。** 任何加壳、加密、捆绑收费的「版本」都是他人篡改的产物，无法审计，存在被植入后门、回传窃取 `auths/` 中明文 `accessToken` / `refreshToken` 的风险。**你付钱买到的不是本项目，而是把账号交给陌生人的机会。**
4. **关于 MIT 协议与署名的诚实说明。** MIT 赋予代码层面的自由（包括修改与商用授权层面），但**不赋予**以原作者或本仓库名义宣传、售卖、捆绑分发或要求维护者提供支持与背书的权利。请保留 LICENSE 与原始出处署名。

如果你的用途是管理自己的账号，欢迎正常使用与反馈。

## 项目简介

WorkBuddy2API 是一个自托管的多账号网关，接入腾讯 CodeBuddy / WorkBuddy（国内 `copilot.tencent.com` / `codebuddy.cn`、国际 `workbuddy.ai`）。

- 官方不对外提供 OpenAI 形态的开放 API。本项目通过 **OAuth 设备授权**（面板「添加账号」或 `login.sh`）获取本人账号凭证，在网关侧完成 token 自动刷新、多账号池调度、故障切换与流量治理；
- 面向**个人多账号**场景：多号共享、单号故障自动换号、冷却 / 熔断防止雪崩、会话粘性保证多轮上下文不跳号；
- 客户端可按需选择 OpenAI Chat Completions、OpenAI Responses 或 Anthropic Messages 对话格式。协议转换在网关内完成，实际可用模型、工具和计费以授权账号的上游能力为准。

## 核心能力

| 能力 | 说明 |
|---|---|
| 🔑 **OAuth 一键登录** | 面板内浏览器完成设备授权，凭证落盘 `auths/` 并**热加载进池（免重启）**；也支持 `login.sh` 命令行流程与 cockpit JSON 导入 |
| 🔄 **多账号池与双域调度** | 国内（`cn:`）/ 国际（`global:`）分域调度；加权随机（成本分层 + 快过期积分加权 + 闲置补偿）/ 轮询 / 顺序耗尽三种策略，支持账号顺序与热切换 |
| 🛡️ **熔断、冷却与错误分流** | 429 软冷却 600s 起指数退避（封顶 `soft_rate_max`）、6004 模型级冷却与切模型豁免、402 硬冷却至次日 04:00、404 固定 60s 短冷却、6021 排队满载不罚号、连续 12153 才判 session 死 |
| 🧲 **会话粘性** | 客户端传 `conversation_id` 或按 `system + 首条 user` 派生稳定会话键；同一会话优先绑定同一账号，TTL 滚动续期，失败自动解绑，可镜像 Upstash Redis |
| ⏰ **定时任务** | 签到（09/21 点，自动跑连登兑换与抽奖）、活跃上报（10 点，含 streak 自检）、猫猫旅行（09/21 点）、Token 保活（22 点）、夜猫子补足（23 点）、成长任务队列（01 点）与任务补领清扫（每 15 分钟），全部独立开关 |
| ⚡ **流式 + 非流式** | 出站强制 `stream:true`；SSE 按 OpenAI 规范白名单重建；非流式由本地聚合为单响应 |
| 🧠 **推理模型兼容** | DeepSeek 思维链注入、`reasoning_content` 多轮回填、`reasoning_effort` 档位按上游目录自动降级 |
| 🛠️ **原生工具调用标记还原** | 上游未返回结构化 `tool_calls` 而把原生 DSML 标记文本吐进正文时，流式与非流式均可识别并还原为 `tool_calls` |
| 🔍 **联网与工具** | Messages / Responses 托管搜索；`/v1/search`、`/v1/fetch` 和独立搜索 provider `/v1/search/messages`；`/mcp` 提供 7 个工具 |
| **媒体生成** | 图片生成、图片编辑和视频异步提交/查询；「模型与档位」按对话、图片、视频分别列出模型 ID |
| 💬 **提示词体系 + 指纹脱敏** | `passthrough`（默认）/ `append` / `custom` 三模式，支持 `prompt.text` 内联编辑并热生效；误报降级按 system 指纹分桶隔离；请求体指纹黑名单清洗可开关 |
| 💾 **SQLite 统一持久化** | 纯 Go `modernc.org/sqlite`（无 CGO 依赖）；池运行态、用量桶、积分流水、请求日志与任务执行记录全部入库；支持旧 JSON/JSONL 自动一次性迁移与 `.migrated-bak` 备份 |
| 🖥️ **Web 管理面板** | React 19 + Vite + shadcn(Base UI) 内嵌单页（`go:embed`），明暗主题、手机端适配、账号池运维、用量与积分分析、模型档位查询、在线热配置、运行日志与任务中心 |

## 🎯 成长任务与日常福利

### 一键完成（纯 API，自动推进 + 自动领奖）

面板「账号池 → 任务」支持单个执行或一键全做，「任务中心」支持全账号扫描 + 按账号串行队列执行（账号间并发 1–3）。核心覆盖的成长任务包括：

| 任务 code | 奖励参考 | 一键完成方式 |
|---|---|---|
| `first_buddy` | +300c +8e | 解锁上报 → 同意协议 → 领养第一只 Buddy（修复了原版缺前置 report 的问题） |
| `create_canvas` | +300c +5e | 设计画布创建事件组（Ardot 遥测） |
| `chat_5` | +100c | 对话活跃上报 ×5（自动补足差额） |
| `Model_chat_GLM5.2` | +100c +5e | glm-5.2 真实短对话一次 |
| `RichMeow_Chat` | +100c +5e +UR Buddy | 桌面端对话事件链（6 事件，含成功回执） |
| `Buddy_App` / `Buddy_App_QQ` | +100c / +50c +5e | 应用「发现→进入→授权」事件链（企鹅教师助手共用链） |
| `automation_1` | +100c +5e | 定时任务创建成功事件 |
| `Library_read` | +100c +5e | 资料库阅读点击（web 域上报） |
| `template_5` | +100c +5e | 模板使用事件组 ×5 |
| `playbook_prompt` | +100c +5e | 灵感案例「做同款」发送事件 |
| `expert_5` / `Expert_team_use_3` | +100c +5e | 真实专家/专家团召唤+使用链 ×5 / ×3（拉真实专家 → 真实对话 → 使用事件） |
| `Hp_Appearance` | +100c +5e | 主题设置 + 皮肤生效事件 |
| `Expert_lighthouse` | +100c +5e | 轻量云专家召唤+使用链（真实对话 requestId，可免费领一个月轻量服务器） |
| `skill_1` | +100c +5e | 真实对话 + 技能加载事件（`skill_info`） |
| `black_cat` | 按活动 | 夜猫子任务补足（另有独立 23 点排程） |
| `school_season` / `Sequential_Tasks_1..7` | 按活动 | 小程序口径（`X-Client-Platform: miniprogram`）专属任务与 Sequential 连环任务，扫描时自动合并 mp 口径待办 |

- **不可自动的任务**：如 `Expert_Philanthropy`（公益捐款，服务端领奖校验真实捐赠回执）等需要线下/微信真实身份认证的任务不做，面板提供操作指引。
- **任务执行语义**：行为计分接口是 `/v2/report`，不同任务认不同客户端指纹（CLI / 桌面 `WorkBuddy` / Web / 小程序）。上报 HTTP 200 ≠ 计分成功——网关在执行后会**轮询回读任务进度**，达标后自动调用 Web 域领奖接口。行为事件按天幂等，重复执行不会重复扣资源。
- **限时补偿可观测**：官方补偿（例如「模型服务异常额外补偿积分」）走**先查 `compensation-status` 再决定是否领**：账号侧能查到待领活动才调领取，查询失败与领取失败显式告警，避免「没活动 / 已领过 / 领取失败」被压成同一状态导致补偿静默过期。每日签到排程同步执行该「查→领」逻辑。

<details>
<summary><b>开学季活动逆向存档（活动已于 2026-09-24 结束，仅留档）</b></summary>

- 官方「AI 好 Buddy，开学有好礼」小程序活动 5 个任务中的分享、桌面体验、对话 3 次、专家召唤 4 项曾实现纯 API 闭环；学生认证需微信真实认证不做。
- 小程序口径成长任务 `school_season`（需带 `activityId=school_open_day_2026`）与 `Sequential_Tasks_1` 的判据与 mp 头规则仍保留在代码中（`internal/panel/autotask.go`、`internal/upstream/school*.go`），其中 Sequential 系列任务在后续新活动中仍会按通用链复用。
- 活动配置 `schoolVouchers` 面板端点仍保留只读券码查询。

</details>

### 连登兑换与抽奖（自动）

成长中心连登档位（连续登录 7 / 14 / 28 天）兑换后发放积分、能量、补签卡和**抽奖次数**（抽奖次数只能从兑换获得）。网关将其挂在每日签到排程末尾自动闭环：

1. 查连登档位状态 → 已解锁且未兑换的档位自动兑换（`{tier, client_token}`）；
2. 查抽奖次数 → 有次数自动全部抽完并记日志。

### 任务中心（面板视图）

- **全账号扫描**：一键拉取每个账号未完成且支持自动化的成长任务（含小程序口径合并）；
- **执行队列**：按账号排队执行——账号内串行（与单任务/一键全做共用互斥锁，重复点击返回 409 而不会并发跑两遍），账号间可选并发（1–3），每条进度实时更新；
- **日志分频道**：运行日志支持按「任务 / 对话 / 系统」频道筛选，避免对话日志淹没任务结果；
- **任务执行记录入库**：签到、活跃上报、Token 保活以及余额刷新失败等事件异步写入 SQLite `task_runs`。在「运行日志 → 任务历史」按时间、账号、任务类型、结果筛选和导出。这里展示的是调度器实际记录的事件，未记录的任务不推算为成功。

## 架构总览

```mermaid
flowchart LR
    Client["客户端 / SDK<br/>Chat · Responses · Messages · MCP"] --> H

    subgraph GWI["WorkBuddy2API 网关（默认 :7863）"]
        H["HTTP Handler<br/>鉴权 · 提示词改写 · 粘性 · 轮转重试"] --> P
        H --> LOG["reqlog / usage"]
        H --> MEDIA["联网 / 媒体工具"] --> P
        T["定时调度 Scheduler<br/>签到 / 活跃 / 旅行 / 保活 / 夜猫子 / 成长 / 清扫"] --> P
        T --> TR["task_runs 异步队列"]
        P["账号池 Pool<br/>分域策略 · 成本分层 · 熔断冷却 · 在途租约"] --> U
        S["会话粘性路由"] -. 绑定镜像 .-> REDIS
        P --> U["上游 Client<br/>ChatHTTP SSE · 短 RPC"]
    end

    AUTH[("auths/*.json<br/>明文凭证（文件 0600）")]
    CFG["config.json<br/>配置文件（深合并热更新）"]
    DB[("data/workbuddy.db<br/>SQLite（WAL）")]
    REDIS[("Upstash Redis<br/>可选：池快照 + 粘性镜像")]
    CB["CodeBuddy / WorkBuddy 上游<br/>copilot.tencent.com · workbuddy.ai · codebuddy.cn"]

    P <--> AUTH
    H --> CFG
    P --> DB
    LOG --> DB
    MEDIA -->|视频任务| DB
    TR --> DB
    U -->|"chat/completions (SSE)"| CB
    U -->|"billing / auth / growth / report"| CB
```

### 请求改写管线

上游请求出站前统一经过 `internal/upstream/payload.go` 与 `thinking.go` / `sanitize.go` 处理：强制 `stream:true`、`developer` 角色归一、`tool_choice` 归一、`image_url` 字符串兼容为 OpenAI 对象形态、DeepSeek 思维链注入与 `reasoning_effort` 档位降级、`reasoning_content` 多轮回填、可选指纹脱敏。域前缀 `cn:` / `global:` 只在网关内部用于选号与选域，出站前剥除还原为裸模型名。

## 快速开始

### 环境要求

- **运行**：Docker + Docker Compose（服务器推荐）或 Linux / macOS / Windows 单文件二进制（无需 Docker，无需 Node）；
- **源码构建**：Go ≥ 1.22.5（`go.mod` 声明 `go 1.22.5`，自动工具链会拉取匹配版本）、Node.js ≥ 20（仅用于构建 React 面板前端产物）；
- 一个或多个本人已注册的 CodeBuddy / WorkBuddy 账号。

### 方式一：Docker Compose（推荐服务器部署）

```bash
# 1. 克隆本仓库
git clone https://github.com/inuyume/workbuddy2api-panel.git
cd workbuddy2api-panel

# 2. 准备配置（compose 会挂载 ./config.json 到容器内，必须先存在！）
cp config.example.json config.json
# 建议修改 api_key 为你自己的随机密钥（也可用首启自动生成逻辑：见下）

# 3. 启动（首次会构建前端与 Go 镜像）
docker compose up -d --build

# 4. 健康检查（无可用账号时返回 503 属正常）
curl -s http://localhost:7863/healthz
```

启动后打开 **`http://localhost:7863/panel/`**，输入 `config.json` 中的 `api_key`，点击右上角「添加账号」完成浏览器 OAuth 登录，账号立即进池无需重启。

> **Docker 挂载注意**：`docker-compose.yml` 挂载了 `./auths`、`./data` 与 `./config.json` 三个路径。
> - 宿主机缺少 `./config.json` 时 Docker 会自动把它创建成**目录**导致挂载失败，因此务必先 `cp config.example.json config.json`。
> - `./data` 目录中保存 SQLite 数据库（`workbuddy.db` 及运行期 `-wal` / `-shm` 文件），容器以非 root 用户运行时需要对 `./data` 和 `./auths` 有读写权限（权限问题见 [常见问题](#docker-部署登录后报权限错误-permission-denied)）。
> - 本仓库 CI 会尝试将镜像推送到 `ghcr.io/inuyume/workbuddy2api-panel`（包可见性取决于所有者设置）。如果直接拉取镜像遇到权限或不存在问题，使用上方 `docker compose up -d --build` 本地构建最稳妥。

### 方式二：Windows / macOS / Linux 单文件二进制（免 Docker）

源码构建一个自包含二进制（内嵌已构建的 React 面板，运行时零依赖）：

```bash
# 一键脚本（内部执行 npm ci + npm run build + CGO_ENABLED=0 go build）
./build.sh

# 或者手动执行等价命令：
npm ci --prefix internal/panel/web
npm run build --prefix internal/panel/web
CGO_ENABLED=0 go build -trimpath -ldflags="-s -w" -o wb2api ./cmd/server
# Windows 下生成 wb2api.exe 同理（PowerShell 用 -o wb2api.exe）
```

直接运行：

```bash
# Linux/macOS（首次运行自动生成 config.json，从文件读取随机 api_key）
./wb2api -config config.json
```

```powershell
# Windows
.\wb2api.exe -config config.json
```

程序会在 `config.json` 同目录生成 `auths/`（账号凭证）和 `data/`（含 SQLite 库 `workbuddy.db`），保持这三个位置可写即可整体拷贝迁移。跨平台交叉编译示例：

```bash
# Linux x64 / arm64、Windows x64、macOS Intel / Apple Silicon
CGO_ENABLED=0 GOOS=linux   GOARCH=amd64 go build -trimpath -ldflags="-s -w" -o wb2api-linux-amd64 ./cmd/server
CGO_ENABLED=0 GOOS=linux   GOARCH=arm64 go build -trimpath -ldflags="-s -w" -o wb2api-linux-arm64 ./cmd/server
CGO_ENABLED=0 GOOS=windows GOARCH=amd64 go build -trimpath -ldflags="-s -w" -o wb2api.exe ./cmd/server
CGO_ENABLED=0 GOOS=darwin  GOARCH=amd64 go build -trimpath -ldflags="-s -w" -o wb2api-darwin-amd64 ./cmd/server
CGO_ENABLED=0 GOOS=darwin  GOARCH=arm64 go build -trimpath -ldflags="-s -w" -o wb2api-darwin-arm64 ./cmd/server
```

SQLite 驱动 `modernc.org/sqlite` 为纯 Go 实现，**全程 `CGO_ENABLED=0` 静态编译**，不需要 C 编译器或 glibc 版本匹配。

### 方式三：前端与后端联调开发

```bash
# 1. 启动 Go 后端（首次需先跑一次 npm run build 让 go:embed 找得到 web/dist）
npm run build --prefix internal/panel/web
go run ./cmd/server -config config.json

# 2. 另起终端启动 Vite 开发服务器（:5173，热更新 React 代码，/panel/api/* 代理到 Go 后端）
npm run dev --prefix internal/panel/web

# 3. 测试与静态检查
go vet ./...
go test ./...
npm test --prefix internal/panel/web
```

### 添加账号（登录）

- **方式 A：Web 面板（推荐，全平台通用，免重启）**
  打开 `http://127.0.0.1:7863/panel/`，点击右上角「**添加账号**」→ 浏览器打开授权链接登录 → 面板自动轮询并落盘 `auths/workbuddy-<uid>.json` → **热加载进池（无需重启）**。也支持导入 cockpit tools 导出的 JSON。
- **方式 B：`login.sh`（Linux / macOS，需 bash + python3）**
  ```bash
  ./login.sh
  ```
  完成授权 URL 获取、轮询 token、凭证写入 `auths/workbuddy-<uid>.json` 和首次签到，最后自动重启 Docker 容器加载新账号。若服务不是 Docker 部署，脚本重启容器一步可忽略——池启动时或调「添加账号」会自动与 `auths/` 目录对齐。

### 验证接口

```bash
# 模型列表
curl -s http://localhost:7863/v1/models -H "Authorization: Bearer your-api-key"

# 账号状态汇总与明细
curl -s http://localhost:7863/status -H "Authorization: Bearer your-api-key"

# 流式聊天
curl -sN http://localhost:7863/v1/chat/completions \
  -H "Authorization: Bearer your-api-key" \
  -H "Content-Type: application/json" \
  -d '{"model":"cn:deepseek-v4.1-flash","messages":[{"role":"user","content":"hi"}],"stream":true}'

# 非流式聊天（本地聚合）
curl -s http://localhost:7863/v1/chat/completions \
  -H "Authorization: Bearer your-api-key" \
  -H "Content-Type: application/json" \
  -d '{"model":"glm-5.2","messages":[{"role":"user","content":"hi"}],"stream":false}'

# 联网搜索（Anthropic Messages 搜索格式）
curl -s http://localhost:7863/v1/search/messages \
  -H "Authorization: Bearer your-api-key" \
  -H "Content-Type: application/json" \
  -d '{"model":"deepseek-v4.1-flash","tools":[{"type":"web_search_20250305","name":"web_search"}],
       "messages":[{"role":"user","content":"Perform a web search for the query: OpenAI 最新模型"}]}'
```

## 数据持久化与 SQLite 存储

自阶段 3 起，网关的运行态与日志统一持久化到 **SQLite**，替代原先的 4 处散落文件。

### 文件与目录布局

假设 `state_file` 配置为默认的 `./data/state.json`（注意：`state_file` 现在只用于**推导数据目录** `dir = filepath.Dir(state_file)`，程序不会再写 `state.json` 文件本身）：

```
./
├── config.json                        # 配置文件（保留文件：深合并原子写回 + 支持 bind mount）
├── auths/                             # 账号凭证目录（保留文件：workbuddy-<uid>.json，明文 token）
│   └── workbuddy-<uid>.json
└── data/                              # 数据目录 = dirname(state_file)
    ├── workbuddy.db                   # SQLite 主数据库（所有运行态、用量、积分流水、请求日志、任务记录）
    ├── workbuddy.db-wal               # SQLite WAL 日志（运行期存在，Checkpoint/正常退出后合并回收）
    ├── workbuddy.db-shm               # SQLite 共享内存索引（运行期存在）
    ├── model.json                     # 模型目录上下文/输出上限缓存（仍为文件）
    ├── output_probes.json             # 可选：probe_max_tokens.py 写入的输出上限探测结果（仍为文件）
    ├── state.json.migrated-bak        # 仅首次迁移后出现：旧 state.json 改名备份
    ├── usage.json.migrated-bak        # 仅首次迁移后出现：旧 usage.json 改名备份
    ├── credit-history.json.migrated-bak
    └── request-logs/                  # 首次迁移后目录保留，内部为 requests-*.jsonl.migrated-bak
```

### 数据库 Schema（`PRAGMA user_version = 3`）

从 `v1.15.0`（schema 2）或更早版本升级时，沿用现有 `data/workbuddy.db` 即可。启动在事务中按需补表、索引及 `request_logs.failure_kind` / `failure_reason` 两列，旧行缺少原因时显示「—」。保留用量、积分、请求记录、任务归属和旧文件迁移标记。`config.json`、`auths/*.json` 仍用文件，无需重导账号。

| 表名 | 内容 | 说明 |
|---|---|---|
| `kv_blobs` | `namespace` 主键 + JSON `payload` + `updated_at_ms` | 三个命名空间：`pool_state`（池账号冷却/熔断/积分快照/排程游标）、`usage_buckets`（小时桶 + 日桶用量聚合）、`credit_history`（积分变动流水 + 余额基线快照） |
| `request_logs` | 请求元数据、失败类别和简短原因 | 时间、请求 ID、路径、账号标签、模型、状态码、结果、耗时、token 计数、积分、缓存命中、可选来源 IP 与 UA。失败说明仅来自本地类别表，不保存上游错误原文。按 `time_ms`、`request_id`、`(outcome, time_ms)` 建索引 |
| `task_runs` | 定时任务执行记录（`started_at_ms` / `task_type` / `uid` / `status` / `detail`） | 由调度器非阻塞队列异步写入签到、活跃上报、Token 保活的逐账号执行结果，供运维回溯 |
| `media_tasks` | 视频 `task_id`、提交账号 UID、带地区的模型、状态、回执、更新时间 | 仅保留规范化回执和计费字段。带签名参数的下载链接仅随本次响应返回，后续按原任务 ID 回查，媒体回执不进入历史导出。 |
| `storage_meta` | `key` / `value` 元数据键值 | 记录一次性迁移标记（如 `legacy_files_migrated_v1`）等元信息 |

### 性能与一致性设计

- **WAL + `busy_timeout=5000`**：读（面板查询）与写（后台队列刷盘）互不长时间阻塞；单连接串行（`SetMaxOpenConns(1)`）彻底规避 SQLite 多写者 `SQLITE_BUSY` 报错。
- **不阻塞聊天热路径**：请求日志与任务执行记录都走带缓冲 channel 的异步批量事务提交（请求日志每 64 条或排空立即提交一批），队列满时丢弃并计入 `dropped_writes` 在面板展示，绝不拖慢模型转发。
- **保留策略**：`logging.request_retention_days`（默认 7 天）与 `logging.request_archive_max_mb`（默认 100 MiB）继续生效，超期或超体积自动删除最旧记录；积分流水保持原有最近 2000 条上限；用量桶保持近 90 天小时桶 + 更早折叠为日桶。
- **Redis 镜像仍然可用**：配置了 `upstash` 后，池状态与粘性会话照常异步镜像到 Redis（粘性 7 天 TTL）。重启时 `RestoreFromSnapshot()` 比较 **SQLite 中 `pool_state` 的写入时间**与 Redis 快照 `saved_at`，谁新用谁（本地 SQLite 缺失时采用 Redis 快照），然后与 `auths/` 目录对齐。
- **优雅停机顺序**：进程收到 SIGINT/SIGTERM 后按序执行——先停请求日志队列并提交最后一批事务、刷盘内存用量桶到 SQLite，再刷盘账号池状态、排空任务记录队列，执行 WAL Checkpoint 后关闭数据库，最后排空 Redis 异步写。

### 从旧版 JSON/JSONL 升级迁移

如果你之前跑的是原版（文件落盘），升级到本版本后**无需任何手工操作**：

1. 首次打开 `workbuddy.db` 时检查 `storage_meta` 中的 `legacy_files_migrated_v1` 标记（未设置才执行）；
2. 按以下规则导入（仅当对应表/命名空间当前为空时才导入，防止覆盖已有新数据）：
   - `state.json` → `kv_blobs(pool_state)`
   - `usage.json` → `kv_blobs(usage_buckets)`
   - `credit-history.json` → `kv_blobs(credit_history)`
   - `request-logs/requests-*.jsonl` → `request_logs` 表（坏行自动跳过，其余正常导入）
3. 导入成功后，对应旧文件被**改名为 `<原文件名>.migrated-bak`**（如已存在同名 `.migrated-bak` 则追加 `.1`、`.2` 序号），**绝不删除**；
4. 若某个 JSON 文件本身损坏无法解析，该文件会被跳过并打 `WARN` 日志，原文件保留不动，其余正常文件照常迁移；
5. 全部处理完毕后写入迁移标记，**之后重启不会再执行导入**——即使你手动把备份改回 `state.json` 也不会覆盖 SQLite 里的新数据。

> 如果想从 `.migrated-bak` 强制重新导入（通常不建议，会丢当前库内进度）：先停服并备份整个 `data/` 目录，删除 `data/workbuddy.db`（连同 `-wal`/`-shm`），把需要的 `.migrated-bak` 改回原文件名后再启动。

### 备份与恢复

- **推荐备份方式**：先停止容器或进程（确保 SQLite 完成 Checkpoint 和最后一次落盘），再整体打包备份：
  - `config.json`（网关配置与密钥）
  - `auths/`（所有账号明文凭证）
  - `data/workbuddy.db`（池运行态、用量历史、积分流水、请求日志、任务记录）
  - （可选）`data/model.json`、`data/output_probes.json`
- 在线复制正在运行中的 `.db` 文件时**不要只拷主文件而漏掉 `-wal`**；离线备份最稳妥。若只想迁移到新服务器继续跑，拷上述文件到新机对应目录启动即可。

## 配置说明

`config.example.json` 是配置结构的完整参考（所有示例密钥均为占位符）。下表是全部字段与真实默认值。

> **默认值差异提示**：程序 `Default()` 与 `config.example.json` 大部分一致，但有两个例外需注意：
> 1. `pool.credit_floor`：代码 `Default()` 未显式赋值，**缺省为 `0`（关闭）**；而 `config.example.json` 里写的是 `100`。用 `cp config.example.json` 部署的会开启 100 积分保底，程序首启自动生成配置的默认是 0（关闭）。
> 2. `upstream.header_timeout_seconds`：代码 `Default()` 为 `0`（回落 `timeout_seconds` 即 120s），`config.example.json` 显式写了 `120`，两者效果相同。

### 字段速查表

| 字段 | 默认值 | 热生效 | 说明 |
|---|---|---|---|
| `listen` | `:7863` | 否（需重启） | HTTP 监听地址 |
| `api_key` | 空 | **是** | 网关与面板管理密钥；**空 = 不鉴权直接放行**（首启自动生成的配置会带随机 key）。在线改为空时面板也可匿名访问 |
| `auth_dir` | `./auths` | 否（需重启） | 账号凭证文件目录 |
| `state_file` | `./data/state.json` | 否（需重启） | **仅用于推导数据目录**：SQLite 数据库位置为同目录 `workbuddy.db`；同名 JSON 不再写入 |
| `dns_servers` | `[]` | 否（需重启） | 出站解析专用 DNS 服务器列表（IPv4 地址数组，按序尝试）；为空用系统解析器。Android / 无 `/etc/resolv.conf` 环境必配，否则 Go 解析器会退回 `127.0.0.1:53` |
| `server.read_timeout` | `300s` | 否（需重启） | 入站请求 body 读取总超时；`0` = 不限 |
| `server.max_payload_bytes` | `67108864` | **是** | 三协议单次原始 JSON 字节上限，包含图片 Base64、历史消息和工具定义；缺省或 `0` 使用 64 MiB |
| `inbound_chat_limit.per_min` | `0` | **是** | 三协议合计每分钟补充的令牌数，`0` 关闭速率限制 |
| `inbound_chat_limit.burst` | `0` | **是** | 令牌桶容量，`0` 使用 `per_min`；关闭速率限制时不生效 |
| `inbound_chat_limit.max_concurrent` | `0` | **是** | 每个网关实例的在途对话总数，`0` 不限；与 `pool.max_in_flight*` 的账号租约分别生效 |
| `panel.package_detail_limit` | `5` | **是**（新请求） | 积分构成页每账号默认展示的最近到期包数 |
| `logging.request_archive_enabled` | `true` | 否（需重启） | 是否把请求元数据写入 SQLite `request_logs` 表（关掉仍保留内存中最近 100 条指标） |
| `logging.request_retention_days` | `7` | 否（需重启） | 请求日志保留天数，后台定期删除超期记录 |
| `logging.request_archive_max_mb` | `100` | 否（需重启） | 请求日志容量预算（MiB），按日志行估算，超限先删最旧记录；其他表不占用此预算 |
| `logging.request_client_info` | `true` | **是** | 是否在请求日志和 stdout 流水行中记录调用来源（客户端 IP 与 User-Agent） |
| `global.enabled` | `true` | **是** | 国际版（`global` 域）总开关（逃生门）。设 `false` 后 global 账号在 `Realm()` 层被锁为 `cn` 域、模型列表不列 `global:` 模型。面板热改立即同步三道闸 |
| `global.chat_base` / `global.billing_base` | 空 | 否（需重启） | 国际版上游 base 覆盖；空回落默认 `https://www.workbuddy.ai` |
| `cn.chat_base` | 空 | 否（需重启） | 国内版聊天 base 覆盖；空用默认 `copilot.tencent.com` |
| `cooldown.soft_rate` | `600s` | **是** | 软限流冷却基数，连续触发指数退避 |
| `cooldown.soft_rate_max` | `2h` | **是** | 软冷却指数退避封顶（同时封顶「将在…重置」的软冷却时长上限） |
| `schedule.checkin_enabled` / `checkin_hours` | `true` / `[9, 21]` | **是** | 每日签到（含查余额解冻 + 连登管家 + 查领补偿）开关与时点 |
| `schedule.travel_enabled` / `travel_hours` | `true` / `[9, 21]` | **是** | 猫猫旅行开关与时点 |
| `schedule.activity_enabled` / `activity_hours` | `true` / `[10]` | **是** | 对话活跃上报（点亮连登/解锁领养）开关与时点 |
| `schedule.keepalive_enabled` / `keepalive_hours` | `true` / `[22]` | **是** | Token 刷新保活开关与时点 |
| `schedule.blackcat_enabled` / `blackcat_hours` | `true` / `[23]` | **是** | 夜猫子补足（23:00–08:00 窗口内真实 glm-5.2 短对话）开关与时点 |
| `schedule.growth_enabled` / `growth_hours` | `true` / `[1]` | **是** | 每日成长任务队列自动扫描+执行开关与时点 |
| `schedule.task_sweep_enabled` / `task_sweep_minutes` | `true` / `15` | **是** | 「已达标未领」任务奖励自动补领清扫间隔（分钟） |
| `schedule.balance_refresh_enabled` / `balance_refresh_minutes` | `true` / `5` | **是** | 后台周期查询余额并更新池积分开关与间隔（分钟）。注意只查余额不刷新 token |
| `schedule.include_disabled_in_tasks` | `false` | **是** | 让签到/活跃/保活/余额刷新覆盖已禁用账号（只保号，仍不参与选号）；已明确撤销授权的账号始终跳过 |
| `upstream.timeout_seconds` | `120` | 否（需重启） | 短 RPC（token 刷新 / 签到 / 余额 / 模型列表）总超时（秒） |
| `upstream.header_timeout_seconds` | 回落 `timeout_seconds`（120） | 否（需重启） | 聊天 SSE 首字节前（响应头）超时（秒） |
| `upstream.idle_timeout_seconds` | `300` | 否（需重启） | 聊天 SSE 流中无数据空闲超时（秒），活跃吐字续命不掐 |
| `upstream.user_agent` | 空 | 否（需重启） | 出站聊天 User-Agent 覆盖；空 = 默认官方桌面端三段式（CN：`WorkBuddy/5.5.4 WorkBuddy/5.5.4 CLI/2.137.1`；国际版：`WorkBuddy/5.5.4 WorkBuddy AI/5.5.4 CLI/2.137.1`） |
| `upstream.client_version` / `cli_version` | `5.5.4` / `2.137.1`（内置默认） | 否（需重启） | 出站头族中的客户端版本与 CLI 版本段 |
| `upstream.client_name` | 空 | 否（需重启） | 非空时 chat 注入 `X-IDE-*` 归属四头（例如配 `WorkBuddy`） |
| `upstream.device_token` / `device_token_file` | 空 | 否（需重启） | `X-Device-Token` 设备风控头来源；优先级：`auth` 内 `device_token` > `config` 的 `device_token` > `device_token_file`（5 分钟读取缓存） |
| `upstream.passthrough_ip` | `false` | 否（需重启） | 是否把客户端 IP 透传给上游（缺省 false 防隐私泄露） |
| `features.sanitize_blacklist_fingerprints` | `true` | **是** | 出站请求体黑名单指纹清洗（改写常见 CLI 身份模板串） |
| `models.hidden` | `[]` | **是** | 模型黑名单：`"foo"` 藏两域，`"cn:foo"` / `"global:foo"` 只藏指定域；同时影响 `/v1/models` 展示与点名调用（点名 400） |
| `models.aliases` | `{}` | **是** | 对话模型映射，精确名优先，其次匹配最长的末尾 `*` 通配前缀。仅替换一次；显式 `cn:` / `global:` 请求直达指定模型。提交该字段时整体替换，`{}` 清空规则 |
| `prompt.mode` | `passthrough` | **是** | `passthrough`（透传客户端 system）/ `append`（追加网关提示词）/ `custom`（替换为网关提示词）。面板在线保存立即生效 |
| `prompt.file` | 空 | **是** | 提示词文件路径（`prompt.text` 为空时读取）；`custom`/`append` 下文件不可读会拒绝保存（保存报错，不破坏线上） |
| `prompt.text` | 空 | **是** | 提示词内联正文；**优先级最高**（`prompt.text` > `prompt.file` > 内置默认），非空即持久化到 `config.json` 并立即生效 |
| `upstash.url` / `upstash.token` | 空 | 否（需重启） | Upstash Redis 连接串与 token；为空用 Noop（纯 SQLite/内存，功能完整） |
| `pool.max_in_flight` / `max_in_flight_global` | `3` / `2` | **是** | 单账号在途租约上限（CN / Global 分开限流） |
| `pool.breaker_threshold` / `breaker_cooldown` / `breaker_cooldown_max` | `3` / `30m` / `6h` | **是** | 熔断触发连败次数、基础冷却、指数退避上限 |
| `pool.degrade_threshold` / `degrade_cooldown` / `degrade_cooldown_max` | `5` / `10m` / `2h` | **是** | 连败降权（未知 4xx / 网络抖动连败 N 次临时降权出池）参数 |
| `pool.idle_weight_per_hour` / `idle_weight_max` | `0.5` / `5.0` | **是** | 闲置补偿权重系数与封顶 |
| `pool.prefer_expiring` / `expiring_soon` | `true` / `168h` | **是** | 快过期积分加权开关与窗口（窗口内命中权重的账号获得更高权重，软偏好） |
| `pool.cost_explore_interval` | `30m` | **是** | 成本分层 tier 1 未知账号探索窗口，`0` 关闭 |
| `pool.credit_floor` | `0`（示例文件写 `100`） | **是** | 积分保底：余额低于该值时对已观测收费模型（tier 2）不参与选号，防打穿后连免费模型都 402 冷却；`0` 关闭 |
| `pool.cross_domain_fallback` | `false` | **是** | 裸模型名跨域回退：不带 `cn:`/`global:` 前缀的模型首选域全冷却时自动尝试另一域（显式前缀永不跨域） |
| `pool.strategy.domestic` / `international` | `weighted_random` | **是** | 分域调度策略：`weighted_random` / `round_robin` / `sequential_exhaust` |
| `pool.account_order.domestic` / `international` | `[]` | **是** | 对应域的 UID 优先顺序列表（供轮询与顺序耗尽使用） |
| `session_sticky.enabled` | `true` | 否（需重启） | 是否创建会话粘性路由（装配期决定是否实例化 Router） |
| `session_sticky.ttl` / `gc_interval` | `30m` / `5m` | 否（需重启） | 粘性绑定 TTL 与过期清理周期 |

### 配置热生效与「需重启」判定规则

面板「配置」页保存时流程为：**深合并（保留你手写的未知键） → 同启动流程的解析与校验（`normalize` / `prompt.Load`） → 原子写回 `config.json`（若文件是 Docker 单文件 bind mount 遇到 `EBUSY` 自动退化为原地截断写入） → 热应用**。

- **热生效字段**：上表标「是」的字段，保存后立即对后续请求或下一轮排程生效，返回 `restart_required: []`，面板提示「配置已保存并立即生效」。
- **需重启字段**：只有当本次提交**真的改动了**上表标「否（需重启）」的某个字段时，`restart_required` 才会返回对应的字段路径，面板据此提示「重启后生效：xxx」。没改动的字段**绝不会误报需要重启**。

### 环境变量覆盖

加载顺序：`Default()` → 读取 `config.json` → 应用非空 `WB2A_*` 环境变量 → 执行 `normalize()`（所以环境变量在每次进程启动时覆盖文件值；面板在线改配置只写文件不写环境变量）。

| 环境变量 | 对应配置 |
|---|---|
| `WB2A_LISTEN` | `listen` |
| `WB2A_API_KEY` | `api_key` |
| `WB2A_AUTH_DIR` | `auth_dir` |
| `WB2A_STATE_FILE` | `state_file`（影响 SQLite 所在目录） |
| `WB2A_DNS` | `dns_servers`（逗号分隔） |
| `WB2A_SOFT_RATE` / `WB2A_SOFT_RATE_MAX` | `cooldown.soft_rate` / `cooldown.soft_rate_max` |
| `WB2A_TIMEOUT_SECONDS` / `WB2A_HEADER_TIMEOUT_SECONDS` / `WB2A_IDLE_TIMEOUT_SECONDS` | `upstream.*` 三个超时秒数（整数） |
| `WB2A_USER_AGENT` | `upstream.user_agent` |
| `WB2A_CLIENT_VERSION` / `WB2A_CLI_VERSION` / `WB2A_CLIENT_NAME` | `upstream.client_version` / `cli_version` / `client_name` |
| `WB2A_DEVICE_TOKEN` / `WB2A_DEVICE_TOKEN_FILE` | `upstream.device_token` / `device_token_file` |
| `WB2A_PASSTHROUGH_IP` | `upstream.passthrough_ip`（bool） |
| `WB2A_SANITIZE_FINGERPRINTS` | `features.sanitize_blacklist_fingerprints`（bool） |
| `WB2A_PROMPT_MODE` / `WB2A_PROMPT_FILE` | `prompt.mode` / `prompt.file`（若 `config.json` 里写了 `prompt.text`，内联 `text` 仍优先生效） |
| `WB2A_EXPIRING_SOON` / `WB2A_PREFER_EXPIRING` | `pool.expiring_soon` / `pool.prefer_expiring` |

> 请求体上限使用 `server.max_payload_bytes`，旧环境变量 `WB2A_MAX_BODY_MB` 无效。

## 核心行为语义

### 三协议共享入口保护

在「系统配置 → 对话入口保护」热改，或在配置文件中设置，例如：

```json
{
  "inbound_chat_limit": {"per_min": 60, "burst": 8, "max_concurrent": 4},
  "server": {"max_payload_bytes": 67108864}
}
```

此例中 `/v1/chat/completions`、`/v1/messages`、`/v1/responses` 合计每秒补充 1 个令牌，最多积攒 8 个，最多同时处理 4 个对话。各项必须为非负整数。网关先校验 API Key，再检查并发和速率，最后才读取请求、转换协议和选号。限流返回 `429` 和 `Retry-After`（秒）；已知长度超限直接 `413`，分块上传或无 `Content-Length` 同样按实际字节检查。Messages 使用 `rate_limit_error` / `request_too_large`，Chat 和 Responses 使用 OpenAI 错误信封。

一个入站请求只占一个名额，包含内部轮转、鉴权重试、托管工具和续轮；SSE 到结束或断开才释放。独立搜索、媒体、MCP、`count_tokens` 不消耗此桶。单账号并发仍由账号池独立控制。

### 系统提示词体系与内容误报处理

客户端 CLI 常在 `system` 中注入固定身份句，触发上游精确指纹审核。网关提供两层互补机制：

| 配置项 | 作用层 |
|---|---|
| `prompt.mode` + `prompt.text`/`prompt.file` | 针对 **system / developer 消息**（`passthrough` / `append` / `custom`） |
| `features.sanitize_blacklist_fingerprints` | 针对 **user / assistant / tool 消息正文及 `tool_calls.arguments`** 中的指纹串清洗 |

三种 `prompt.mode` 的行为：

- `passthrough`（**默认**）：出站保留客户端原始 `system` / `developer` 消息，不注入网关提示词。
- `append`：保留原消息不动，在连续头部 `system` / `developer` 块之后插入一条网关自有提示词。
- `custom`：删除请求内所有 `system` / `developer` 消息，在头部插入一条网关自有提示词正文（`prompt.text` 或 `prompt.file` 或内置 `internal/prompt/defaultprompt.md`）。面板「配置」页可直接编辑正文并热生效，也可点「载入当前生效提示词到正文」在内置默认基础上修改。

#### 内容审核拦截与按 system 指纹分桶降级

- **什么才算内容审核拦截**：只有上游返回 `blocked by security policy`（包括 `{"code":"11-128","msg":"blocked by security policy"}`）才归为 `ErrContentBlocked`。
- **`passthrough` / `append` 首次遇到 `ErrContentBlocked`**：判定为 system 模板句误报，当前请求内自动改用中性提示词 `prompt.Degraded` 重试一次（`append` 降级时也退化为替换，避免原文再撞墙）。第二次仍被拦说明用户正文本身触发审核，返回 HTTP 400 `content_blocked` 并透传上游原文，不轮转其他账号浪费时间。
- **分桶降级隔离（本次修复）**：降级状态按**客户端原始 system 文本指纹（SHA-256 前 16 hex）分桶记录**，持续到**次日 00:00 CST**（`Asia/Shanghai`）。同一个客户端模板下次请求直接走 Degraded 不再先撞 400；**其他 system 不同的客户端请求不受影响，照常透传自己的 system**。降级状态仅驻留内存，重启清零（桶上限 1024 个，过期自动清理）。
- **`11-128` 与渠道授权失败不触发降级**：
  - `{"code":"11-128","msg":"request illegal"}`、非标准 JSON `{"code":11-128,...}`、`"conversation id missing"`、`"first message is not system prompt"` 以及 `"Illegal API invocation from an unapproved channel"` / `"unapproved channel"` / `"illegal api invocation"` 全部归类为 **`ErrChannelRefused`（通道/请求形态校验失败）**——不罚账号、不触发 system 替换，由选号循环换号重试，把真实上游原文透传给客户端。

### 原生工具调用标记还原（DSML）

DeepSeek 系上游模型原生工具调用语法是带全角竖线 `｜｜` 分隔的标记文本，只有请求声明了 `tools` 时上游才会解析为结构化 `tool_calls`。当中转链路丢失 `tools` 声明而模型又想调工具时，标记会以纯文本落进 `content`，导致客户端把工具调用当普通文字结束回合。

网关出站响应层（`internal/upstream/dsml.go`）做最后一道还原：

- **名单来源**：本请求 `tools` / `functions` 声明的工具名 ∪ 会话历史 `tool_calls` 中出现过的工具名；
- **判定规则**：名单非空时严格要求块内工具名在名单内；名单为空时要求标记块语法完整闭合且工具名是合法标识符；
- **保守原则**：当前回合已有真实 `tool_calls` 时不覆盖、块内不夹带非工具正文、非流式要求 `finish_reason` 为 `stop`；未闭合/畸形/超长一律原样透传，绝不吞字节。流式和非流式均覆盖，命中时把 `finish_reason` 改写为 `tool_calls` 并打一条 `repaired N native tool call(s)` 日志。

### 错误分类与账号处置

对话、搜索、媒体 REST 和 MCP 工具共用上游错误分类与账号处置。只有**下游密钥错误**才向调用方返回 `401`。普通上游 `401`（包括 HTML、仅 `invalid_token`）返回 `502 upstream_auth`，不刷新、不停用、不换号。明确撤销的凭证停用并标记「需重新登录」。

只有在上游明确以 HTTP `401` 拒绝过期访问凭证（例如 `access_token_expired` 或 Bearer 挑战明确说明过期），且尚未收到流、结果或计费信息时，对话、搜索、网页读取和只读查询才可在**同一账号**刷新后重试一次。复用按账号单飞、凭证代际检查和原子写回；本次已预刷、刷新失败、重试再报 `401` 均不继续刷新。图片生成、编辑、视频提交发出后不自动重放，包括托管工具和 MCP。传输使用标准 Go TLS。

| 分类 | 触发条件（优先级从高到低） | 账号处置 | 是否换号 |
|---|---|---|---|
| `ErrModelBlocked` | `11102`（400/404）/ `11158` 等模型无权限/不存在 | 写入 `(账号, 模型)` 负缓存避让，不污染其他模型 | 是 |
| `ErrHardCredit` | HTTP 402；或 HTTP 429 + `code=14018`；或 body 余额不足词 | 硬冷却到**次日 04:00**（本地时区），签到/余额恢复解冻 | 是 |
| `ErrSessionDead` | 业务码 `12153` / 明确 `Offline user session not found` | 网关停止该请求并禁用失效会话；后台保活仍按连续 3 次判定 | 否 |
| 11-128 审核变体 | `code="11-128"` 且 `msg` 含 `blocked by security policy` | 归为 `ErrContentBlocked`，不罚号（按上方降级规则处理） | 仅降级重试 |
| `ErrChannelRefused` | `11-128`（非审核变体）或未带 code 的 `unapproved channel` / `illegal api invocation` | **不罚号、不冷却、不触发降级** | 是（受 `MaxRotate` 封顶） |
| `ErrAccountFault` | `11140` 与明确账号限制文案（如 `request illegal`）同时出现 | 停用该账号、立即结束请求；单独 `11140` 或同码的普通限流不触发停用。`14017` 试用未激活仍走软冷却 | 明确限制不换号 |
| `ErrUpstreamBusy` | HTTP 429 + `code=6021` 或 `queue.full` 文案 | 渠道容量满载：**不罚号、不喂熔断、不轮转**（同墙换号无用），末端返回 `503 upstream_busy` | 否 |
| `ErrSoftRate` | HTTP 429（非 14018/6021）或限流文案 | 有有效 `Retry-After` 时回传等待秒数，并禁止该账号提前兜底探测；支持秒数、HTTP 日期和原有毫秒/时间戳头（有效等待至多 2 小时）。否则按重置文案、6004 模型级冷却或账号级指数退避处理 | 有明确等待时不换号 |
| `ErrPromptTooLong` / `ErrImageInvalid` / `ErrBadParams` | `11115` prompt 超长 / `11135` 图片无效 / `11101` 或 `Unmarshal chat params failed` | **不罚号、不冷却、不喂熔断、不轮转**——直接透传上游原文返回客户端（400） | 否 |
| `ErrNotFound` | HTTP 404 | 固定 **60s** 短冷却（不走 600s 基数，防偶发 404 把整池冻死） | 是 |
| `ErrServer` | HTTP ≥500 | 喂连续失败计数，达 `breaker_threshold` 熔断（基础 30m 指数退避封顶 6h） | 是 |
| `ErrWafBlock` | 无业务信封的 HTTP 403（WAF 拦截页/空体） | 软冷却（基础 60s 加抖动，可指数退避），短时多号触发 WAF 时启用 IP 级熔断止损 | 视窗口而定 |
| `ErrContentBlocked`（非首遇） | 降级重试后仍被审核拦截 | 不罚号，返回 400 `content_blocked` 与上游原文 | 否 |
| 其他 `ErrClient` / 网络抖动 | 其余 4xx / 传输层错误 | 网络传输错误喂 `NoteFailures`（连败降权），普通 4xx 不罚冷却仅换号 | 是 |
| 上游超时 | `net.Error.Timeout` / 空闲看门狗掐断 | **不换号、不罚号**，直接返回 `503` 与 `upstream_timeout`（避免同一份慢请求换号放大半小时） | 否（止损） |

**熔断与软退避是两套独立计数**：熔断器用 `fails`（达阈值触发硬熔断，成功清零）；软限流用 `soft_streak`（成功或签到解冻才清零，每次软冷却 `soft_rate × 2^(streak-1)` 翻倍，封顶 `soft_rate_max`）。

### 选号策略与双域调度

#### 域解析（`cn:` / `global:` 前缀）

- 客户端 `model` 名支持 `cn:glm-5.2`、`global:deepseek-v4.1-flash` 形式指定域，出站前前缀被剥掉，上游只收到裸模型名；
- 不带前缀的裸模型名默认按国内域 `cn` 选号；若同时开启 `pool.cross_domain_fallback: true` 且首选域没有任何可服务账号，会自动尝试另一域（显式写了 `cn:` / `global:` 的请求永不跨域）。

#### 三种分域调度策略（`pool.strategy.domestic` / `international`）

1. **`weighted_random`（加权随机，默认）**：
   - 过滤禁用、暂停、冷却、熔断、模型负缓存、积分保底拦截及在途满额账号；
   - 按模型实测成本分层（tier）优先选低成本层；
   - 快过期积分加权：开启 `prefer_expiring` 时，`expiring_soon` 窗口内有效批次账号选号权重 ×3（虚拟槽位）；
   - 同层内按 `credits 比例 × 10 + idleWeight` 权重随机抽取，带 Top-5 短名单与 100ms 防惊群；全冷却时从软冷却账号中挑最早恢复的兜底。
2. **`round_robin`（轮询）**：在候选可用账号间按顺序轮转，不截断 Top-5；指针按 `(realm, model)` 独立维护，通过池状态与 Redis 快照持久化。
3. **`sequential_exhaust`（顺序耗尽）**：持续优先用当前主账号直到其冷却/不可用/成本层变化再切下一个；轮询指针与主账号同样跨重启恢复。

有序策略同样遵守会话粘性和模型级冷却豁免；账号顺序可通过 `pool.account_order` 指定，未列出的按 UID 追加。所有策略切换均在面板保存后热生效。

### 会话粘性

- **会话键提取优先级**：`metadata.conversation_id` → `metadata.conversationId` → `metadata.user_id` → 顶层 `conversation_id` → 顶层 `conversationId`；若客户端都没带，回落按请求内容（`system` + 首条 `user`）派生稳定 `d-` 前缀键。
- **行为**：默认 TTL `30m` 滚动续期，GC 周期 `5m`。绑定的账号若对当前模型限流（6004）或不可用会自动解绑并重新选号（治「限额后换不动号」）；换模型请求不会被其他模型的 6004 限额卡住。
- **缓存命中**：每次出站时把 `prompt_cache_key` 与 `conversation_id` 注入 body，让同一账号上的同会话命中上游前缀缓存。

### 定时任务详表

共 **6 类周期排程 + 1 类分钟级清扫 + 1 类余额后台刷新**，彼此独立、各有开关（空数组 `[]` / `null` 的小时值表示「未配置回落默认」，不是关闭！关闭必须用 `*_enabled: false`）：

| 任务 | 默认时点 | 行为要点 |
|---|---|---|
| 签到 | `09, 21` 整点 | 签到 + 查余额更新（冷却号余额恢复自动解冻）+ 末尾跑连登档位兑换/抽奖 + 查询并领取官方补偿；国际版 `IsGlobal()` 与企业版自动跳过签到 RPC（企业版照常查企业额度） |
| 活跃上报 | `10` 整点 | 上报 `chat_request_send`（含 `userId`，账号间限速 800ms），点亮连登并解锁 `first_buddy`；CN 与 Global 均可上报；企业版与 `enterprise_switch` 会话跳过；成功后回读 streak 自检并打 `streak days=N` 日志（`days=0` 打 WARN 但不重复重试） |
| 猫猫旅行 | `09, 21` 整点 | 单趟单动作：无猫先同意协议再领养（未达门槛每号每天只试一次）→ `idle` 派出（古镇客栈）→ `arrived` 领奖 |
| Token 保活 | `22` 整点 | 全账号刷新 token 并原子写回 `auths/`；刷新遇 12153 走连续计数（3 次才禁用） |
| 夜猫子补足 | `23` 整点 | 先查 `black_cat` 任务进度，未达标才在 23:00–08:00 窗口发 glm-5.2 短对话（每天累计进度达标后跳过后续）；**跳过「暂停选号」账号** |
| 成长任务队列 | `01` 整点 | 调用与面板「任务中心」相同的 `RunGrowthQueueOnce`：扫描全账号待办并串行执行+自动领奖 |
| 任务补领清扫 | 每 `15` 分钟 | 把「已达标未领取」的成长任务奖励补领掉（只调领奖，不重跑行为链路） |
| 余额后台刷新 | 每 `5` 分钟 | 每轮至多并发查询 4 个账号，重叠的全量刷新共用同一结果；失败账号保留上一次余额。后台定时器与清扫均可从关闭状态在线启用 |

- **禁用（`disabled`）与暂停（`paused`）的区别**：
  - **需重新登录**：上游明确返回 401 撤销授权时，立即停用该凭证，停止后续保活和任务。请在账号池点「重新登录」并授权同一账号；旧凭证不能直接解冻。
  - **禁用**：退出选号；默认也跳过签到/活跃/保活/余额刷新（除非打开 `include_disabled_in_tasks`）；需面板「解冻/复活」或重新登录恢复。
  - **暂停选号**：只是退出选号（面板账号行按钮），**照常签到、活跃、保活、余额刷新、旅行、连登和成长任务**（只有「夜猫子」跳过暂停号，因为它全是模型对话）。适合「多号同 IP 只让一个号接对话流量，其他号纯挂机养积分」的用法，暂停状态跨重启保留。

#### 企业版与静态凭证识别

- `auth` 文件带非空 `enterpriseId` 即识别为企业版（面板打「企业版」标签）：自动跳过个人签到、活跃上报、旅行、夜猫子与连登/成长任务（这些接口对企业号会报 403/10001）；**照常选号派发、Token 保活与企业额度查询**。
- 企业额度走 `POST /v2/billing/meter/get-enterprise-user-usage`：`剩余 = limitNum - credit`（上游 `credit` 是本周期已用量）；`limitNum = -1` 表示不限量，面板显示「不限」且不参与周期到期分桶。成员账号无法查询企业池总额（上游 403），面板展示的只是该成员被分配的额度。

## API 端点

### 对外网关端点

| 方法 / 路径 | 鉴权 | 说明 |
|---|---|---|
| `POST /v1/chat/completions` | Bearer（`api_key` 非空时） | OpenAI 兼容对话补全；支持流式与非流式、`tools` / `tool_choice`、`image_url`、`reasoning_effort`、`conversation_id` 透传/会话粘性；与 Messages / Responses 共享入口保护 |
| `GET /v1/models` | Bearer | 对话目录与可见目标的精确别名；含上下文长度、最大输出、思考档位、积分倍率等上游字段，受 `models.hidden` 与 `global.enabled` 过滤 |
| `POST /v1/messages` | Bearer 或 `x-api-key` | Anthropic Messages 对话，支持 `system`、文本和图片块、`tool_use` / `tool_result`、思考内容、托管搜索、流式输出 |
| `POST /v1/messages/count_tokens` | 同上 | 本地估算 `input_tokens`，返回 `X-Token-Count-Estimated: true`；不访问上游，不扣费 |
| `POST /v1/responses` | 同上 | 无状态 Responses 对话，支持 `instructions`、字符串或消息数组 `input`、函数调用及结果、推理摘要、托管搜索与图片生成 |
| `POST /v1/search` · `POST /v1/fetch` | 同上 | 直接联网搜索 `{"query":"Go 1.22","max_results":5}` 或读取网页 `{"url":"https://go.dev/"}`。搜索条数默认 5、最多 10 |
| `GET /v1/generation/models` | 同上 | 可用的图片与视频模型，`kind` 为 `image` 或 `video`，`tags` 表示支持的生成方式 |
| `POST /v1/images/generations` · `POST /v1/images/edits` | 同上 | 图片生成 / 编辑，支持 URL 和 `b64_json` 输出 |
| `POST /v1/videos` · `POST /v1/videos/generations` | 同上 | 提交视频任务，返回 `id`、`task_id`、`status`；默认立即返回，可设置 `wait_seconds` |
| `GET /v1/videos/{id}` · `POST /v1/videos/tasks` | 同上 | 按 ID 查询任务，POST 使用 `{"task_id":"..."}`。完成后从 `data[].url` 取得下载链接 |
| `POST /mcp` | 同上 | 无状态 Streamable HTTP，JSON-RPC 2.0；支持 `initialize`、`ping`、`tools/list` 和 `tools/call` |
| `POST /v1/search/messages` | Bearer | Anthropic Messages 形态的**纯搜索**端点（包装上游 `/agenttool/v1/search`）。搜索 baseURL 填 `<网关>/v1/search` 即可被 DSH 等按 `${baseURL}/messages` 调用的客户端直接使用。**注意它不是模型对话端点，不占 `/v1/messages`** |
| `GET /status` | Bearer | 账号池状态汇总 + 每账号明细（积分、到期批次、冷却、熔断、在途、粘性、`disabled_reason`）+ 按「域+模型」聚合的 `model_locks` 锁池视图 |
| `GET /healthz` | 无鉴权 | 探活：存在可服务且未占满账号返回 `200`，否则 `503`；响应带 `service: "workbuddy2api"` 与 `realm_servable`（cn/global 各自可服务状态），同时带 `X-Service: workbuddy2api` 头 |

**鉴权细节**：

- 当 `api_key` 非空时，`/v1/*` 与 `/mcp` 支持 `Authorization: Bearer <api_key>` 或 `x-api-key: <api_key>`。同时传入时以 `Authorization` 为准。`/status` 与 `/panel/api/*` 只接受 Bearer。面板静态页面可匿名打开，输入的密钥保存在浏览器本地存储，配置读取接口不回显已保存的密钥、设备令牌或 Redis 连接信息。
- `/healthz` 恒无鉴权。负载均衡器建议用 `/healthz` 的 `service == "workbuddy2api"` 判据区分本网关与同端口残留的其他进程（避免「假成功」）；宿主强校验可用带 key 的 `/status`。

#### 对话、模型映射和托管工具

OpenAI 客户端的 Base URL 填 `http://localhost:7863/v1`。自动附加 `/v1/messages` 的 Anthropic 客户端填 `http://localhost:7863`。下面的示例模型可以换成「模型与档位」中的对话模型。

```bash
curl -sN http://localhost:7863/v1/messages \
  -H 'x-api-key: your-api-key' -H 'Content-Type: application/json' \
  -d '{"model":"cn:glm-5.2","max_tokens":1024,"stream":true,
       "tools":[{"type":"web_search_20250305","name":"web_search","max_uses":2}],
       "messages":[{"role":"user","content":"查找 Go 官方的版本说明，给出链接。"}]}'

curl -s http://localhost:7863/v1/responses \
  -H 'Authorization: Bearer your-api-key' -H 'Content-Type: application/json' \
  -d '{"model":"cn:glm-5.2","input":"解释一下什么是 WAL。","max_output_tokens":512}'
```

- 「系统配置 → 模型路由」每行写一条 `别名 = 目标模型`。例如配置 `{"models":{"aliases":{"client-fast":"cn:glm-5.2","client-*":"cn:deepseek-v4.1-flash"}}}` 后，`client-fast` 命中精确规则，`client-other` 命中前缀规则。映射只选择实际的对话模型，目标仍受隐藏规则约束。用量按实际模型统计。
- Responses 使用无状态输入：继续会话时请带上历史消息及 `function_call` / `function_call_output`，用 `call_id` 配对；不支持 `previous_response_id`、`conversation` 或异步后台对话。`count_tokens` 为估算，不能代替模型的实际 `usage`。
- Messages 中声明 `web_search_20250305`，或 Responses 中声明 `web_search` / `web_search_preview`，模型发起调用时网关查询并将结果交还模型。域名过滤未实现，传入域名过滤条件会返回 400。普通同名自定义函数由客户端执行。
- Responses 另支持 `{"type":"image_generation","model":"cn:图片模型ID"}`，结果位于 `output` 中 `image_generation_call.result`（Base64）。一次请求最多执行 3 轮托管工具，每轮不超过 4 次调用，合计至多生成 1 张图片。请求记录按一次入站请求汇总，各上游模型调用按实际用量记录。

#### 图片、视频与 MCP

先调用 `GET /v1/generation/models` 选择实际可用的 `model`。图片和视频生成会消耗账号额度，网关在提交后遇到传输错误时不会自动重复提交。

```bash
curl -s http://localhost:7863/v1/images/generations \
  -H 'Authorization: Bearer your-api-key' -H 'Content-Type: application/json' \
  -d '{"model":"cn:hunyuan-image-alpha","prompt":"水彩画，雨后的山谷","n":1,"response_format":"url"}'

curl -s http://localhost:7863/v1/videos \
  -H 'Authorization: Bearer your-api-key' -H 'Content-Type: application/json' \
  -d '{"model":"cn:minimax-video-h3","prompt":"云雾缓慢掠过山谷","seconds":5,"resolution":"720p"}'

curl -s http://localhost:7863/v1/videos/TASK_ID -H 'Authorization: Bearer your-api-key'
```

- 图片：要求 `prompt`，目前只支持 `n=1`，输出格式为 `url`（默认）或 `b64_json`。编辑可用 JSON `image` 字符串或数组（公开网址、Base64 data URL），也可用 multipart 的 `image` / `image[]` 文件字段；支持 1–8 张 JPEG、PNG、WebP 或 GIF，每张最多 12 MiB，工具请求体及转换后的合并图片数据各限 32 MiB。暂不支持 `mask`。网关下载图片会逐次检查解析地址与重定向，拒绝本机和内网地址。
- 视频：支持 `negative_prompt`、首尾帧 `image_url` / `last_image_url`、`aspect_ratio`、`resolution`、`enable_audio` 和参考素材 URL 数组 `reference_images` / `reference_videos` / `reference_audios`，具体组合以模型为准。`wait_seconds` 取 0–120 秒；超时返回最近状态，用原 ID 继续查。`queued` / `in_progress` 及需重新取得临时下载地址的 `completed` 由原账号只读回查，终态不重复扣账。任务 ID 未知返回 404，原账号不再可用时返回 409。
- MCP 客户端选择 Streamable HTTP，地址 `http://localhost:7863/mcp`，提供与网关相同的密钥。每个 POST 一条 JSON-RPC 请求，通知返回 HTTP 202，无需 GET 长连接。工具：`web_search`、`web_fetch`、`list_generation_models`、`generate_image`、`edit_image`、`generate_video`、`get_video_task`。调用示例：

```json
{"jsonrpc":"2.0","id":1,"method":"tools/call","params":{"name":"web_search","arguments":{"query":"Go 1.22","max_results":3}}}
```

#### `/v1/search/messages` 请求约定

请求体需声明搜索工具（`type` 以 `web_search` 开头，或 `name` 为 `web_search`），否则返回 400：

```json
{
  "model": "deepseek-v4.1-flash",
  "tools": [{ "type": "web_search_20250305", "name": "web_search" }],
  "messages": [
    { "role": "user", "content": "Perform a web search for the query: 今天的日期" }
  ]
}
```

- 提取**最后一条含文本的 user 消息**作为搜索词，自动剥除前缀 `Perform a web search for the query:`（不拼接全部历史，避免把历史问题混进搜索词）；
- 结果返回 `web_search_tool_result` block（`url` / `title`）+ 附带 `citations[].cited_text` 摘要的 `text` block；
- 上游对 `allowed_domains` / `freshness` 等参数静默忽略，因此本端点刻意不接收这些字段，避免给调用方「已过滤」的假象。

#### 流式响应保证

- 出站统一强制 `stream:true`；上游 SSE 帧按 OpenAI 规范白名单重建（保留 `reasoning_content` 与 `tool_calls` 增量合并）；
- Chat Completions 以一个 `data: [DONE]` 结束。Messages 使用 `message_start`、内容块、`message_delta` 和 `message_stop`；Responses 使用带 `sequence_number` 的 `response.*` 事件，最终为 `response.completed` 或 `response.incomplete`。已开流的错误按相应协议发送 `error` 或 `response.failed`；
- 非流式请求在本地聚合为对应协议的单个 JSON 对象。

### 面板接口（`/panel/api/*`，全部要求管理密钥 Bearer）

| 分组 | 方法与路径 | 说明 |
|---|---|---|
| 总览与模型 | `GET /panel/api/overview` · `GET /panel/api/packages` · `GET /panel/api/models` · `GET /panel/api/model_probes` | 池总览指标、积分包明细、按域/能力查询的模型列表、外部探测脚本写入的实测输出上限（只读） |
| 用量与流水 | `GET /panel/api/usage` · `POST /panel/api/usage/save` · `GET /panel/api/credit_history` | 用量聚合快照（支持 `hours` 或 `from`/`to`）· 立即将用量桶刷入 SQLite · 积分变动历史（`limit`） |
| 日志与指标 | `GET /panel/api/logs` · `GET /panel/api/request_metrics` · `GET /panel/api/request_logs` | 内存环形日志（分任务/对话/系统频道）· 进程内请求指标与最近 100 条 · **从 SQLite `request_logs` 表查询历史请求**（支持 `limit` ≤1000、`outcome`、`account`、`model`、`client_ip`、`user_agent`、`from`、`to` 参数，服务端 SQL 下推过滤并按时间倒序） |
| 账号运维 | `POST /panel/api/accounts/{uid}/checkin` · `balance` · `keepalive` · `revive` · `disable` · `pause` · `resume` · `remove` | 单账号签到 / 刷余额 / 保活 / 解冻复活 / 禁用 / 暂停选号 / 恢复选号 / 移除 |
| 批量保号 | `POST /panel/api/checkin_all` · `travel_all` · `activity_all` · `keepalive_all` · `balance_all` | 全账号手动触发对应任务 |
| 补偿 | `GET /panel/api/compensation` · `POST /panel/api/accounts/{uid}/compensation` · `POST /panel/api/compensation_all` | 逐号查待领补偿（只读）· 单号领取 · 全部领取（返回 `claimed/skipped/errored/credit` 明细） |
| 任务 | `GET /panel/api/accounts/{uid}/tasks` · `POST .../tasks/accept` · `accept_all` · `claim` · `auto` · `auto_all` · `POST /panel/api/tasks/scan_all` · `tasks/run_queue` · `GET /panel/api/tasks/queue` · `GET /panel/api/school/vouchers` | 任务查询、接受、领奖、单任务/一键全做、全账号扫描、队列执行、队列状态 |
| 添加账号 | `POST /panel/api/login/start` · `GET /panel/api/login/poll` · `GET /panel/api/login/regions` · `POST /panel/api/import/cockpit` | 发起 OAuth 设备授权、轮询登录结果（成功后热加载进池）、支持地区、导入 cockpit 导出 JSON |
| 配置与提示词 | `GET /panel/api/config` · `POST /panel/api/config` · **`GET /panel/api/prompt`** | 读取配置 · 保存并热应用（返回 `restart_required` 数组）· **查询当前实际生效的系统提示词**（`mode` / `text` / `source`（`inline`/`file`/`builtin`）/ `injected` 当前是否注入） |
| **SQLite 状态** | **`GET /panel/api/storage`** | 返回 `storage` 概况（路径、库大小字节数、`request_logs` 行数、`task_runs` 行数、池状态是否已入库）与最近 50 条 `task_runs` 任务执行记录（可用 `task_type`、`uid` 过滤，`task_runs_limit=0` 只看概况） |
| 任务历史 | `GET /panel/api/task_runs` | `from`、`to`（按开始时间）、`account`（昵称或 UID 片段）、`uid`（精确）、`task_type`、`status`（`success` / `skipped` / `failed`）、`limit`（默认 200，最大 1000） |
| 脱敏导出 | `GET /panel/api/history/export?kind=requests` 或 `kind=tasks` | 复用对应列表的时间与筛选条件，忽略预览条数，返回 NDJSON；超过 10000 条返回 413，请缩小时间范围。请求归档关闭时仅能导出任务历史 |

## 🖥️ Web 管理面板

### 技术栈与构建

- **技术栈**：React 19 · TypeScript · Vite · Tailwind CSS v4 · shadcn/ui（基于 Base UI）· TanStack Router/Query/Table · Zustand · React Hook Form + Zod · Recharts · Motion。
- **源码位置**：`internal/panel/web/`；产物输出到 `internal/panel/web/dist/`，由 `internal/panel/index.go` 通过 `//go:embed web/dist` 嵌入二进制。
- **安全与缓存策略**：
  - 页面与 API 统一带严格 `Content-Security-Policy`（`default-src 'none'`、`script-src 'self'` 禁止一切内联脚本与内联事件处理器、`frame-ancestors 'none'` 防点击劫持、`base-uri 'none'`、`connect-src 'self'`）以及 `X-Content-Type-Options: nosniff`、`X-Frame-Options: DENY`、`Referrer-Policy: no-referrer` 等安全头；
  - 带内容哈希的静态资源 `/panel/assets/<hash>.js/css` 使用 `Cache-Control: public, max-age=31536000, immutable` 长缓存；
  - 入口 `/panel/`（`index.html`）显式设置 **`Cache-Control: no-cache`**，保证每次升级二进制后浏览器都能拿到新的入口 HTML，不会出现「加载旧 HTML 引用已删除的旧哈希 JS 导致白屏」；
  - 静态资源路径经 `path.Clean` 归一化并拒绝 `..`，防止路径穿越。

### 七个主视图

路由采用 Hash History（`#/accounts` 等，直接刷新不会 404）：

| 视图 | 功能 |
|---|---|
| **用量分析**（默认首页） | 首屏显示账户积分总余额、蓝色普通积分和右侧橙色临期积分，可展开逐号查看；下方为按所选时段统计的用量、趋势与积分扣除明细。手机端使用两列带标签明细与独立排序控件 |
| **账号池** | 健康/冷却/暂停/禁用统计与明细、积分量条与到期批次、单号运维按钮（签到/余额/任务/暂停/禁用/解冻/移除）、批量签到/旅行/活跃/保活、模型锁池表（按域+模型聚合限流与解锁倒计时）、官方补偿卡片（先查后领 + 截止倒计时） |
| **积分构成** | 积分到期分布图、按来源归并的面额与构成对比、逐包到期明细（按 `package_detail_limit` 折叠） |
| **模型与档位** | 对话、图片与视频目录；点击复制模型 ID。对话目录含实时积分倍率、思考档、上下文与最大输出、实测钳制标注，支持组合筛选与排序 |
| **任务中心** | 全账号待办扫描、按账号串行队列执行与并发控制、实时进度与券码查询 |
| **运行日志** | 请求记录（含失败类别和简短原因）/ 任务历史切换，按时间及筛选结果导出脱敏记录；系统运行日志三频道实时流；积分变动历史表 |
| **系统配置** | 分组表单在线编辑 `config.json`，清晰标注「需重启」徽标（仅真正装配期字段）；提示词模式选择 + **多行提示词正文编辑** + 「载入当前生效提示词」按钮；保存后自动展示「已立即生效」或差分出的需重启项 |

首页余额读取本地快照，包含暂停和禁用账号最后一次查询到的余额，不把企业不限量账号的调度占位值计入总数。临期是余额的一部分，窗口跟随 `pool.expiring_soon`，未设置或关闭路由窗口时按 7 天展示。展开后灰色表示已用额度。点击「刷新余额」会主动查询上游；切换下方统计时间范围只影响用量和扣除记录。只有积分、没有 Token 的按次消费计入总扣费，不参与每百万 Token 单价折算。

顶部提供「刷新」（向上游全量刷真实余额）与「添加账号」（OAuth 登录或 cockpit JSON 导入）。

### 移动端与时间范围

- **移动端适配**：窄屏下左侧导航收起为顶栏菜单抽屉（Base UI Sheet），选中导航项自动关闭；表格单元格自带 `data-label`，配合全局样式在移动端按字段标签展示；弹层、下拉选择、表单控件均按响应式断点适配。所有样式与交互都在前端 React/Tailwind 工程内，不再有独立的 `mobile.js` / `mobile.css` 脚本。
- **时间范围**：「用量」与「请求记录」共用预设区间（今天 / 近 24h / 近 3d / 近 7d / 近 30d / 全部 / 自定义分钟级起止）。「今天」和自定义由浏览器按本地时区计算时间戳发给后端，避免容器 UTC 时区把日期切错；请求记录的时间过滤直接下推到 SQLite `WHERE time_ms BETWEEN ...` 完成。

### 查询失败与导出

在「运行日志」选择请求记录或任务历史，可选今天、滚动时间段、全部历史或自定义起止时间。先筛选再按时间倒序取最近记录。请求搜索 `q` 可用空格组合账号、模型、路径、请求 ID、IP、UA 和失败类别/说明，如 `glm upstream_auth`。HTTP 200 的 SSE 错误帧和 MCP 工具错误也按失败记录；最终成功的内部重试不残留失败原因。

接口要求面板鉴权。`from` / `to` 为闭区间，支持 Unix 秒、毫秒及 RFC3339；无效或反向范围返回 400。导出文件每行一个 JSON 对象，账号用代号，省略 UID、来源 IP、UA；任务说明只显示可识别的固定文案，历史自由文本不直接展示或导出。导出不包含运行日志原文、提示词、回复、账号凭证或媒体回执。示例：

```bash
curl -fsS -H "Authorization: Bearer $WB2A_API_KEY" \
  'http://localhost:7863/panel/api/history/export?kind=tasks&task_type=keepalive&status=failed&from=2026-12-01T00:00:00Z&to=2026-12-31T23:59:59Z' \
  -o tasks.ndjson
```

### 调用来源（IP / User-Agent）

请求记录中的来源 IP 按 `X-Forwarded-For` 首段 → `X-Real-IP` → TCP 对端地址顺序提取；User-Agent 截断到 200 字节。记录开关 `logging.request_client_info` 默认开启且**支持在线热改**；关闭后新写入的记录不再包含 IP 和 UA（stdout 表格流水行同样不再打印来源段）。

## 部署运维与工具脚本

### Docker 镜像说明

`Dockerfile` 为多阶段构建：

1. **前端阶段** `node:22-alpine`：`npm ci` + `npm run build` 产出 `dist/`；
2. **Go 编译阶段** `golang:1.23-alpine`：使用默认 Go 模块源和校验服务拉取依赖，以 `CGO_ENABLED=0` 编译四个纯静态二进制：
   - `/app/wb2api`（主网关）
   - `/app/login`（`cmd/login`）、`/app/signin_bin`（`cmd/signin`）、`/app/credit`（`cmd/credit`）
3. **运行阶段** `alpine:3.20`：包含 `python3`、`bash`、`curl/wget`（wget 用于健康检查）、时区数据等；以非 root 用户 `app`（uid 10001）运行，预建 `/app/auths` 和 `/app/data`（属主 10001）；内置 `HEALTHCHECK` 每 30s 检查一次 `/healthz`。

镜像 CI（`.github/workflows/docker-ghcr.yml`）在 `main` 分支推送和 `v*` tag 时构建 `linux/amd64`、`linux/arm64` 多架构镜像；`go-binaries.yml` 在每次 PR 与推送时执行前端构建与测试、`go test ./...` 及五平台二进制交叉编译验证。

### 工具脚本

| 脚本 / 命令 | 用途 |
|---|---|
| `./login.sh` | 设备授权 OAuth 登录 → 写 `auths/` → 首次签到 → 重启容器（非 Docker 环境手动重启进程） |
| `./signin.sh [auths_dir]` | 独立批量签到工具（过期 token 先刷新） |
| `./credit.sh` / `./credit.sh -json` | 积分日报（美化输出 / 原始 JSON） |
| `python3 scripts/probe_active.py` | 活跃上报手动诊断（默认只读探测；执行上报/领养等写操作默认 dry-run，需加 `--yes`） |
| `python3 scripts/probe_max_tokens.py` | 探测各模型真实输出上限（区分「静默钳制到上限」与「模型主动停止」） |
| `go run ./cmd/trial` | 内部试用/协议验证工具（需指定账号） |

`scripts/` 下还保留有早期用于拆解单个任务步骤的独立 Python 脚本（`task_first_buddy.py`、`task_model_chat.py` 等），仅作为协议排障参考；日常使用直接点面板「任务」或「任务中心」即可，它们全部基于 Go 原生实现，不依赖这些脚本。

### 探测模型真实输出上限

上游目录声明的 `max_output_tokens` 部分模型存在**静默钳制**（声称 1M 实际只输出 32K 也不报错）。通过探测脚本生成实测报告供面板展示：

```bash
python3 scripts/probe_max_tokens.py --base http://127.0.0.1:7863/v1 --key your-api-key --panel-out data/output_probes.json
```

- 该文件保存在 `state_file` 同目录（默认 `data/output_probes.json`），是少数**仍然使用 JSON 文件**的展示数据（因为它由外部 Python 脚本生成）；
- 网关通过 `GET /panel/api/model_probes` 每次请求只读该文件，**脚本写完下次查面板立即生效，无需重启**；
- 未探测的模型显示上游声称值，不受影响。

### 账号恢复与管理

- **凭证管理**：账号池显示访问凭证的剩余时间，单号「保活」可立即刷新。保活连续 3 次收到 12153 会禁用账号；明确撤销授权则立即停用，须在面板重新授权同一账号。面板登录或导入成功后自动恢复选号。凭证更新与登录、移除协调写盘；写回失败时，同进程下一次刷新先重试落盘，避免重复提交旧刷新令牌。
- **直接改凭证文件**：手动往 `auths/` 放入新的 `workbuddy-<uid>.json` 后，可重启进程或调用面板「添加账号」触发 `SyncToDir` 对齐。移除账号建议在面板点「移除」（会同时从池和磁盘清理），只手动删 `auths/` 文件在重启 `SyncToDir` 时也会从池中剔除。

## 安全与合规

### 凭据与数据库保护

- **凭证明文存储**：`auths/workbuddy-<uid>.json` 内存放明文 `accessToken` / `refreshToken`。程序刷新 token 时通过 `SaveAtomic` 以 `0600` 权限原子写回（先写 `.tmp` 再 rename）；初次手工放置或 `login.sh` 写入的文件建议确认权限为 `chmod 600 auths/*.json`。
- **SQLite 文件权限**：SQLite 主库 `workbuddy.db` 包含账号运行态、积分、用量、请求元数据和视频任务回执。增量升级保留旧回执及旧任务行，建议数据目录 `data/` 保持 `0700` 或限制属主访问。
- **git 隔离**：`.gitignore` 已排除 `auths/`、`data/`、`backups/`、`config.json`、`*.key`、`*.pem`、`*.env`、`docs/` 以及除 `README.md` 外的所有 `*.md` 文件。**切勿**强制 `git add -f` 提交凭证或数据库文件。
- **日志脱敏**：stdout 表格日志和 SQLite `request_logs` 表**绝不记录** `Authorization` 头、提示词正文、模型回复正文或 token 明文；日志中账号标签只显示昵称与 UID 前 8 位。

### 网络暴露与公网风险

- 网关自身提供 HTTP 服务（默认监听 `:7863`），**不内置 TLS**；
- 如需暴露到公网或局域网，**必须**：
  1. 设置高强度的非空 `api_key`（在线改 `api_key` 后立即对所有新请求生效，包括面板 API）；
  2. 前置 Nginx / Caddy / Cloudflare Tunnel 等反向代理提供 **HTTPS** 与请求限流；
  3. 面板页面本身不含密钥，但 `/panel/api/*` 与 `/status` 都受 `api_key` 保护。请勿把管理面板直接裸露在无鉴权的公网端口上。

### 合规边界

- 仅限本人授权账号在本机或私有环境使用，遵守 CodeBuddy / WorkBuddy 平台服务条款与所在地法律；
- 不得用于批量注册账号、额度转售、违规分发或搭建收费中转站；
- 上游 CodeBuddy / WorkBuddy 属于腾讯系商业产品，本项目为非官方协议适配工具，不对上游策略变化、账号限流封禁或使用结果承担责任。

## 常见问题（FAQ）

### 1. 429 `code=6004`（模型级限流）的冷却语义是什么？

`6004` 是某个具体模型的使用量超限（msg 常带「将在 YYYY-MM-DD HH:MM:SS UTC+8 重置」），不是整个账号被封：

- 上游发出有效 `Retry-After` 时，按明确的等待窗口冷却该账号，暂停兜底探测。没有该头时，若 msg 带明确的重置时间，网关把冷却 `until` 对齐到该墙钟（并受 `soft_rate_max` 封顶），同时记入**该模型独立冷却表 `modelCooldowns`**；
- **切其他模型立即可用**：只要请求换一个模型名，该账号在其他模型上仍视为健康（会话粘性同样按当前模型判活，该模型被限不会卡住切换）；
- 没有重置时间文案或普通非 6004 的 429，仍走账号级软冷却 `soft_rate` 指数退避。

### 2. 多图或长上下文请求报 `read body: i/o timeout` 或 413 怎么办？

先区分网关字节上限、上传超时和模型上下文长度：

- `413 request_too_large`：检查含 Base64 的完整 JSON 大小，按需调大 `server.max_payload_bytes`（默认 64 MiB，支持热改），并检查反代的 `client_max_body_size`；
- `400 invalid_request_error: cannot read request body`：检查上传中断、`server.read_timeout`（默认 300s，修改需重启）及反代超时；
- `400 prompt_too_long`（业务码 `11115`）：上游明确返回上下文超出模型窗口，网关不罚号直接透传原文。换模型或减少历史消息；
- 客户端在 body 还没发完就主动断开，网关读取阶段返回 400，不会把半截残缺 JSON 转发给上游误伤账号。

### 3. Docker 部署登录后报权限错误（`permission denied`）？

容器默认以 `app`（uid 10001）运行，而宿主机创建的 `./auths`、`./data` 目录属主是你当前用户。同时写 `auths/*.json`（0600）和 `data/workbuddy.db`（含 `-wal`/`-shm`）都需要目录可写。

三种解决方式任选其一：

```bash
# 方案 1（推荐，无需 root 容器）：让容器直接用你当前用户的 UID/GID 运行
PUID=$(id -u) PGID=$(id -g) docker compose up -d --force-recreate
# 或写入 .env 文件长期生效（.env 已被 gitignore）：
#   PUID=1000
#   PGID=1000

# 方案 2：把挂载目录属主交给容器默认用户 10001（需 sudo）
sudo chown -R 10001:10001 ./auths ./data
# 注意 config.json 若单独挂载且需要面板在线保存，也要确保运行用户可写：
sudo chown 10001:10001 ./config.json
```

```yaml
# 方案 3：在 docker-compose.yml 的 wb2api 服务下设置（NAS/群晖不便 chown 时用）
user: "0:0"
```

> **特别排查 SQLite 报错 `attempt to write a readonly database`**：99% 是因为 `data/` 目录属主不可写，或者目录里有别人（root）先跑过一次后留下的 `workbuddy.db` / `workbuddy.db-wal` 文件。检查并 `chown -R` 整个 `data/` 目录（不只 `workbuddy.db` 单文件），然后用新属主用户运行容器。

### 4. 升级到 SQLite 版本后，原来的 `state.json` / `requests-*.jsonl` 去哪了？

它们已被自动导入 `data/workbuddy.db`，原文件改名为 `*.migrated-bak`（例如 `state.json.migrated-bak`、`request-logs/requests-2026-12-01.jsonl.migrated-bak`）保存在原位置。

- **不需要手动删除**，程序以后也不会再读写它们；
- 确认新版本运行正常、历史数据都在面板里能看到后，你可以自行删除这些 `.migrated-bak` 文件释放磁盘空间；
- 想找回历史备份请用文件管理工具直接查看，不要把它们改回原名塞回目录（已有迁移标记，改回去也不会被重复读取）。

### 5. 提示词被上游内容审核误杀（`blocked by security policy`）怎么办？

- 若你**信任网关自有提示词或已配置自定义提示词**，在面板「配置 → 提示词」里将模式改为 `custom`（替换）或 `append`（追加），再保存（立即生效，无需重启），出站即不再携带客户端 CLI 的 system 模板句；
- 若你想**保留客户端原始 system**（如 Claude Code 编程规范），保持默认 `passthrough` 并开启 `features.sanitize_blacklist_fingerprints`。首次遇到审核拦截网关会自动换成中性提示词重试当前请求，且只对这段 system 生效，不影响别的客户端；
- 若遇到 `11-128` `request illegal` 或 `unapproved channel`，这是**通道/指纹校验失败而不是提示词问题**，换提示词无用。检查出站 `User-Agent`（或配置 `upstream.user_agent`、`upstream.client_name`）是否对齐官方客户端。

### 6. 如何让上游官网「使用端」统计归类为 WorkBuddy 桌面端？

上游按出站 User-Agent 归因来源。可以在面板或 `config.json` 中设置：

- 默认情况下（`upstream.user_agent` 留空）出站已经是官方桌面端三段式 `WorkBuddy/<client_version> <WorkBuddy|WorkBuddy AI>/<client_version> CLI/<cli_version>`；如需整体覆盖 UA，再把 `upstream.user_agent` 设为完整字符串；
- 如需附带 `X-IDE-*` 用量归属头，可将 `upstream.client_name` 配为 `WorkBuddy`。

`upstream.user_agent` 属于装配期配置，修改后需重启进程生效。

### 7. 账号被禁用（Disable）后如何恢复？

区分两种原因：

- **手动禁用**：直接在面板点该账号的「解冻/复活」（`revive`）即可恢复进池，禁用状态在 SQLite 中同步清除；
- **连续 12153 session dead 自动禁用**：凭证刷新会话已被上游作废，光解冻还会再次失败。需要**重新 OAuth 登录**覆盖 `auths/` 下对应账号的 `refreshToken`（面板「添加账号」或用 `./login.sh`），然后再点「解冻」即可。

## 代码结构导览

```text
.
├── cmd/
│   ├── server/                # 主服务入口（main.go 装配、config.go 配置解析/校验/热应用差分、wiring.go）
│   ├── login/                 # 命令行 OAuth 登录工具
│   ├── signin/                # 命令行批量签到工具
│   └── credit/                # 命令行积分查询工具
├── internal/
│   ├── auth/                  # 凭证解析、Realm()/企业版判定、refresh 并发锁与 SaveAtomic 落盘（auths/*.json）
│   ├── pool/                  # 账号池：选号策略（加权/轮询/顺序耗尽）、冷却熔断、积分快照、StateBackend 持久化接口
│   ├── server/                # HTTP 网关核心：chatIngress 入口、executeChat 主循环、账号处置、按 system 指纹分桶降级 degrade.go、
│   │                          #   三协议适配 compat_*.go、托管工具 hosted.go、媒体 media*.go、联网搜索与 MCP
│   ├── upstream/              # 上游协议客户端：SSE 处理(sse.go)、负载改写(payload.go/thinking.go)、DSML 还原(dsml.go)、
│   │                          #   错误分类(client.go Classify)、头族(headers.go)、签到/旅行/成长任务 RPC
│   ├── storage/               # 【阶段 3 新增】SQLite 底座：schema 迁移(storage.go)、kv_blobs(kv.go)、
│   │                          #   请求日志 SQL 归档后端(reqlog_store.go)、任务历史与异步写入器(taskruns.go)、旧文件迁移(bridge.go)
│   ├── livecfg/               # 运行期热生效配置不可变快照（atomic.Pointer）：api_key/soft_rate/脱敏/隐藏模型/global.enabled/提示词
│   ├── session/               # 会话粘性路由（TTL/GC/按模型判活）与请求头族 ID 生成
│   ├── scheduler/             # 定时任务排程、热重排 Reconfigure、RunObserver 观测回调、签到/活跃/保活/旅行/夜猫子实现
│   ├── usage/                 # 用量时间桶聚合（小时桶 + 日桶折叠，支持 BlobBackend 存 SQLite）
│   ├── credithist/            # 积分变动账本（余额基线对比 + 流水，支持 BlobBackend 存 SQLite）
│   ├── reqlog/                # 请求指标统计与可插拔 ArchiveBackend（生产用 SQLite，测试/默认保留原 JSONL 文件实现）
│   ├── redisstore/            # Upstash Redis 可选镜像（池快照与粘性会话）
│   ├── panel/                 # Web 管理面板后端 API + go:embed web/dist 静态服务 + 任务中心/一键任务/补偿/OAuth 登录接口
│   └── panel/web/             # React 19 + Vite + Tailwind + shadcn(Base UI) 前端源码
├── scripts/                   # probe_active.py、probe_max_tokens.py 等诊断/探测脚本
├── Dockerfile                 # 三阶段构建（前端 Vite → Go CGO_ENABLED=0 静态编译 → Alpine 运行）
├── docker-compose.yml         # 挂载 ./auths、./data、./config.json，支持 PUID/PGID 环境变量
├── build.sh                   # 本地一键构建脚本（前端构建 + CGO_ENABLED=0 编译）
└── config.example.json        # 完整配置参考
```

## 免责声明

本项目仅供学习和研究使用。使用者需遵守 CodeBuddy / WorkBuddy 服务条款，自行承担使用风险（包括账号封禁、条款违约等）。作者不对任何因使用本项目产生的直接或间接损失负责。

## License

本项目基于 **[MIT License](LICENSE)** 开源。

- 原始项目版权与许可归原始作者所有（原始项目 `https://github.com/Sliverkiss/workbuddy2api`，MIT）；
- 直接上游增强面板项目 `linguo2625469/workbuddy2api-panel` 亦基于 MIT 协议，相关部分版权声明按 MIT 要求保留于 `LICENSE` 文件；
- 本分支（`inuyume/workbuddy2api-panel`）的后续修改同样按 MIT 协议提供。当前 `LICENSE` 文件内保留的原始版权声明为 `Copyright (c) 2026 Sliverkiss` 与 `Copyright (c) 2026 linguo2625469`，在源码或二进制中再分发时请一并保留。
