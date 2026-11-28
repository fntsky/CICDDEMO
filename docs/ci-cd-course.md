# CI/CD 实战：从 Git Push 到公网访问

> **修订版说明**：本文根据本仓库实际完成并验证的 CI/CD 流程改写。原稿以 Vite + Node.js + Docker + Self-hosted Runner 为蓝本；本版改为 **Go 单二进制 + SQLite + GitHub-hosted Runner + SSH + Cloudflare Quick Tunnel**。原稿中仍然成立的概念、课堂节奏和练习形式保留，但命令、工作流、部署方式、验收项和故障案例均已按真实项目修订。
>
> **建议时长**：90 分钟（可拆成两次课）
>
> **对应仓库**： [fntsky/CICDDEMO](https://github.com/fntsky/CICDDEMO)

![设备目录](screenshots/catalog.png)

---

## 0. 本版改了什么

| 原稿内容 | 修订后的内容 | 原因 |
|---|---|---|
| Vite / Node.js / Nginx 静态站 | Go 后端 + 内嵌前端 + SQLite，单二进制 | 与当前项目技术栈一致 |
| Docker 构建与容器替换 | 直接部署单二进制，使用 PID + 健康检查管理进程 | 单实例 SQLite 项目使用 Docker 收益有限；先讲清 CI/CD 主线，Docker 放在扩展 |
| Self-hosted Runner 部署 | GitHub-hosted Runner 通过 SSH 部署 | 部署机已有 SSH；GitHub-hosted Runner 足以完成构建和远程部署 |
| Cloudflare Tunnel 只做概念介绍 | 实际安装 cloudflared、启动 Quick Tunnel、提取 URL、做公网健康检查 | 部署机 80/8080 入站不可用，需要真实可行的公网入口 |
| 示意性 Actions 片段 | 与仓库工作流一致的 Action 版本、条件和产物传递 | 避免“看起来能跑、实际跑不通” |
| 只讲成功路径 | 增加真实的 KEX 卡顿、跨网络上传慢、flock 被继承、临时 URL 失效等案例 | 这些是自动化部署里最有教学价值的故障 |
| 手动回滚 Docker 镜像 | 部署失败自动回滚 + `git revert` 触发重新部署 | 更符合本项目的版本管理方式 |

> 如果课程希望保留 Docker 或 Self-hosted Runner，可以作为“方案对比”放在第 13 节，不建议把它们和本项目的 CD 主线混在一起。

---

## 1. 一节课先讲清楚：CI/CD 到底自动化了什么

开发者修改代码后，通常要重复完成：

1. 检查代码格式和静态错误；
2. 安装依赖、运行测试；
3. 构建可部署产物；
4. 上传产物到服务器；
5. 停止旧版本、启动新版本；
6. 检查服务是否健康；
7. 对外提供可访问地址。

**CI（Continuous Integration，持续集成）**负责前 3 步：每次提交都自动检查、测试和构建。  
**CD（Continuous Delivery / Continuous Deployment，持续交付/部署）**负责后 4 步。持续交付通常保留人工上线确认；持续部署则在检查通过后直接上线。

本课程实现的是**持续部署**：`git push` 后自动测试、构建、上线，并自动完成公网入口和健康检查。

一句话记住：

> **CI 回答“这份代码能不能进入部署队列”，CD 回答“怎样把已验证的产物安全地替换线上版本”。**

---

## 2. 课程最终架构

```mermaid
flowchart LR
    A[开发者 git push] --> B[GitHub Repository]
    B --> C{Test job\n格式/vet/race/契约测试}
    C -->|失败| X[停止，不部署]
    C -->|成功| D[Build job\nLinux amd64 + 压缩产物]
    D --> E[上传 Artifact]
    E --> F[Deploy job\nGitHub-hosted Runner]
    F -->|SSH 密码 Secret\n固定 Host Key + KEX| G[部署机]
    G --> H[labborrow\n127.0.0.1:8080]
    H --> I[cloudflared Quick Tunnel]
    I --> J[公网 HTTPS\nhttps://随机名.trycloudflare.com]
```

### 2.1 技术选择

| 层次 | 本项目选择 | 说明 |
|---|---|---|
| 应用 | Go `net/http` + SQLite | 单二进制，前端经 `go:embed` 内嵌 |
| CI | GitHub Actions，`ubuntu-latest` | 官方托管 Runner，免维护 |
| 测试 | Go 单元/集成测试 + Bash HTTP 契约测试 | 76 项 HTTP 契约检查 |
| 构建 | `CGO_ENABLED=1 GOOS=linux GOARCH=amd64` | `go-sqlite3` 依赖 CGO |
| 产物 | gzip 压缩的 Linux 二进制 + SHA256 | Artifact 在 job 间传递 |
| CD | GitHub-hosted Runner → SSH | 通过仓库 Secret 提供 SSH 密码 |
| 进程管理 | `nohup` + PID 文件 + 健康检查 | 课堂环境足够简单、可观察 |
| 公网入口 | Cloudflare Quick Tunnel（TryCloudflare） | 无需开放 80/443 入站端口 |

### 2.2 为什么不是 Docker

本应用是一个 Go 二进制 + SQLite 文件。直接部署有以下优势：

- 镜像内外都要处理数据卷、SQLite 权限和时区，增加课堂噪音；
- 单机单实例下，容器没有明显的隔离收益；
- 二进制部署能让学生直接观察 PID、文件替换、健康检查和回滚。

Docker 仍然是重要技能，建议在掌握本课程主线之后，作为第 13 节的扩展实验：写 Dockerfile、构建镜像、用容器端口映射代替直接进程。

### 2.3 为什么不是 Self-hosted Runner

Self-hosted Runner 适合“部署机不能从公网被 SSH 访问”或“构建需要访问内网资源”的场景；它需要额外维护 Runner 进程、权限和升级。

本项目的部署机有公网 SSH（仅 22 端口开放），因此采用：

- **GitHub-hosted Runner 负责构建**；
- **工作流通过 SSH 完成部署**。

代价是仓库需要保存部署凭证。本例使用 GitHub Secret 保存密码；生产环境更推荐 SSH key + 限制命令。

---

## 3. 实验项目与本地预检

### 3.1 目录

```text
.
├── .github/workflows/ci-cd.yml   # CI/CD 主工作流
├── cmd/server/                   # 服务启动入口
├── internal/server/              # HTTP、数据库、业务逻辑
├── web/                          # 内嵌前端
├── scripts/acceptance.sh         # 76 项 HTTP 契约检查
├── deploy/remote-deploy.sh       # 远程部署、健康检查、回滚、隧道
├── docs/ci-cd-course.md          # 本文档
├── data/                         # 运行时 SQLite（不提交）
└── Makefile
```

### 3.2 本地运行与测试

```bash
cd /mnt/e/code/CICDDEMO

make build

# 单元 + 集成测试（含 race）
CGO_ENABLED=1 go test -race ./...

# 本地启动
./bin/labborrow
```

另开终端运行契约验收：

```bash
BASE_URL=http://127.0.0.1:8080 ./scripts/acceptance.sh
```

当前验收覆盖：登录、鉴权、设备列表、设备幂等创建、申请幂等、时间规则、维修拦截、权限、取消、释放名额、审批、领取、归还、分页与错误信封，共 **76 项检查**。

本地验收的作用是把问题提前到 CI 之前发现，而不是把 CI 当作第一次运行测试的地方。

---

## 4. GitHub Actions 基础

### 4.1 五个核心概念

| 概念 | 在本仓库中的例子 |
|---|---|
| Workflow | `.github/workflows/ci-cd.yml` |
| Event | `push`、`pull_request`、`workflow_dispatch` |
| Job | `test`、`build`、`deploy` |
| Step | `go vet ./...`、上传 Artifact、SSH 部署 |
| Artifact | 压缩后的 `labborrow` 二进制 |

### 4.2 触发条件

```yaml
on:
  push:
    branches:
      - "**"
  pull_request:
  workflow_dispatch:
```

- 任意分支的 push 都会跑 CI；
- PR 会跑 CI，但**不会部署**；
- `workflow_dispatch` 允许教师或维护者从 Actions 页面手动重跑；
- 部署 Job 还有额外限制：只有 `refs/heads/main` 且事件是 push 或手动触发时执行。

```yaml
jobs:
  test:
    ...
  build:
    needs: test
    ...
  deploy:
    needs: build
    if: ${{ github.ref == 'refs/heads/main' && (github.event_name == 'push' || github.event_name == 'workflow_dispatch') }}
    ...
```

`needs` 构成依赖链：**测试失败 → 构建不执行 → 部署不执行**。

### 4.3 最小权限与并发

```yaml
permissions:
  contents: read
```

工作流默认只需要读取代码。部署 Job 还使用：

```yaml
concurrency:
  group: production-deploy
  cancel-in-progress: false
```

避免两个部署同时写部署目录；测试 Job 则允许新提交取消旧测试，节省 Runner 时间。

---

## 5. 实现 CI：检查、测试、构建

### 5.1 Test job

真实工作流中的核心步骤：

```yaml
- uses: actions/checkout@v7
- uses: actions/setup-go@v7
  with:
    go-version: stable
    cache: true
- run: go vet ./...
- run: go test -race ./... -count=1
```

此外还有：

1. `gofmt -l` 检查代码格式；
2. 构建测试二进制；
3. 使用临时 SQLite 数据库启动服务；
4. 等待 `http://127.0.0.1:18080/` 就绪；
5. 执行 `scripts/acceptance.sh`；
6. 失败时上传测试服务日志。

测试数据库放在 `$RUNNER_TEMP`，不会污染仓库。测试进程使用 `trap` 在任务结束时清理。

为什么不仅跑 `go test`？

> 因为真实交付风险还包括路由、认证中间件、SQLite 连接、时间格式、状态机、响应信封和公网协议。HTTP 契约测试从用户视角验证这些组合行为。

### 5.2 Build job

```yaml
- uses: actions/checkout@v7
- uses: actions/setup-go@v7
- run: |
    CGO_ENABLED=1 GOOS=linux GOARCH=amd64 \
      go build -trimpath -ldflags="-s -w" -o dist/labborrow ./cmd/server
    gzip -9 -n -c dist/labborrow > dist/labborrow.gz
    (cd dist && sha256sum labborrow > labborrow.sha256)
- uses: actions/upload-artifact@v7
  with:
    name: labborrow-linux-amd64
    path: dist/
```

关键点：

- **在 CI 中构建，不在部署机上编译**：部署机不需要 Go 工具链；
- **固定构建目标**：`linux/amd64`，与部署机一致；
- **保留 SHA256**：部署端再次校验，排除传输损坏；
- **压缩传输**：跨地域网络下，3 MB 级传输比 8 MB 级稳定得多；
- **Artifact 是唯一交付物**：deploy Job 不重新编译，保证“测试过的版本”就是“上线的版本”。

### 5.3 第一个课堂实验

在本地修改一处不会破坏功能的内容，例如页面文案：

```bash
git add web/index.html
git commit -m "docs: tweak catalog copy"
git push
```

到 GitHub Actions 页面观察：

```text
Test and contract checks → Build Linux amd64 binary → Deploy to production
```

只有前两个 Job 成功，第三个才会启动。这是“测试失败时停止部署”的最小验证。

---

## 6. CD 前置配置：服务器与 Secret

### 6.1 服务器边界

本课程假定部署机：

- Linux x86_64；
- 允许 GitHub-hosted Runner 通过 SSH 登录；
- 部署用户不需要 root；
- 应用绑定 `127.0.0.1:8080`，**不向公网开放 Web 入站端口**；
- 机器可以主动访问 Cloudflare。

部署目录：

```text
/home/<user>/labborrow
├── bin/
│   ├── labborrow
│   ├── labborrow.previous
│   └── cloudflared
├── data/
│   └── labborrow.db
├── logs/
│   ├── server.log
│   └── cloudflared.log
├── labborrow.pid
├── cloudflared.pid
├── TRYCLOUDFLARE_URL
└── RELEASE
```

### 6.2 SSH 安全设置

本仓库实际使用：

- 固定服务器主机公钥（known_hosts 中一行 `ssh-ed25519`）；
- 固定 `curve25519-sha256` KEX；
- `sshpass -e` 读取 Secret，不把密码写在命令行；
- `timeout` 包裹 SSH/SCP，防止握手或传输卡死；
- 未把部署用户配置成免密 sudo 依赖。

> 课程演示可以使用密码认证；生产环境建议使用专用 SSH key、限制 `authorized_keys` 的 `command=`，或使用 self-hosted runner。

### 6.3 配置 GitHub Secret

在仓库中设置：

```bash
gh secret set DEPLOY_SSH_PASSWORD --repo <owner>/<repo>
```

命令会提示输入值；值不会进入 Git，GitHub Actions 日志会将其显示为 `***`。

工作流里这样读取：

```yaml
env:
  SSHPASS: ${{ secrets.DEPLOY_SSH_PASSWORD }}
```

然后使用 `sshpass -e ssh ...`。不要使用 `sshpass -p 密码`，因为那会让密码出现在进程参数和日志中。

### 6.4 首次引导 cloudflared

工作流会：

1. 下载固定版本的 `cloudflared-linux-amd64`；
2. 用固定的 SHA256 校验；
3. 压缩后上传；如果远端已经存在同版本则跳过；
4. 远端解压并验证版本。

本课程的实测环境中，GitHub Runner 向中国大陆服务器上传 40 MB 的 cloudflared 原始文件非常慢，所以部署脚本采用“固定版本 + gzip + 版本检测 + 首次缓存”的策略：只在远端缺失时上传一次，后续发布复用。首次部署应预留更长时间。

这也是一个重要的工程认知：

> CI/CD 自动化应用发布，不代表所有基础设施准备都要塞进一次流水线。机器初始化、SSH、防火墙、运行时依赖可以是“一次性 bootstrap”，但必须把 bootstrap 过程记录成可重复的文档或脚本。

---

## 7. 实现 CD：从 Artifact 到线上进程

### 7.1 Deploy job 的职责

```yaml
deploy:
  needs: build
  if: main 分支的 push 或手动触发
  runs-on: ubuntu-latest
  environment: production
```

步骤顺序：

1. 下载构建 Artifact；
2. 准备并校验 cloudflared；
3. 配置固定 Host Key；
4. SSH 创建远端目录；
5. SCP 上传压缩后的二进制与部署脚本；
6. 校验 SHA256；
7. 执行远端部署脚本；
8. 从远端读取 TryCloudflare URL；
9. 从 GitHub Runner 做一次公网 HTTPS 健康检查；
10. 将 URL 写入 Job Summary。

### 7.2 远端部署脚本的设计原则

`deploy/remote-deploy.sh` 不是简单的 `nohup ./app &`，而是包含可恢复性设计。

#### 1）部署锁

```bash
exec 9>"$LOCK_FILE"
flock -n 9 || fail "another deployment is already running"
```

防止两次部署同时替换文件。

#### 2）验证旧 PID 属于当前应用

```bash
exe="$(readlink -f "/proc/$pid/exe")"
[[ "$exe" == "$BIN" ]] || fail "PID 不属于当前应用，拒绝停止"
```

仅凭 PID 文件杀进程是危险的：服务器重启或 PID 复用时可能误杀其他进程。

#### 3）优雅停止 + 替换 + 启动

```bash
kill -TERM "$pid"
# 等待旧进程退出
cp -p "$BIN" "$PREV_BIN"
mv -f "$NEW_BIN" "$BIN"
nohup env ADDR="$ADDR" DB_PATH="$DB_PATH" "$BIN" \
  >>"$LOG_FILE" 2>&1 </dev/null 9>&- &
```

`9>&-` 这一行是实际踩坑后加上的：如果不关闭锁文件描述符，应用进程会继承部署锁，导致**下一次部署永远认为“已有一个部署在运行”**。启动新进程时必须关闭长生命周期不需要的 fd。

#### 4）健康检查与回滚

```bash
if wait_healthy 40; then
  ...
else
  # 收集日志
  # 用上一个二进制回滚
fi
```

真正的上线不是“进程启动成功”，而是“HTTP 请求能正常返回”。健康检查失败时要能看到日志，并尽可能回到上一个版本。

#### 5）绑定回环地址

```bash
ADDR=127.0.0.1:8080
```

外部流量统一从 Cloudflare Tunnel 进入，服务器不需要对公网开放 Web 端口。即使云安全组误开放 8080，也不会直接暴露应用。

### 7.3 为什么上传后还要校验 SHA256

SCP 本身有完整性校验，但跨网络、跨长时间连接、断点重试都可能出现意外。部署端重新计算 SHA256 是最便宜、最直观的“产物一致性”保障。教学上也可以借此区分：

- **构建成功**不等于**产物完整**；
- **传输成功**不等于**文件内容一致**。

---

## 8. 用 TryCloudflare 提供公网 HTTPS 入口

![登录页](screenshots/login-mobile.png)

### 8.1 为什么需要内网穿透

本实验服务器的 80 端口不可用，8080 也不适合作为公网入口。即使开放，直接暴露 Web 端口还需要额外处理：

- 公网 IP 与安全组；
- TLS 证书；
- 反向代理；
- 入站攻击面。

Cloudflare Tunnel 由部署机**主动**建立到 Cloudflare 的出站连接，再把公网请求转发回本机：

```text
Internet → Cloudflare Edge → 出站隧道 → cloudflared → 127.0.0.1:8080
```

Cloudflare Quick Tunnel 不需要域名和账号，运行后得到一个临时的 `*.trycloudflare.com` 地址，尤其适合课堂演示。

### 8.2 本仓库的实现

远端脚本执行：

```bash
nohup "$CLOUDFLARED" tunnel \
  --url "http://127.0.0.1:8080/" \
  --protocol http2 \
  --no-autoupdate \
  >>"$TUNNEL_LOG" 2>&1 </dev/null 9>&- &
```

启动后从日志中提取地址：

```bash
grep -Eo 'https://[A-Za-z0-9.-]+\.trycloudflare\.com' "$TUNNEL_LOG"
```

成功后写入：

```text
TRYCLOUDFLARE_URL
```

GitHub Actions 在部署完成后读取该文件，并执行：

```bash
curl -fsS --max-time 15 "https://....trycloudflare.com/"
```

只有公网 HTTPS 健康检查通过，部署 Job 才算成功。

### 8.3 复用与 URL 变化

- 如果 cloudflared 进程仍在运行，且当前 URL 从远端访问正常，部署脚本会复用该隧道；
- 如果进程退出或 URL 不可达，就重启隧道并获得一个新地址；
- URL 会写入 Actions 的 Job Summary，也会保存在部署机 `TRYCLOUDFLARE_URL`；
- 因此应用二进制更新时，Quick Tunnel URL 通常可以保持不变，但**它不是稳定域名**。

读取当前地址：

```bash
ssh <user>@<server>
cat ~/labborrow/TRYCLOUDFLARE_URL
tail -f ~/labborrow/logs/cloudflared.log
```

### 8.4 TryCloudflare 的边界

| 特性 | 说明 |
|---|---|
| 临时地址 | 隧道重启后可能变化 |
| 无 SLA | 只适合课堂演示、验收、临时展示 |
| 公开可访问 | 任何拿到 URL 的人都能访问登录页，必须依赖应用自身认证 |
| 功能限制 | 例如不适合 SSE 等长连接；是否有并发限制应以 Cloudflare 当次文档为准 |
| 进程依赖 | cloudflared 必须持续运行，服务器重启后不会自动拉起（本实现未配置 systemd） |
| 合规 | 面向正式互联网服务时需要评估相关网络、备案、隐私与安全要求 |

生产环境建议使用 **Cloudflare Named Tunnel + 自有域名 + Access 策略**，并用 systemd 或容器编排托管进程。

---

## 9. 完整端到端演示

### 9.1 演示步骤

| 步骤 | 操作 | 预期 |
|---|---|---|
| 1 | 本地运行 `go test -race ./...` 与 `scripts/acceptance.sh` | 全部通过 |
| 2 | 修改页面标题或文案，`git push` | GitHub Actions 启动 |
| 3 | 观察 Test job | 格式、vet、测试、76 项契约检查通过 |
| 4 | 观察 Build job | 生成压缩 Linux 二进制与 SHA256 |
| 5 | 观察 Deploy job | 上传、校验、远端启动、健康检查 |
| 6 | 查看 Deploy 步骤摘要 | 获得当前 `https://*.trycloudflare.com` |
| 7 | 浏览器访问 URL | 看到登录页 |
| 8 | 用演示账号登录并提交设备申请 | 前后端与数据库正常 |
| 9 | 再次修改文案并 push | 无人工操作，公网页面更新 |
| 10 | `git revert` 上一次提交并 push | 旧逻辑重新经过流水线上线 |

### 9.2 建议的课堂实验

#### 实验 A：让测试失败

故意把服务端密码校验或某个字段长度改错，提交后观察：

- Test job 失败；
- Build 和 Deploy 显示 skipped；
- 线上版本保持旧版本。

修复后再 push，确认恢复自动部署。这个实验直观展示“CI 失败阻断 CD”。

#### 实验 B：读取临时公网地址

部署成功后，在 Actions 页面找到：

```text
Deploy to production → Summary / Upload and restart on server
```

也可以 SSH 登录部署机：

```bash
cat ~/labborrow/TRYCLOUDFLARE_URL
```

用手机流量打开，验证不是依赖校园网或内网。

#### 实验 C：回滚

方案一：`git revert` 产生一次新的反向提交，重新走完整测试和部署。  
方案二：部署脚本在健康检查失败时会自动使用 `labborrow.previous` 回滚到上一个二进制。

注意区分：

- **构建失败/测试失败**：线上不会变；
- **启动失败**：自动回滚；
- **业务逻辑错误**：健康检查可能通过，需要 `git revert` 或业务监控发现。

#### 实验 D：观察锁和 PID

```bash
ssh <user>@<server>
cat ~/labborrow/labborrow.pid
cat ~/labborrow/cloudflared.pid
ps -o pid,etime,args -p "$(cat ~/labborrow/labborrow.pid)"
```

对比“进程启动成功”和“公网 HTTP 成功”的区别。

---

## 10. 实战故障记录

这些不是编造的课堂问题，而是本次端到端调试中真实出现的现象。

### 10.1 SSH 在 KEX 阶段长时间卡住

**现象**：TCP 22 能连上，认证前卡住；使用默认 KEX 长时间无响应。  
**处理**：显式固定兼容性更好的 KEX：

```bash
ssh -o KexAlgorithms=curve25519-sha256 ...
```

同时给 SSH/SCP 加 `timeout`，避免一个握手卡死占用整个 Job。

**教学点**：连接成功不等于协议握手完成；网络路径可能对某些算法或大包不友好。

### 10.2 跨地域上传非常慢

**现象**：GitHub Runner 上传几 MB 的二进制可能耗时数分钟，40 MB 的 cloudflared 更慢。  
**处理**：

- 构建产物先 gzip；
- Artifact 只传一次，部署 Job 使用下载的产物；
- cloudflared 固定版本，远端已安装则跳过；
- 首次 bootstrap 预留时间；
- 给传输设置独立超时，不把网络慢误当成代码失败。

### 10.3 应用进程继承了部署锁

**现象**：首次部署成功，第二次部署报“另一个部署正在运行”，但服务器上看不到部署进程。  
**原因**：远端脚本 `exec 9>lock` 后启动应用/云隧道，子进程继承 fd 9，长期持有 flock。  
**修复**：启动长生命周期子进程时关闭该描述符：

```bash
nohup ... "$BIN" ... 9>&- &
```

**教学点**：锁本身没错，错在锁的生命周期超出了部署脚本。排查要同时看进程、文件描述符和锁。

### 10.4 公网 8080 无法访问

**现象**：远端 `curl 127.0.0.1:8080` 正常，但从外部访问超时。  
**处理**：不把“开放更多端口”当作唯一解法，改用出站 Cloudflare Tunnel。应用绑定回环地址，减少暴露面。

### 10.5 隧道地址会变化

**现象**：重启 cloudflared 后旧 URL 失效。  
**处理**：地址写入文件、部署后读取并显示；尽量复用在健康检查中通过的现有隧道。对需要长期稳定入口的服务使用 Named Tunnel。

### 10.6 工作流版本与工具版本

本仓库已验证：

- `actions/checkout@v7`
- `actions/setup-go@v7`
- `actions/upload-artifact@v7`
- `actions/download-artifact@v8`
- `cloudflared 2026.11.2`（SHA256 固定）
- Go `stable`（GitHub Runner），本地 WSL2 验证用 Go 1.27rc2

Action 主版本会演进；开课前应查阅官方 Release。对安全要求高的仓库，建议把第三方 Action 固定到 commit SHA，而不是只写主版本。

---

## 11. 安全审查清单

- [ ] SSH 密码只存在于 GitHub Secret，不进入 Git、命令行参数或日志。
- [ ] Secret 定期轮换；演示结束后更换服务器密码。
- [ ] SSH 主机公钥固定，避免中间人攻击。
- [ ] 部署用户不是 root；工作流不依赖密码less sudo。
- [ ] 仅 `main` 分支可以触发部署；PR 只能跑 CI。
- [ ] `permissions: contents: read`，不要给工作流过宽权限。
- [ ] 生产环境使用 GitHub Environment 审批或分支保护。
- [ ] 关键产物校验 SHA256。
- [ ] 公网 TryCloudflare 地址会公开暴露登录页；不要把未授权访问当作内网服务使用。
- [ ] 生产环境改用 SSH key、Named Tunnel、WAF/Access 和监控。
- [ ] 定期清理旧 Artifact、日志和旧的 cloudflared 进程。
- [ ] 避免在日志中输出 `SSHPASS`、完整环境变量或 App Secret。

---

## 12. 课堂安排与验收

### 12.1 时间安排（90 分钟）

| 环节 | 时长 |
|---|---:|
| CI/CD 概念与传统部署痛点 | 8 min |
| GitHub Actions 核心概念 | 8 min |
| 项目结构、本地测试与 76 项契约测试 | 12 min |
| CI：测试、构建、Artifact | 17 min |
| Secret、SSH 与 CD 实践 | 20 min |
| TryCloudflare 公网访问 | 10 min |
| 故障排查、安全与回滚 | 10 min |
| 总结与扩展 | 5 min |

### 12.2 课堂验收清单

- [ ] 项目已上传 GitHub。
- [ ] push 自动触发 CI。
- [ ] CI 自动执行格式检查、静态检查和测试。
- [ ] 契约测试覆盖核心 HTTP 行为（本仓库 76 项通过）。
- [ ] 测试失败时 Build/Deploy 不执行。
- [ ] Build 自动生成 Linux amd64 产物和 SHA256。
- [ ] Deploy 仅在 main 分支成功构建后发生。
- [ ] 部署通过 SSH 自动完成，不需要手工重启服务。
- [ ] 部署后可由公网 HTTPS 访问（TryCloudflare）。
- [ ] 修改代码后重新 push，公网页面自动更新。
- [ ] 能通过 `git revert` 回到之前版本。
- [ ] 能解释为什么 80 端口不可用、Cloudflare Tunnel 如何绕过入站端口限制。

### 12.3 思考题

1. 如果测试失败但构建成功，部署任务是否应该继续？为什么？
2. 如果健康检查返回 200，但业务逻辑有 bug，CI/CD 能发现吗？还需要什么？
3. 为什么远端脚本要校验 PID 对应的可执行文件，而不是直接 `kill $(cat pid)`？
4. 为什么应用只绑定 `127.0.0.1`，而不是 `0.0.0.0`？
5. TryCloudflare 的 URL 为什么不是稳定的生产域名？
6. 如果部署机没有公网 SSH，应如何改造部署方案？
7. 如果 GitHub Runner 不能访问部署机，有哪些替代路径？
8. 如何把一个 GitHub Actions 供应链风险降到最低？

---

## 13. 进阶扩展

### 13.1 Docker 化

保留当前 CI，然后将部署步骤改为：

```bash
docker build -t labborrow:$GITHUB_SHA .
docker rm -f labborrow || true
docker run -d --name labborrow \
  -p 127.0.0.1:8080:8080 \
  -v ~/labborrow/data:/app/data \
  labborrow:$GITHUB_SHA
```

适合需要多应用隔离、统一运行时的场景。注意 SQLite 数据卷和容器重启策略。

### 13.2 Self-hosted Runner

如果部署机没有公网 SSH，可以在服务器上安装 self-hosted runner，让 Runner 主动连 GitHub。优点是避免暴露 SSH；缺点是 Runner 本身承担执行任意工作流代码的风险，必须隔离并限制分支。详见 GitHub 官方文档。

### 13.3 Named Cloudflare Tunnel

使用自有域名和持久隧道：

- 固定公网域名；
- 支持 Cloudflare Access、WAF、TLS 策略；
- 用 systemd 或容器保障进程常驻；
- 更适合正式环境。

### 13.4 systemd 与自动启动

当前实现使用 `nohup` + PID 文件，不负责服务器重启后的自动恢复。生产环境应使用 systemd：

```ini
[Service]
ExecStart=/home/user/labborrow/bin/labborrow
Restart=always
```

并配合 `logrotate`、健康检查和监控告警。

### 13.5 Action 固定到 SHA

当前课程使用官方 Action 的主版本标签，便于阅读和跟随更新。生产仓库可以固定到经过验证的 commit：

```yaml
uses: actions/checkout@<commit-sha>
```

同时配置 Dependabot 跟进安全更新。

---

## 14. 授课准备清单

- [ ] 部署机已安装 SSH、可创建部署目录，云安全组不依赖公网 Web 端口。
- [ ] GitHub 仓库已设置 `DEPLOY_SSH_PASSWORD`（或改用 SSH key）。
- [ ] 已确认 Runner 到部署机的 SSH 路由和 KEX；必要时固定 `curve25519-sha256`。
- [ ] 部署机已有或首次引导 cloudflared；确认版本和 SHA256。
- [ ] 已完整跑通一次 CI/CD，保存 Actions Job Summary 中的 TryCloudflare URL。
- [ ] 已演练测试失败、部署失败和回滚。
- [ ] 已准备演示账号，并在课程结束前轮换真实服务器密码。
- [ ] 已核对 Actions 与 cloudflared 的版本；确认教学用私有仓库不会泄露敏感信息。

## 15. 参考资料

- GitHub Actions 官方文档：<https://docs.github.com/actions>
- `actions/checkout`：<https://github.com/actions/checkout>
- `actions/setup-go`：<https://github.com/actions/setup-go>
- `actions/upload-artifact` / `download-artifact`：<https://github.com/actions>
- Cloudflare Quick Tunnels：<https://developers.cloudflare.com/cloudflare-one/connections/connect-networks/do-more-with-tunnels/trycloudflare/>
- cloudflared Releases：<https://github.com/cloudflare/cloudflared/releases>
- GitHub Actions 安全加固：<https://docs.github.com/actions/security-guides>

> 文档修订于 2026-11-28，基于本仓库已运行的 Go + SQLite + GitHub Actions + SSH + TryCloudflare 实现。授课前请再次核对第三方版本与云服务限制。
