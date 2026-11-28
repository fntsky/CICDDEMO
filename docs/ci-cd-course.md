# CI/CD 说明书

## 1. CI/CD 是什么

CI/CD 是一套把软件代码从提交、检查、构建到发布串起来的工作方式。它的核心目标不是“多一个自动化工具”，而是让每次改动都能通过同一条可重复、可验证的路径到达运行环境，尽量减少人工操作带来的遗漏和不一致。

### 1.1 CI：持续集成

CI 是 Continuous Integration 的缩写，中文通常译为“持续集成”。

开发者把代码提交到共享仓库后，CI 系统自动完成：

- 拉取最新代码；
- 安装依赖；
- 代码格式检查与静态检查；
- 编译或构建；
- 运行自动化测试；
- 生成测试报告或构建结果。

CI 关注的问题是：

> 这次提交和现有代码合在一起，是否仍然可以正常工作？

CI 的价值在于尽早发现问题。问题越早发现，修复成本越低，也越不容易把不稳定版本交给部署环节。

### 1.2 CD：持续交付与持续部署

CD 通常有两种含义：

| 名称 | 英文 | 含义 |
|---|---|---|
| 持续交付 | Continuous Delivery | 每次通过检查后都生成可部署版本，但是否上线由人工决定 |
| 持续部署 | Continuous Deployment | 通过检查后自动上线，不需要人工确认 |

两者都以 CI 为基础。区别只在于最后一步是否保留人工审批。

CD 关注的问题是：

> 经过验证的版本，如何安全、可重复地送到用户手中？

### 1.3 CI 与 CD 的关系

```text
代码提交 → CI：检查、测试、构建 → 可部署产物 → CD：发布、验证、回滚
```

一个常见的错误是把 CI 和 CD 混成“自动执行一串命令”。真正可靠的流水线需要明确两件事：

1. **质量门禁**：哪些结果必须通过，才允许进入下一阶段；
2. **交付边界**：最终上线的产物，必须是被测试过的同一个产物。

---

## 2. 一条典型的 CI/CD 流水线

流水线的具体实现因项目而异，但通常包含以下阶段：

1. **触发**：代码推送、合并请求、标签发布或手动触发。
2. **准备**：检出代码，准备运行时、依赖和构建缓存。
3. **质量检查**：格式检查、静态分析、依赖安全检查。
4. **测试**：单元测试、集成测试、接口契约测试等。
5. **构建**：生成可部署的二进制、镜像、静态文件或安装包。
6. **保存产物**：把构建结果作为 artifact 归档，供后续阶段使用。
7. **部署**：将产物写入目标环境并启动新版本。
8. **验证**：执行健康检查或冒烟测试，确认服务可用。
9. **通知/归档**：记录版本、日志和结果；必要时通知相关人员。

一个阶段失败，后续阶段应停止；否则流水线的“门禁”就失去了意义。

---

## 3. GitHub Actions 语法

GitHub Actions 的工作流是放在 `.github/workflows/` 目录下的 YAML 文件。理解语法时，先记住三层结构：

```text
Workflow（整个 YAML 文件）
└── Job（一组执行任务）
    └── Step（一个命令或一个 Action）
```

### 3.1 基本概念

| 概念 | 说明 |
|---|---|
| Workflow | 一个完整的自动化流程，就是一个 YAML 文件 |
| Event | 触发工作流的事件，如 `push`、`pull_request`、`workflow_dispatch` |
| Job | 工作流中的一组任务，可并行或按依赖顺序运行 |
| Step | Job 中的单个步骤，可以执行命令或调用 Action |
| Action | 可复用的自动化组件 |
| Runner | 执行 Job 的计算环境 |
| Artifact | 在 Job 之间传递的构建产物或报告 |
| Secret | 加密保存的敏感配置，运行时注入，不应写进代码 |

### 3.2 YAML 的三个基本规则

```yaml
# 1. 使用键值对，冒号后面要有空格
name: example

# 2. 使用缩进表示层级，每层两个空格，不能用 Tab
jobs:
  test:
    runs-on: ubuntu-latest

# 3. 短横线表示数组项
steps:
  - name: 第一步
    run: echo hello
  - name: 第二步
    run: echo world
```

几个容易出错的细节：

- `name:` 和值之间必须有空格；`name:example` 不是合法的键值对。
- 同一个缩进层级必须一致；多一个或少一个空格可能改变整个结构。
- 数组项通常写成 `- key: value`，下一行与 `key` 对齐。
- YAML 中的 `#` 是注释，但出现在引号内的 `#` 是普通字符。
- 如果值本身包含 `:`、`#` 或特殊符号，建议用引号包起来。

