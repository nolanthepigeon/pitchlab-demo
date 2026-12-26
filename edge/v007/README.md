# 稳茵 V007 · Cloudflare 线上源码

本包对应 Pages 生产版本 `cd0086b0`，Worker 版本 `edf46b10-fa0f-4c7e-ae3d-5586f560d190`。

- `pages/site/` 包含线上前端 HTML、JavaScript、样式、队徽、字体、视频和 Pages 入口 `_worker.js`。Pages 配置见 `pages/wrangler.jsonc`。
- `src/` 包含 Worker 后端，入口为 `src/main.py`。包括 Durable Object、数据库逻辑、定时同步、M0 模型、账号、会员和虚拟账本等。配置见根目录的 `wrangler.jsonc`。
- `ui_src/`、`api_src/`、`sync_src/` 和根目录 Python 文件保留本版的模块源码及组装逻辑。线上实际运行文件以 `pages/site/` 和 `src/` 为准。无需从历史版本还原这两个目录。
- `python_modules/` 和依赖锁文件对应 Worker 运行依赖。Node 依赖清单对应本版的 Wrangler 工具。

仅含当前版本，保留线上已有的测试模式逻辑。迁移到其他环境时需自行配置 Cloudflare 资源、服务绑定和密钥，并单独初始化或迁移数据库。本包不含账号数据、私有密钥、历史发布包或回测数据集。
