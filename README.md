# PitchLab (稳茵量化沙盘)

PitchLab 是一套基于 Go、SQLite 与原生 ES Modules 构建的足球赛事数据分析与虚拟仓位模拟沙盘 Web 应用。项目提供赛事日历浏览、多玩法概率矩阵可视化、虚拟资金账本、过关组合计算器以及独立管理后台。

## 功能概览

- **赛事分析终端**：支持按日期与联赛筛选赛事，查看赔率变化、多维度概率分布、对位攻防图表与历史赛果复盘。
- **过关组合计算器**：支持胜平负、让球胜平负、比分、总进球与半全场五类玩法的单关/多串组合演算，内置模拟投入与理论回款测算。
- **虚拟资金账本**：根据用户建档时的风控偏好与目标周期跟踪虚拟账户净值、收益率、最大回撤及已结算记录。
- **多端样式支持**：内置桌面分析台与移动端竖屏样式适配（`dist/v007/`、`dist/teams/`）。
- **管理后台**：通过 `/#admin` 入口访问，支持系统文案配置、套餐管理、用户查询与运营数据统计。

## 技术栈

- **后端**：Go 1.24+（标准库 `net/http` + `modernc.org/sqlite` 纯 Go SQLite，无 CGO 依赖）
- **前端**：原生 HTML5 / CSS3 / ES Modules（`esbuild` 用于生产构建压缩）
- **部署**：单二进制文件（内嵌静态资源）+ Caddy 反向代理模板

## 目录结构

```text
├── cmd/server/          # HTTP 服务主入口
├── internal/
│   ├── api/             # REST API 路由、鉴权、请求信封与 OWASP CRS 安全规则库（waf_corpus/）
│   ├── auth/            # JWT 会话签名、限流器与 Wycheproof HMAC/HKDF 向量集
│   ├── config/          # YAML 与环境变量配置加载
│   ├── db/              # SQLite 初始化、事务围栏迁移与默认种子数据
│   ├── defense/         # 运行期完整性校验、执行纪元与密码学向量验证集
│   ├── providers/       # 外部短信、支付、LLM 与赛事接口适配层
│   ├── quant/           # 概率去水、泊松矩阵与组合展开计算引擎
│   ├── service/         # 核心业务逻辑、账本结算、行级状态机与定时调度
│   ├── strictcodec/     # 规范化 JSON 编解码与 JSON-Schema 一致性测试集
│   └── web/             # 生产构建静态资源嵌入与构建读回校验
├── contracts/           # 离线契约与跨模块不变式清单
├── dist/                # 前端页面、样式、模块化脚本与队徽资源
├── edge/v007/           # 边缘部署与兼容层配置
├── deploy/              # Caddyfile、配置模板与一键安装脚本
├── scripts/             # 跨平台构建与打包脚本
└── tools/               # 前端构建、CI 编排与自动化回归脚本
```

## 快速开始

### 1. 环境准备

- Go 1.24 或更高版本
- Python 3.11+（用于离线一致性与回归校验脚本）
- Node.js 20+（仅构建生产前端包时需要）

### 2. 本地启动

```bash
# 复制示例配置并按需调整
cp deploy/config.example.yaml config.yaml

# 设置管理员密码（12~72 字节）后直接运行
ADMIN_PASSWORD="ChangeMe_LocalDev2026!" go run ./cmd/server --config config.yaml --static-dir dist
```

启动后访问：

- 用户端：`http://127.0.0.1:8080/`
- 管理后台：`http://127.0.0.1:8080/#admin`

### 3. 测试与生产构建

```bash
# 运行全部一致性校验与分片后端测试
python tools/ci/run-affected-contracts.py

# 或直接运行 Go 单元测试
go test ./...

# 构建生产前端与 Windows / Linux 二进制包
pwsh ./scripts/build.ps1
# 或在 Linux / macOS 下
bash ./scripts/build.sh
```

AI 编程助手与维护者在修改代码前，请先完整阅读 [AGENTS.md](AGENTS.md) 中的工程约束与回归核查清单。

## 常用配置项

支持通过 `config.yaml` 或环境变量覆盖（详见 [deploy/config.example.yaml](deploy/config.example.yaml) 与 [deploy/.env.example](deploy/.env.example)）：

| 环境变量 | 说明 | 默认值 |
|---|---|---|
| `ADDR` | HTTP 监听地址 | `:8080` |
| `DB_PATH` | SQLite 数据库文件路径 | `pitchlab.db` |
| `BASE_URL` | 对外访问根地址（生产环境需使用 HTTPS） | `http://127.0.0.1:8080` |
| `ADMIN_PASSWORD` | 管理后台初始密码（必填，12~72 字节） | 无 |
| `COOKIE_SECURE` | 是否仅在 HTTPS 下发送会话 Cookie | `false` |

## 免责声明

本项目仅用于体育赛事公开数据可视化、统计模型教学研究与纯虚拟资金仓位模拟演练，不连接任何实盘购彩、资金结算或代购通道，不构成任何投注建议或收益承诺。使用者须严格遵守所在地法律法规，严禁将本项目用于任何形式的非法博彩活动。