### 3.3 Workflow 的骨架

一个最小可运行的工作流通常长这样：

```yaml
name: 示例流水线

on:
  push:
    branches: [main]

permissions:
  contents: read

jobs:
  test:
    name: 测试
    runs-on: ubuntu-latest
    steps:
      - name: 检出代码
        uses: actions/checkout@v7

      - name: 运行测试
        run: ./scripts/test.sh
```

各层的含义：

| 位置 | 字段 | 作用 |
|---|---|---|
| 顶层 | `name` | 显示在 Actions 页面的工作流名称 |
| 顶层 | `on` | 触发条件 |
| 顶层 | `permissions` | 授予 `GITHUB_TOKEN` 的权限 |
| 顶层 | `env` | 所有 Job 共享的环境变量 |
| 顶层 | `concurrency` | 控制同一工作流的并发运行 |
| 顶层 | `jobs` | 必填；工作流中的所有 Job |
| Job | `name` | 显示在 Actions 页面的 Job 名称 |
| Job | `runs-on` | 指定 Runner，例如 `ubuntu-latest` |
| Job | `needs` | 依赖的前置 Job |
| Job | `if` | 是否执行该 Job |
| Job | `environment` | 关联部署环境、审批和环境保护规则 |
| Job | `concurrency` | 控制该 Job 的并发 |
| Job | `timeout-minutes` | 超时时间 |
| Job | `env` | 该 Job 内共享的环境变量 |
| Job | `strategy` | 构建矩阵等策略 |
| Job | `outputs` | 向其他 Job 暴露值 |
| Job | `steps` | 必填；具体执行步骤 |
| Step | `name` | 步骤名称 |
| Step | `id` | 步骤标识，用于读取输出 |
| Step | `uses` | 引用一个 Action |
| Step | `with` | 向 Action 传入输入参数 |
| Step | `run` | 执行一条 Shell 命令 |
| Step | `shell` | 指定 Shell 类型 |
| Step | `working-directory` | 命令的工作目录 |
| Step | `env` | 该步骤的环境变量 |
| Step | `if` | 是否执行该步骤 |
| Step | `continue-on-error` | 失败后是否继续 |
| Step | `timeout-minutes` | 步骤超时时间 |

一个 Step 通常只写 `uses` **或** `run` 中的一个：

```yaml
# 写法一：执行命令
- name: 显示版本
  run: python --version

# 写法二：调用 Action
- name: 检出代码
  uses: actions/checkout@v7
```

`with` 只能配合 `uses` 使用；命令参数应放在 `run` 后面，或通过 `env` 传入。

### 3.4 触发器：`on`

`on` 可以写成单个事件、事件数组，或带筛选条件的事件对象。

```yaml
# 最简写法：任意 push
on: push
```

```yaml
# 多个事件
on: [push, pull_request, workflow_dispatch]
```

```yaml
# 带筛选条件
on:
  push:
    branches: [main, release/**]
    paths:
      - "src/**"
  pull_request:
    branches: [main]
  workflow_dispatch:
  schedule:
    - cron: "0 2 * * *"
```

常用事件：

| 事件 | 何时触发 |
|---|---|
| `push` | 向仓库推送提交或标签 |
| `pull_request` | PR 被创建、更新、重新打开等 |
| `workflow_dispatch` | 在 Actions 页面或通过 API 手动触发 |
| `schedule` | 按 cron 定时触发 |
| `workflow_run` | 另一个工作流完成时触发 |

注意事项：

- `branches` 是**目标分支的匹配规则**；`pull_request` 中匹配的是 PR 的目标分支，不是来源分支。
- 同一个事件下的 `branches` 与 `paths` 同时存在时，两者都要满足。
- `branches` 列表中的多个模式是“任一匹配即可”。
- `schedule` 使用 POSIX cron，时区为 UTC。
- `workflow_dispatch` 可以声明输入参数：

```yaml
on:
  workflow_dispatch:
    inputs:
      environment:
        description: 部署环境
        required: true
        default: staging
        type: choice
        options: [staging, production]
```

### 3.5 Job 之间的顺序：`needs`

默认情况下，多个 Job 可以并行执行。要规定先后顺序，使用 `needs`：

