# 渠道状态与鹈鹕测试（本地开发）

## 本地查看

当前工作分支是 `feat/channel-pelican-local`。本次改动不推送仓库，不更新服务器。

在 `frontend` 中执行 `node node_modules/vite/bin/vite.js --host 127.0.0.1 --port 3000`，访问
`http://127.0.0.1:3000/channel-preview.html`。这是独立的开发入口，复用真实卡片、图标、作品弹窗，
所有指标和作品为明确标注的示例。切换顶部状态可查看成功、失败保留上一张、等待和无账号的表现。
该入口不修改正常应用的登录鉴权，也不作为生产构建入口。

## 功能

- 沿用平台分组、时间筛选、原 OpenAI 图标、圆角卡片与历史状态条。
- 新增输出速度：有效流式文本请求的 output_tokens / (duration_ms - first_token_ms)，
  排除少于 20 个输出 Token、缺失首 Token 和非正输出耗时的样本；仍遵守原监控的大上下文样本过滤。
  以 5 tok/s 上界分桶后取中位数。复用现有分钟聚合、固定窗口与保留规则，不在页面请求时扫描原始用量。
  老聚合没有速度样本时显示横线；新聚合逐步补齐，不触发全库历史回填。
- 分组级原糖果检测改成每小时一次的 gpt-6.2-sol 鹈鹕 SVG 测试。
- 从分组内当时可调度且支持该模型的 OpenAI 账号随机排列；同轮同账号最多一次；首个技术成功结束。
- 单次最多 90 秒，每组最多 12 分钟，最多 4 组并发。忙碌/失效候选被跳过，预算耗尽或跳过账号标记为未完成，
  只有所有候选都实际失败才标记失败。无候选为无可用测试账号。
- 用户端只展示生成状态、作品、模型、时间、耗时；不展示请求量、尝试次数和账号信息。
- 失败与上一次成功作品分开显示；作品和最近 24 轮历史在弹窗查看，超过两小时无新结果显示过期。
- SVG 经过后端 XML 元素/属性白名单和大小限制；前端再次消毒后作为独立图片显示，不向主页面插入模型 HTML。
  只判断请求和文档结构是否有效，不作美观评分或“未降智”的承诺。
- 用户仅能获取有权访问且在监控配置内的分组作品；读取不触发新检测。

管理员账号页原有显式开启的逐账号诊断保留，它与本次替换的分组级糖果检测独立，不改变开关或周期。
内部探测沿用网关的账号转发和并发限制，不向用户钱包记账；上游仍可能产生调用费用。

## 数据与回退

新迁移 `257_xingxing_pelican.sql` 新建 `xingxing_pelican_rounds`；
`258_xingxing_output_speed.sql` 扩展既有聚合直方图的 metric 约束，允许 output_tps。
旧糖果检测表和历史数据保留。没有修改余额、订单、账号或分组业务表结构。

代码基线保存在本地 `backup/before-pelican-local-20261201` 分支。新功能稳定检查后保存为本地提交，
可在工作区没有未保存改动时切回该备份分支；不要使用 `git reset --hard` 清理用户自己的改动。
完整运行需要独立测试数据库和 Redis，以及用户自行配置的测试上游。不能连接生产数据库做调试。

本机独立 PostgreSQL 测试目录 `.cache/pelican-pgdata`，监听 `127.0.0.1:55438`，不修改原 5432 服务。
测试结束可使用 PostgreSQL 的 pg_ctl 对此确切目录执行 stop。数据库文件、日志与构建产物均在忽略的 `.cache`。

本机也准备了完整应用的测试实例：前端 `http://127.0.0.1:3000/`，后端 `127.0.0.1:8080`，
数据库 `sub2api_pelican_local`。仅供本地开发的内存 Redis 替身监听 `127.0.0.1:56379`，
并非生产 Redis，也不用于性能验证，进程退出后缓存丢失。
本地管理员账号信息保存在 `.cache/pelican-local-credentials.json`，只用于此空测试库。
重启后端脚本为 `.cache/start-pelican-backend.ps1`；重新启动测试数据库使用
`D:\develop\postgresql\bin\pg_ctl.exe -D D:\sub2api-new\xingxing-sub2api\.cache\pelican-pgdata -l D:\sub2api-new\xingxing-sub2api\.cache\pelican-postgres.log -o "-h 127.0.0.1 -p 55438" start`。
内存 Redis 替身为 `.cache/bin/pelican-local-redis.exe`。真实上游凭据尚未配置，不会执行真实模型请求。

## 验证

后端 `internal/pelican` 单元测试覆盖随机候选去重、失败切换、成功即止、超时边界及 SVG 安全。
真实 PostgreSQL 测试用 `PELICAN_TEST_DSN` 指向可丢弃数据库后运行
`go test -tags integration ./internal/service ./internal/repository -run '^TestPelicanPostgres'`，
覆盖每小时唯一约束、分组权限隔离、失败保留上一张、历史上限和输出速度的真实聚合 SQL。
前端测试覆盖作品弹窗、失败保留、安全渲染与动画。
本地预览并不能验证真实上游是否支持该模型；需要另行配置测试上游后做端到端验收。
