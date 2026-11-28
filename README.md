# LabBorrow · 实验设备借用管理系统

按《实验设备借用管理系统 · 接口文档 v1.0》实现的完整前后端项目。后端使用 Go 标准库 `net/http`，数据落在 SQLite；前端是一个无外部依赖的单页应用，已经通过 `go:embed` 编进同一个 Linux 可执行文件。

- 已实现契约中的全部 **12 个端点**
- 默认演示账号、种子设备、SQLite 数据库开箱即用
- 幂等创建、状态机、时间冲突、动态可用数量、逾期计算、越权拦截均已实现
- 前端覆盖学生申请视角和管理员审批 / 设备维护视角
- 无 Node.js 构建步骤，服务器即前端静态站点

> 演示账号仅用于本地开发。真实部署前请修改密码、设置独立的 `APP_SECRET`，并放在 TLS 反向代理之后。

![登录页](docs/screenshots/login.png)

![设备目录](docs/screenshots/catalog.png)

## 快速开始（WSL2 Ubuntu 24.04）

本项目已经在 `Ubuntu-24.04` + Go 1.27rc2 + CGO 的环境中编译和验证。需要 `gcc`（SQLite 驱动使用 CGO）：

```bash
# 如果还没有编译工具链
sudo apt-get update
sudo apt-get install -y build-essential

cd /mnt/e/code/CICDDEMO

# 编译 Linux 二进制
make build

# 前台运行（默认监听 :8080）
make run
```

浏览器打开：<http://localhost:8080>

也可以直接运行现成构建产物：

```bash
./bin/labborrow
```

构建产物是 **Linux amd64** 二进制。`make build` 会显式设置 `CGO_ENABLED=1`。

### 可选环境变量

```bash
ADDR=:8080                      # HTTP 监听地址
DB_PATH=data/labborrow.db       # SQLite 文件位置
APP_SECRET='separate-secret'    # 可选；不设置时自动生成 data/.token-secret 复用
```

示例：

```bash
ADDR=:8090 DB_PATH=data/dev.db ./bin/labborrow
```

> 应用不会自动读取 `.env` 文件；可以在 shell 中 `export`，或直接像上面一样行内传入。

### 重置为干净种子数据

```bash
# 先停止服务器，再删除数据库文件
rm -f data/labborrow.db data/labborrow.db-wal data/labborrow.db-shm
./bin/labborrow
```

启动时会自动建表并写入账号、设备种子数据（已存在的账号/设备不会被覆盖）。

## 默认登录账号

| 用户名 | 密码 | 角色 | 可用功能 |
|---|---|---|---|
| `stu_a` | `StuA@12345` | `STUDENT` | 查设备、提交申请、查看 / 取消自己的申请 |
| `stu_b` | `StuB@12345` | `STUDENT` | 同上，用于测试越权与双人流程 |
| `admin` | `Admin@12345` | `ADMIN` | 设备管理、全部申请、审批、领取、归还 |

`ADMIN` 隐含 `EQUIPMENT_ADMIN` 权限。默认只有一个管理员账号；按契约，管理员不能审批自己提交的申请，请用学生账号提交再审批。

登录页也内置了三个“点击填入”的演示账号按钮。

## 种子设备

| ID | 名称 | 型号 | 总数 | 状态 |
|---:|---|---|---:|---|
| 1 | 示波器 | DS1102Z-E | 1 | `AVAILABLE` |
| 2 | 万用表 | UT61E | 3 | `AVAILABLE` |
| 3 | 3D 打印机 | Ender-3 | 1 | `MAINTENANCE` |

设备 ID 严格为 1 / 2 / 3，接口测试可以直接按此断言。

## 页面功能

- **设备目录**：关键词搜索、状态筛选、按时间窗查询动态可用数量、借用申请弹窗
- **我的申请**：按状态筛选、查看审批信息与逾期标记、取消 `PENDING` / `APPROVED` 申请
- **审批中心**（管理员）：审批通过 / 驳回、确认领取、确认归还；本人申请不可自审
- **设备管理**（管理员）：新增、编辑设备，维护库存和 `AVAILABLE` / `MAINTENANCE` / `RETIRED`
- 响应式布局：桌面侧栏 / 移动端底部导航
- 所有写操作带服务端校验，前端出错时显示错误码，方便联调

## 接口实现

| 方法 | 路径 | 说明 |
|---|---|---|
| POST | `/api/auth/login` | 登录 |
| GET | `/api/equipments` | 设备列表（支持时段可用量） |
| POST | `/api/equipments` | 新增设备（需幂等键） |
| PATCH | `/api/equipments/{id}` | 修改设备 |
| POST | `/api/borrow-requests` | 提交申请（需幂等键） |
| GET | `/api/borrow-requests/me` | 我的申请 |
| GET | `/api/borrow-requests/{id}` | 申请详情 |
| GET | `/api/borrow-requests` | 全部申请（管理员） |
| POST | `/api/borrow-requests/{id}/cancel` | 取消 |
| POST | `/api/borrow-requests/{id}/review` | 审批 |
| POST | `/api/borrow-requests/{id}/pickup` | 领取 |
| POST | `/api/borrow-requests/{id}/return` | 归还 |

所有接口统一返回：