```yaml
jobs:
  test:
    runs-on: ubuntu-latest
    steps:
      - name: Test
        run: ./scripts/test.sh

  build:
    needs: test
    runs-on: ubuntu-latest
    steps:
      - name: Build
        run: ./scripts/build.sh

  deploy:
    needs: build
    runs-on: ubuntu-latest
    steps:
      - name: Deploy
        run: ./scripts/deploy.sh
```

执行顺序是：

```text
test → build → deploy
```

如果 `test` 失败，`build` 不会开始；如果 `build` 失败，`deploy` 不会开始。

一个 Job 可以依赖多个前序 Job：

```yaml
deploy:
  needs: [test, build]
```

### 3.6 条件：`if`

`if` 控制 Job 或 Step 是否执行。表达式放在 `${{ }}` 中，虽然 GitHub Actions 在某些位置允许省略，但写出来更清楚。

```yaml
# Job 级条件
deploy:
  needs: build
  if: ${{ github.ref == 'refs/heads/main' }}
  runs-on: ubuntu-latest
```

```yaml
# Step 级条件
- name: 上传失败日志
  if: ${{ failure() }}
  uses: actions/upload-artifact@v7
  with:
    name: failure-log
    path: logs/
```

常用条件函数：

| 函数 | 含义 |
|---|---|
| `success()` | 之前的步骤都成功（默认行为） |
| `failure()` | 之前有步骤失败 |
| `always()` | 不管成功失败都执行，常用于清理和上传日志 |
| `cancelled()` | 工作流被取消 |

注意：使用 `always()` 时要明确它会在取消或失败时执行，避免误做部署等有副作用的操作。

### 3.7 表达式：`${{ }}`

GitHub Actions 会在 Step 执行前先计算 `${{ }}` 中的表达式，再把结果填进配置。

```yaml
steps:
  - name: 显示当前提交
    run: echo "${{ github.sha }}"

  - name: 使用 Secret
    env:
      TOKEN: ${{ secrets.DEPLOY_TOKEN }}
    run: ./scripts/deploy.sh
```

常用上下文：

| 上下文 | 可读取的内容 |
|---|---|
| `github` | 触发事件、仓库、分支、提交 SHA、执行人等 |
| `secrets` | 仓库、环境或组织配置的 Secret |
| `env` | 工作流、Job 或 Step 中声明的环境变量 |
| `vars` | 仓库或组织配置的非敏感变量 |
| `needs` | 前置 Job 的输出和结果 |
| `steps` | 当前 Job 中指定 `id` 的步骤输出 |
| `job` | 当前 Job 的状态和容器信息 |
| `runner` | Runner 的操作系统、临时目录等信息 |
| `matrix` | 当前矩阵组合的变量 |

常用表达式示例：

```yaml
# 仅在 main 分支部署
if: ${{ github.ref == 'refs/heads/main' }}

# 某个步骤失败时执行
if: ${{ steps.test.outputs.result == 'failed' }}

# 字符串和条件组合
if: ${{ github.event_name == 'push' && github.ref == 'refs/heads/main' }}
```

需要区分两种变量语法：

| 写法 | 由谁处理 | 用途 |
|---|---|---|
| `${{ github.sha }}` | GitHub Actions | 表达式、上下文和条件 |
| `$MY_ENV` | Shell | 已经注入进程环境的普通环境变量 |

在 `run` 中要访问 Secret，通常先放入 `env`，再让程序从环境变量读取。不要把 Secret 直接拼进会被打印出来的命令。

### 3.8 在步骤之间传递值

#### 方式一：`env` 环境变量

```yaml
- name: 设置环境变量
  env:
    APP_ENV: staging
  run: ./scripts/check-env.sh
```

每个 Step 的 `env` 只对该 Step 生效。Job 级的 `env` 对该 Job 的全部 Step 生效。

#### 方式二：`GITHUB_ENV`

把值写入 `$GITHUB_ENV`，后续步骤可以通过环境变量读取：

```yaml
- name: 写入后续步骤的环境变量
  run: echo "APP_VERSION=1.2.3" >> "$GITHUB_ENV"

- name: 读取环境变量
  run: echo "$APP_VERSION"
```

#### 方式三：Step 输出

给 Step 设置 `id`，写入 `$GITHUB_OUTPUT`，后续用 `steps.<id>.outputs.<name>` 读取：

```yaml
- name: 计算版本
  id: version
  run: echo "value=build-${GITHUB_RUN_NUMBER}" >> "$GITHUB_OUTPUT"

- name: 使用版本
  run: echo "本次版本是 ${{ steps.version.outputs.value }}"
```

跨 Job 传递时，需要：

1. 产生输出的 Job 声明 `outputs`；
2. 下游 Job 通过 `needs.<job-id>.outputs.<name>` 读取；
3. 使用 `needs` 建立依赖关系。

### 3.9 保存和下载构建产物

Artifact 用于在同一个工作流的 Job 之间传递文件。构建 Job 上传，部署 Job 下载，避免重新构建。

```yaml
# 上传
- name: 上传构建产物
  uses: actions/upload-artifact@v7
  with:
    name: release
    path: dist/
    if-no-files-found: error
```

```yaml
# 下载
- name: 下载构建产物
  uses: actions/download-artifact@v8
  with:
    name: release
    path: dist/
```

Artifact 名称在同一个工作流运行中应保持唯一；下载失败通常是因为上传阶段没有成功，或名称、路径写错。

### 3.10 并发控制与超时

同一环境同时执行两次部署，可能造成进程、端口或数据库状态冲突。Job 级并发示例：

```yaml
deploy:
  runs-on: ubuntu-latest
  concurrency:
    group: production-deploy
    cancel-in-progress: false
```

- `group` 是并发组的名字；同名组同时只允许一个运行。
- `cancel-in-progress: false` 表示不要自动取消正在进行的部署。
- `timeout-minutes` 应设置合理上限，避免卡死任务无限占用 Runner。

### 3.11 常见语法错误

| 错误 | 结果 | 修正 |
|---|---|---|
| 使用 Tab 缩进 | YAML 解析失败 | 改成空格 |
| `run:echo hello` | 键值格式错误 | 写成 `run: echo hello` |
| 把 `with` 写在 `run` 步骤下 | `with` 不生效或报错 | `with` 只能配合 `uses` |
| Job 依赖写成 `needs: build-job name` | 找不到 Job | `needs` 填 Job id，不填显示名称 |
| 在 Shell 中直接写 `${{ secrets.X }}` 并期望它是环境变量 | 不安全且容易暴露 | 通过 `env` 注入，再用 Shell 变量访问 |
| 只在 PR 工作流中读取生产 Secret | Secret 为空或无法使用 | 检查触发事件、environment 和权限 |
| 直接把密码写进 YAML | 泄漏到 Git 与日志 | 使用 Secret |
| 没有设置 `needs` 就让部署独立运行 | 测试失败仍可能部署 | 用 `needs` 建立质量门禁 |

### 3.12 Action 版本怎么写

```yaml
- uses: actions/checkout@v7
```

含义：

- `actions/checkout` 是 Action 的名称；
- `@v7` 是版本引用；
- 主版本标签方便获取兼容更新，但版本可能随时间变化；
- 安全要求高的仓库建议固定到经过审查的完整 commit SHA：

```yaml
- uses: actions/checkout@<commit-sha>
```

使用第三方 Action 前，应确认：

- 发布者是否可信；
- 版本是否来自官方；
- 是否需要额外权限；
- 是否有固定版本的策略。

---

## 4. 如何设计 CI

### 4.1 把质量检查分层

根据反馈速度，可以把检查分为几层：

| 层次 | 内容 | 目标 |
|---|---|---|
| 快速检查 | 格式、lint、类型检查、编译 | 数秒到数分钟内给出结果 |
| 单元测试 | 核心函数、边界条件、错误路径 | 定位具体问题 |
| 集成测试 | 数据库、消息队列、第三方依赖 | 验证模块协作 |
| 接口测试 | 对外 API 契约、状态码、响应结构 | 验证用户可见行为 |

快速检查放在最前面，能让开发者尽快得到反馈；耗时更长的测试可以并行执行，或放到合并前检查。

### 4.2 CI 不只是一条测试命令

一个可用的 CI 通常还需要：

- **锁定的依赖**：提交锁文件，避免“今天能装、明天装不上”。
- **缓存**：缓存包管理器下载内容和构建缓存，但缓存不能替代测试。
- **统一环境**：固定运行时大版本、编译器和系统依赖，减少“本机能跑”。
- **测试隔离**：每个测试使用独立数据库、临时目录或容器，避免相互污染。
- **失败可诊断**：保存测试日志、报告和失败截图。
- **超时与取消**：清理卡死进程，新提交可取消旧运行，避免占用资源。

### 4.3 构建一次，后续复用

推荐把“构建”和“部署”分开：

- CI 阶段生成构建产物；
- 部署阶段下载同一个产物，而不是重新构建。