```json
{
  "code": "OK",
  "message": "success",
  "data": {},
  "traceId": "7f3c1a9e2b6d4f80"
}
```

错误响应的 `data` 为 `null`，HTTP 状态码与错误码遵循契约第 5 章。

## 关键实现说明

- **时间存储与输出**：SQLite 中以 Unix 纳秒 UTC 存储；接口响应统一带 `+08:00` 偏移。入参要求 RFC3339 / ISO-8601 且必须带偏移，不接受纯日期或空格分隔。
- **可用数量**：每次实时计算，不落冗余计数。有效状态为 `PENDING` / `APPROVED` / `BORROWED`，重叠条件严格为 `start < other.end && end > other.start`，所以首尾相接不冲突。
- **幂等**：同用户 + 同 `Idempotency-Key`，请求哈希包含接口路径和规范化后的业务字段；成功后缓存 24 小时的响应数据。重放返回 `200` 与首次数据，请求体不同返回 `409 IDEMPOTENCY_KEY_CONFLICT`。失败请求不缓存。
- **状态机与并发**：写操作在 SQLite 事务内先读后写；数据库连接串配置 `_txlock=immediate`，单进程内连接数固定为 1，避免同一进程内的竞态与 `SQLITE_BUSY`。
- **认证**：密码使用 PBKDF2-HMAC-SHA256（120,000 次迭代，随机盐）存储；Access Token 使用 HS256 签名的无状态 JWT 风格令牌，有效期 2 小时，签名密钥持久化在数据目录。
- **安全边界**：SQL 全部参数化；LIKE 关键字做了通配符转义；统一错误信封，不把堆栈返回给客户端；服务端 panic 会兜底为 `INTERNAL_ERROR`。
- **SQLite**：WAL 模式、外键约束、启动时建表与 `INSERT OR IGNORE` 种子写入；种子密码只对不存在的账号生成，不会覆盖已有数据。
- **前端**：无 CDN、无外部字体、无 Node 依赖；请求自动携带 Bearer Token 和幂等键，401 自动回登录页。

## 项目结构

```text
.
├── cmd/server/main.go              # 启动、配置、优雅停机
├── internal/server/
│   ├── server.go                   # HTTP 路由与 panic/日志中间件
│   ├── api.go                      # 统一信封、错误码、JSON 解析
│   ├── auth.go                     # PBKDF2、JWT 风格令牌、认证
│   ├── db.go                       # SQLite 建表、种子、行扫描、幂等表
│   ├── validation.go               # 字段/时间/分页/枚举校验
│   ├── handlers_auth.go            # 登录
│   ├── handlers_equipment.go       # 设备端点
│   ├── handlers_borrow.go          # 申请、审批、领取、归还端点
│   ├── models.go                   # 对外 DTO、时间与逾期计算
│   └── server_test.go              # Go 集成测试
├── web/                            # 前端 SPA（go:embed）
│   ├── index.html
│   ├── styles.css
│   ├── app.js
│   └── embed.go
├── scripts/
│   └── acceptance.sh               # 76 项 HTTP 契约验收
├── docs/
│   ├── acceptance.http             # 手工联调示例
│   └── screenshots/                # 当前干净种子数据下的页面截图
├── Makefile
├── go.mod
├── go.sum
└── .env.example
```

## 测试

### Go 集成测试

用临时 SQLite 数据库启动真实的 `httptest.Server`，覆盖登录、权限、幂等、时间规则、名额冲突、相邻时间段、取消释放、审批、领取、归还、逾期、排序、分页和设备状态约束。

```bash
cd /mnt/e/code/CICDDEMO
CGO_ENABLED=1 go test ./...
```

当前结果：

```text
ok  labborrow/internal/server
```

也可以用 `make test`。已验证 `go vet ./...` 和 `go test -race ./...` 通过。截图取自干净的种子数据（3 台设备、0 条申请），未附带演示申请数据。

### HTTP 契约验收

先启动服务器，再另开终端：

```bash
cd /mnt/e/code/CICDDEMO
./scripts/acceptance.sh
```

输出当前为 **76 项全部通过**。脚本依赖 `curl` 和 `jq`，会创建一个带时间戳名称的临时验收设备（接口没有删除端点，这是有意为之），然后覆盖登录、设备、申请、幂等、时间校验、维修拦截、权限、取消、名额释放、审批 / 领取 / 归还完整链路。

如果使用其他地址：

```bash
BASE_URL=http://127.0.0.1:8090 ./scripts/acceptance.sh
```

## 构建产物

`bin/labborrow` 是在 WSL2 的 `Ubuntu-24.04` 中编译的 Linux amd64 可执行文件，前端资源已嵌入。可以把它复制到同架构的 Linux 服务器上直接运行（需保持运行时数据目录可写）：

```bash
DB_PATH=/var/lib/labborrow/labborrow.db ADDR=:8080 ./labborrow
```

## 备注

- 本项目按冬令营 v1 契约实现；v2 的候补队列和逾期拦截未包含。
- SQLite 数据库、WAL 文件和自动生成的签名密钥均位于 `data/`，已被 `.gitignore` 忽略。
- 项目没有用户注册、改密或用户管理接口——这些不在 v1 契约中；默认账号用于演示。
- 前端修改后需要重新 `make build`，因为资源在构建时嵌入二进制。