这样可以避免“测试的版本”和“上线的版本”不一致。产物可以附带校验和，部署前再次验证完整性。

### 4.4 分支保护

自动化检查需要和仓库规则配合：

- 主分支禁止直接推送；
- 合并请求必须通过 CI；
- 至少有一名 reviewer；
- 禁止绕过失败检查；
- 对关键工作流的修改设置更严格的审批。

Pipeline 本身不能代替代码审查和分支策略。

---

## 5. 如何设计 CD

### 5.1 明确环境与权限

常见的环境划分：

| 环境 | 用途 | 部署条件 |
|---|---|---|
| 开发环境 | 快速验证 | 每次合并自动部署 |
| 预发布环境 | 接近生产配置的验收 | 通过测试后部署，可人工审批 |
| 生产环境 | 最终用户使用 | 受保护分支、审批和审计 |

每个环境应有独立的访问凭证。不要用一个高权限账号同时操作所有环境。

### 5.2 部署的可重复性

可靠的部署应满足：

- 使用固定版本产物，不依赖“部署时临时从源码重建”；
- 部署脚本可重复执行，重复执行不会生成多份实例；
- 损坏或中断后可以重试；
- 新版本失败时能回到上一个已知可用版本；
- 部署过程有日志，能关联到代码版本或提交编号。

### 5.3 健康检查

“进程启动了”不等于“服务可用”。部署后应至少检查：

- 进程仍然存活；
- 端口已经监听；
- HTTP 健康端点返回成功；
- 关键依赖（数据库、缓存、外部服务）可访问。

健康检查应在合理时间内重试，超时则视为部署失败并触发回滚或告警。

### 5.4 并发与锁定

两个部署同时修改同一台机器或同一份文件，很容易引起状态错乱。需要：

- 对生产部署设置并发限制，例如同一时间只允许一个部署；
- 在部署机使用文件锁或进程锁；
- 锁必须覆盖部署全过程，并确保长期运行的应用/隧道进程**不继承**该锁的文件描述符；
- 锁获取失败时立即失败，而不是等待未知时长。

### 5.5 回滚

回滚不是“重新部署一下”这么简单。至少要准备：

- 上一版构建产物的保留策略；
- 回滚命令或自动回滚逻辑；
- 数据库变更的兼容方案；
- 回滚后的健康检查；
- 回滚操作的审计记录。

回滚可以自动触发，也可以保留人工确认。对于破坏性数据库变更，单纯回退程序不一定能恢复数据，因此需要在发布前设计迁移策略。

---

## 6. 密钥、权限与安全

### 6.1 Secret 管理

密码、令牌、SSH 私钥、云服务凭证等必须放入 Secret 存储：

- 不提交到 Git；
- 不写进构建脚本、构建参数或命令行参数；
- 不在日志中输出；
- 不同环境使用不同凭证；
- 定期轮换。

在工作流中通过变量读取，而不是明文拼接。执行敏感命令时，也应避免让密钥出现在进程参数或调试日志中。

### 6.2 最小权限

- 工作流权限从最小集合开始，例如只需要读取代码时，不要授予写权限；
- 部署账号只拥有部署所需的目录和命令权限；
- 如无必要，不对部署账号授予 root 或免密 sudo；
- 第三方 Action 使用经过审查的版本，安全要求高时固定到 commit SHA。

### 6.3 主机与传输安全

通过 SSH 部署时：

- 固定目标主机公钥，不盲目接受首次连接的主机指纹；
- 优先使用专用 SSH key，而不是密码；
- 限制 key 可执行的命令和来源地址；
- 部署完成后检查服务健康；
- 保留连接超时、传输超时和重试上限。

### 6.4 分支与审批

自动部署只应对可信来源开放：

- 仅允许受保护的分支触发生产部署；
- 来自 fork 的 Pull Request 不应获得部署 Secret；
- 生产环境启用环境保护规则和人工审批；
- 部署记录与提交、执行人、时间关联。

---

## 7. 公网访问与 Cloudflare Tunnel

本地或内网服务通常不能直接从互联网访问。如果服务器没有可用的公网 Web 端口，可以使用 Cloudflare Tunnel 让服务器主动向 Cloudflare 建立出站连接，再由 Cloudflare 把公网请求转发到本地服务。

### 7.1 适用场景

- 演示站点、临时验收环境；
- 内网服务需要临时公网访问；
- 不想在云安全组中开放 Web 端口；
- 需要快速获得 HTTPS 入口，而不想先配置证书和反向代理。

### 7.2 安装 cloudflared

以 Linux x86_64 为例，从 Cloudflare 官方发布页获取 `cloudflared`，确认版本并放到可执行路径：

```bash
cloudflared --version
```

安装时应使用官方发布文件，并尽量记录版本和校验和。

### 7.3 启动 Quick Tunnel

假设本地服务监听 `127.0.0.1:8080`：

```bash
cloudflared tunnel --url http://127.0.0.1:8080
```

命令启动后，日志中会出现类似地址：

```text
https://random-name.trycloudflare.com
```

该地址可直接用 HTTPS 访问。

### 7.4 在后台运行

生产或演示环境中，通常需要把 cloudflared 放到后台运行，并保存 PID 和日志：

```bash
nohup cloudflared tunnel --url http://127.0.0.1:8080 \
  --no-autoupdate > cloudflared.log 2>&1 &
echo $! > cloudflared.pid
```

查看运行状态：

```bash
cat cloudflared.pid
tail -f cloudflared.log
curl -I https://random-name.trycloudflare.com
```

### 7.5 TryCloudflare 的使用边界

| 特性 | 说明 |
|---|---|
| 临时地址 | 隧道重启后地址可能变化 |
| 无生产 SLA | 更适合演示、临时测试和内部验收 |
| 公开可访问 | 拿到链接的人都可以访问，必须依赖应用自身认证 |
| 功能限制 | 不适合需要长连接或严格性能保障的场景 |
| 进程依赖 | cloudflared 必须持续运行，主机重启后需处理自动启动 |
| 合规要求 | 面向公众提供服务时需评估网络、备案、隐私和安全要求 |

如果需要稳定域名、访问控制、审计和 TLS 策略，应使用 Cloudflare Named Tunnel（命名隧道）并结合自有域名、Access 策略和进程管理工具。

---

## 8. 完整示例与逐段解释

下面的示例使用占位脚本 `./scripts/test.sh`、`./scripts/build.sh` 和 `./scripts/deploy.sh`。实际使用时替换成项目自己的命令。示例中的 Action 版本只是写法演示，使用前应查阅官方最新稳定版本。

```yaml
# 显示在 Actions 页面的工作流名称
name: CI/CD

# 触发器：一个工作流可以响应多个事件
on:
  # 向 main 分支 push 时触发
  push:
    branches: [main]
  # 目标分支为 main 的 Pull Request 也会触发
  # 部署 Job 的 if 条件会阻止 PR 执行部署
  pull_request:
    branches: [main]
  # 允许在 Actions 页面手动执行
  workflow_dispatch:

# 工作流默认只申请读取代码的权限
permissions:
  contents: read

jobs:
  # ------------------------------------------------------------
  # Job 1：测试
  # ------------------------------------------------------------
  test:
    name: Test
    runs-on: ubuntu-latest
    timeout-minutes: 15
    steps:
      # 第一步：检出仓库代码
      - name: Checkout repository
        uses: actions/checkout@v7

      # 第二步：执行项目自己的测试脚本
      - name: Run tests
        run: ./scripts/test.sh

  # ------------------------------------------------------------
  # Job 2：构建
  # ------------------------------------------------------------
  build:
    name: Build
    # 必须等待 test 成功
    needs: test
    runs-on: ubuntu-latest
    timeout-minutes: 15
    steps:
      - name: Checkout repository
        uses: actions/checkout@v7

      - name: Build application
        run: ./scripts/build.sh

      # 将构建产物保存为 Artifact，供独立的后一个 Job 下载
      - name: Upload build artifact
        uses: actions/upload-artifact@v7
        with:
          name: app-release
          path: dist/
          if-no-files-found: error

  # ------------------------------------------------------------
  # Job 3：部署
  # ------------------------------------------------------------
  deploy:
    name: Deploy production
    # 必须等待 build 成功
    needs: build

    # 直接用表达式判断：只有 main 分支的 push 才部署
    # pull_request 和手动触发在这里都会得到 false
    if: ${{ github.event_name == 'push' && github.ref == 'refs/heads/main' }}

    runs-on: ubuntu-latest
    timeout-minutes: 20

    # 关联受保护的部署环境，可在这里配置审批和环境保护规则
    environment: production

    # 同一组内一次只允许一个部署运行
    concurrency:
      group: production-deploy
      cancel-in-progress: false

    steps:
      # 下载 build Job 上传的同一个产物
      - name: Download build artifact
        uses: actions/download-artifact@v8
        with:
          name: app-release
          path: dist/

      # 通过 env 把 Secret 注入进程环境
      - name: Deploy
        env:
          DEPLOY_HOST: ${{ secrets.DEPLOY_HOST }}
          DEPLOY_USER: ${{ secrets.DEPLOY_USER }}
          DEPLOY_TOKEN: ${{ secrets.DEPLOY_TOKEN }}
        run: ./scripts/deploy.sh

      # 验证部署后服务是否可用
      - name: Health check
        run: ./scripts/healthcheck.sh
```

### 8.1 触发器与部署条件

| 片段 | 含义 |
|---|---|
| `on: push` | 向 main 分支推送时启动工作流 |
| `on: pull_request` | 目标分支为 main 的 PR 启动工作流 |
| `on: workflow_dispatch` | 支持在 Actions 页面点击按钮手动运行 |
| `if: ${{ github.event_name == 'push' && ... }}` | 只有 push 事件才部署；PR 只跑测试和构建 |
| `github.ref == 'refs/heads/main'` | 精确匹配 main 分支 |

注意，`pull_request` 触发的运行默认不能访问仓库 Secret（尤其是来自 fork 的 PR）。因此示例把部署放在同一工作流中，并用 `if` 条件排除 PR；更严格的仓库通常会把生产部署放进独立工作流，并限制只由受保护分支触发。

### 8.2 Job、`needs` 与执行顺序

```text
test
  │ 成功
  ▼
build
  │ 成功且事件为 main 的 push
  ▼
deploy
```

| 字段 | 作用 |
|---|---|
| `test:`、`build:`、`deploy:` | Job id；`needs` 引用的是 id，不是 `name` |
| `needs: test` | 当前 Job 要等 test 完成且成功 |
| `runs-on` | 指定 Runner 环境 |
| `timeout-minutes` | 限制 Job 的最长运行时间 |

一个 Job 失败后，依赖它的 Job 默认不会运行。这是 CI/CD 最重要的门禁机制之一。

### 8.3 Step 的两种写法

| 写法 | 示例 | 适用场景 |
|---|---|---|
| `uses` | `uses: actions/checkout@v7` | 使用现成 Action |
| `run` | `run: ./scripts/test.sh` | 执行 Shell 命令或项目脚本 |

`with` 是 `uses` 的参数，例如上传 Artifact：

```yaml
uses: actions/upload-artifact@v7
with:
  name: app-release
  path: dist/
```

`run` 没有 `with`，命令本身直接写在后面；多行命令使用 `|`：

```yaml
- name: Run multiple commands
  run: |
    ./scripts/test.sh
    ./scripts/check-coverage.sh
```

### 8.4 Artifact：测试过什么，就部署什么

构建 Job 上传：

```yaml
uses: actions/upload-artifact@v7
with:
  name: app-release
  path: dist/
```

部署 Job 下载：

```yaml
uses: actions/download-artifact@v8
with:
  name: app-release
  path: dist/
```

Artifact 名称必须匹配。部署 Job 不应该重新编译源码，否则就无法保证部署的是刚刚通过测试的那个产物。

### 8.5 Secret 与环境变量

```yaml
env:
  DEPLOY_HOST: ${{ secrets.DEPLOY_HOST }}
  DEPLOY_TOKEN: ${{ secrets.DEPLOY_TOKEN }}
```

- `env` 把值注入到该步骤的进程环境；
- `secrets` 来自仓库或 GitHub Environment 的加密配置；
- 不要用 `echo $DEPLOY_TOKEN` 这类命令打印；
- 如果 Secret 为空，先检查它配置在仓库级还是某个 environment 级，以及当前 Job 是否使用了对应的 `environment`。

### 8.6 健康检查与失败语义

部署后的健康检查通常是一个 `run` 步骤：

```yaml
- name: Health check
  run: ./scripts/healthcheck.sh
```

脚本应满足：

- 连接地址是部署后真实可用的地址；
- 有超时和有限次重试；
- 失败时以非零退出码结束。

如果健康检查失败，Job 会失败；后续清理步骤可以配合 `if: ${{ failure() }}` 或 `if: ${{ always() }}` 执行。

### 8.7 示例中没有展开的语法

以下内容在复杂项目中很常见，可以按需添加：

- **`matrix`**：用不同操作系统或运行时版本并行执行同一组步骤；
- **Job 输出**：通过 `outputs` + `needs.<job>.outputs.<name>` 跨 Job 传值；
- **缓存**：使用缓存 Action 加速依赖下载；
- **服务容器**：为测试提供临时数据库等依赖；
- **可复用工作流**：用 `uses: owner/repo/.github/workflows/file.yml@version` 调用公共流程；
- **Environment 审批**：在部署 Job 的环境上设置人工审批和分支限制。

不要为了“写得全”一次引入所有特性。先用清楚的三段式流水线跑通，再按实际痛点增加矩阵、缓存和审批。

---

## 9. 常见问题排查

| 现象 | 常见原因 | 排查方向 |
|---|---|---|
| CI 经常超时 | 依赖下载慢、测试未隔离、缓存失效 | 检查网络、缓存命中率、并行度 |
| 本机能过，CI 失败 | 环境版本、环境变量、文件权限不同 | 固定工具链版本，检查 CI 环境 |
| 测试通过但部署失败 | 部署凭证、目录权限、端口占用 | 查看部署日志和主机状态 |
| 部署后仍运行旧版本 | 产物没有替换，进程未重启 | 核对产物版本和进程启动时间 |
| 重复执行部署后出现多实例 | 部署脚本不幂等、PID 管理错误 | 检查锁、停止旧进程、PID 归属 |
| 部署锁永久占用 | 子进程继承了锁文件描述符 | 启动后台进程时关闭锁 fd |
| 健康检查失败 | 启动慢、依赖未就绪、端口错误 | 增加合理的启动等待与重试 |
| Secret 不存在或为空 | 环境不匹配、变量拼写错误 | 检查 environment 与 secret 作用域 |
| SSH 连接不稳定 | 网络路径、KEX/加密算法、MTU | 固定兼容的 KEX，设置超时和重试 |
| 公网地址失效 | 临时隧道重启 | 重新获取地址，或改用命名隧道 |
| 上传大文件很慢 | 跨地域网络或未压缩 | 压缩产物、减少重复上传、设置超时 |
| 回滚后数据不兼容 | 数据库迁移不可逆 | 采用向前兼容迁移和备份策略 |

排查时优先寻找**第一个导致失败的根因**，不要直接从后面的大段日志猜测。确认失败发生在测试、构建、传输、部署还是健康检查阶段，再进入对应日志。

---

## 10. 上线检查清单

### 10.1 流程

- [ ] 成功测试后才会构建和部署；
- [ ] 只有受保护分支可以触发生产部署；
- [ ] Pull Request 无法读取生产 Secret；
- [ ] 生产环境有审批或环境保护规则；
- [ ] 部署任务支持幂等重试；
- [ ] 同一环境不会并发执行多个部署；
- [ ] 部署后有健康检查；
- [ ] 失败时有日志、告警和回滚方案。

### 10.2 产物

- [ ] 依赖版本被锁定；
- [ ] 构建产物可复现；
- [ ] 测试和上线使用同一产物；
- [ ] 产物有版本号或提交标识；
- [ ] 需要时附带校验和。

### 10.3 安全

- [ ] Secret 不在代码和日志中；
- [ ] 不同环境使用独立凭证；
- [ ] 部署账号遵循最小权限；
- [ ] 第三方 Action 来源可信，版本策略明确；
- [ ] SSH 主机指纹已验证；
- [ ] 公网入口有必要的认证、访问控制和安全策略。

### 10.4 可运维性

- [ ] 部署日志可定位版本和执行人；
- [ ] 服务日志有保留策略；
- [ ] 有明确的启动、停止和重启方式；
- [ ] 主机重启后的恢复方式已经确认；
- [ ] 回滚步骤已经演练；
- [ ] 有资源占用、错误率和响应时间的监控方案。

---

## 11. 名词表

| 名词 | 含义 |
|---|---|
| CI | 持续集成，自动检查和验证代码 |
| CD | 持续交付/持续部署，自动化发布流程 |
| Pipeline | 流水线，按顺序执行一组自动化阶段 |
| Workflow | 工作流，是流水线在特定工具中的实现单位 |
| Job | 工作流中的任务组 |
| Step | Job 中的具体执行步骤 |
| Runner | 执行 Job 的计算环境 |
| Artifact | 构建产物或测试产物 |
| Secret | 加密保存的敏感配置 |
| Smoke Test | 冒烟测试，部署后验证核心功能是否可用 |
| Health Check | 健康检查，确认服务进程和关键依赖可用 |
| Rollback | 回滚到上一个已知可用版本 |
| Idempotent | 幂等，重复执行不会产生额外副作用 |
| Named Tunnel | Cloudflare 命名隧道，适合稳定、长期运行的公网入口 |
