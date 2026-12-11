# 渠道状态与鹈鹕检测：本地验收记录

验收日期：2026-12-02（北京时间）。功能基线：本地 `feat/channel-pelican-local` 分支 `f0c3c3bd8`，另补充本次验收测试。

本次未操作生产服务器，未推送 GitHub，未主动触发真实上游付费检测。数据库测试使用本地 PostgreSQL 55438 端口下的临时 schema，完成后清理；未改用户配置的账号、密钥或自动检测策略。

## 验收结果

| 项目 | 结果与证据 |
| --- | --- |
| 普通用户不能立即测试 | 前端普通用户无按钮；已用真实 JWT 签发、管理员认证中间件及注册路由验证：未登录 401、普通用户 403；管理员通过认证进入参数校验。未调用付费探测。 |
| 只能读取获授权分组作品 | 服务层真实 PostgreSQL 测试验证允许的组可读，未授权组、空权限集合及不支持的模型被拒绝。 |
| 设置持久化 | 全局开关、模型、间隔、分组覆盖保存后，关闭连接，由独立新进程建立新连接读取，数值一致。此项验证进程重建后的持久化，不等于在生产执行过整机或容器重启。 |
| 设置生效 | 全局停用优先于分组启用；未勾选模型不再启动新的自动轮次；排队任务领取前重新读取配置。手动测试不受自动开关限制。 |
| 自动间隔和去重 | 真实数据库验证按开始时间滚动计时、不同模型分别计时、并发领取只有一方成功、手动任务复用和冷却、四小时间隔。 |
| 断流及超时 | 流响应必须收到成功完成事件；仅收到增量、DONE、失败或 incomplete 均拒绝。取消后即使返回完整 HTML 也不发布，不继续下一账号。 |
| 历史保留 | 每个分组、每个模型成功失败合计最近 5 轮；清理不影响另一个模型。失败时仅可回看保留范围内最近的成功作品。 |
| 作品隔离 | 前端测试检查 sandbox iframe 无同源权限；内联动画保留，外部资源受 CSP 限制。 |
| 页面与类型 | 4 个相关前端测试文件、28 项测试通过；vue-tsc 类型检查通过。 |
| 速度统计 | 临时数据库实测：有效流式请求计入输出速度分桶，非流式请求不计入。 |
| 构建与本地服务 | Vite 生产构建及包含前端资源的 Linux amd64 后端编译通过；本地前端首页与后端健康检查均返回 HTTP 200。未在本机实际构建 Docker 镜像。 |

## 超时边界

单账号上下文超时为 8 分钟，每组每模型轮次预算为 12 分钟。底层网关沿用断开后收集上游计费信息的机制，默认还可读取最多 180 秒。因此这里不是“480 秒立即切断网络”的硬保证；超时后的内容不会作为成功作品发布，但后台收尾可能延迟。流式也不能保证消除上游 524。

本次没有修改网关的全局计费收尾行为。若以后要求检测必须严格在 8 分钟释放网络连接，需要专门调整内部检测的收尾策略并验证。

## 本次补充的验证

- 增加注册路由的 JWT 权限测试。
- 增加取消后收到完整作品仍不得发布的回归测试。
- 增加独立进程读取持久化配置的测试。
- 修正停用测试的输入，让 OpenAI 平台和分组本身满足条件，确保确实由停用或取消勾选模型阻止探测。
- 仓库原有 integration TestMain 在没有 Docker 时会整包跳过。新增显式、限定测试名的独立 PostgreSQL 入口后，配置与速度 SQL 测试已实际执行通过；不能把之前的跳过当成通过。

复现后端验证（PowerShell，在 backend 目录执行；需先启动隔离 PostgreSQL）：

```powershell
go test ./internal/pelican
go test -tags unit ./internal/service ./internal/handler ./internal/server/routes -run 'Pelican' -count=1
$env:PELICAN_TEST_DSN='postgres://pelican_local@127.0.0.1:55438/postgres?sslmode=disable'
go test -tags integration ./internal/service -run '^TestPelicanPostgres' -count=1 -v
$env:PELICAN_TEST_STANDALONE='1'
go test -tags integration ./internal/repository -run '^TestPelicanPostgres' -count=1 -v
Remove-Item Env:PELICAN_TEST_STANDALONE
Remove-Item Env:PELICAN_TEST_DSN
```

## 后续生产更新与回退顺序

以下为准备顺序，未在服务器执行。部署前应重新读取服务器实际容器、镜像与 Compose 配置，不能假设仍与历史一致。

1. 用户确认本地效果后，再提交并推送选定版本。服务器拉取该版本，先构建带唯一版本标签的新镜像，当前服务继续运行。
2. 记录当前运行镜像 ID、Compose 文件、项目名、环境文件、应用数据挂载及 PostgreSQL 实际数据目录。历史部署项目名是 `deploy`，Compose 位于 `/root/hakimi-sub2api/deploy/docker-compose.yml`，源码位于 `/root/xingxing-sub2api`；执行前必须复核。
3. 验证新旧镜像都能以 `--network none` 运行 `--version`。这台服务器曾发生旧镜像层丢失，不能只打一个 rollback 标签就认为可回退。
4. 维护窗口停止应用 `sub2api`，保留 PostgreSQL 和 Redis 运行。导出数据库、校验备份可读，并保存应用数据、环境文件和部署配置。环境文件包含需要保留的加密或签名密钥，应限制访问权限。
5. 仅替换应用镜像，沿用原 Compose 项目、数据库及数据卷。程序会应用迁移 257–261：新增鹈鹕历史表、扩展速度分桶约束、增加模型/HTML/题目版本与自动策略字段。不能删除或重写已执行的迁移。
6. 检查程序版本、迁移日志、健康状态、普通用户权限和管理员设置后，再恢复外部访问。未配置鹈鹕策略时默认双模型每小时一次；启用 V2/OpenAI 的分组可能很快开始真实探测并产生上游费用，应先安排好首次启用策略。
7. 发现问题先停止新应用。若采用恢复数据库的完整回退，须配套恢复同一时点的应用数据、配置和已验证旧镜像，再启动。恢复会丢弃备份之后的写入，因此验证期间应保持维护窗口。仅切回旧镜像、保留新数据库结构的兼容性尚未在生产验证，不能直接保证。

不要使用 `docker compose down -v`、清空卷、盲目清理旧镜像或重置仓库来完成此次更新。

## 官方 v0.2.27 合并复验（2026-12-02）

将官方稳定标签 `v0.2.27` 合并到 `feat/channel-pelican-local`，保留转盘、鹈鹕检测、每组自动策略、最近五轮历史及平台分类。唯一文本冲突位于 `UpstreamFailoverError`：同时保留自定义的 Grok 临时错误免停调标记和官方新增的输出前连接重置标记。官方这次更新没有增加数据库迁移，本分支原有迁移保持不变。

复验通过：

- 8 个前端测试文件、49 项测试，包括鹈鹕界面、监控设置、平台分类、账号停调阈值及分组模型配置。
- 前端 TypeScript 类型检查及 Vite 生产构建。
- 后端 service、handler、routes、repository 的相关测试，覆盖 Pelican、Grok、ConnectionReset、RetryAfter、CodexModels、OpenAIWS、OutputSpeed 与 Wheel 等测试名匹配项；并非整个后端测试套件。
- 独立 PostgreSQL 的历史、权限、轮次去重、配置跨进程持久化及输出速度聚合测试。
- Linux amd64 后端编译，包含最新前端资源。

本机并行编译曾因内存不足中止；降低 Go 并发后重跑通过。依赖 `golang.org/x/image` 使用官方要求的 v0.45.0；默认下载源超时后通过项目已有镜像源下载，未降级依赖。未在本机重新构建 Docker 镜像，也未修改或重启服务器。

## 官方 v0.2.28 合并复验（2026-12-11）

合并官方稳定标签 `v0.2.28`（`aa5d53fe8`），以 `e857d5989` 为自定义功能基线。保留转盘、支付主动补单、Grok 临时错误免停调、鹈鹕按组配置及最近五轮历史、主站 CSP 下的动画播放和列表静态预览。

四处冲突分别位于网关 failover 元数据、支付到账状态更新、支付生命周期及其测试。网关同时保留官方 `UpstreamRetryAfter` 与自定义 `SkipAccountTempUnschedule`；支付使用官方过期订单回调恢复逻辑和查单失败宽限期，同时保留现有可恢复订单主动查单范围及支付提供方能力判断。

验证记录：

- 前端 12 个文件、207 项相关测试通过，覆盖转盘、鹈鹕设置与权限展示、静态预览、平台筛选、分组配置及账号编辑。
- TypeScript 检查和 Vite 生产构建通过；构建仍有既有的大资源块、Browserslist 提示。
- 后端 service、handler、routes、repository 中 Pelican、Grok、重试、Codex、WebSocket、OutputSpeed、Wheel、Payment、Reconcile、Composite、Ollama 等匹配测试通过；另行通过 apicompat、config、payment/provider 测试。未声称执行全部后端套件。
- 真实隔离 PostgreSQL 的三项鹈鹕测试通过：历史权限及保留、配置跨进程持久化、输出速度聚合。
- 新增迁移 `243_ollama_cloud_channel_monitor_provider.sql` 在临时事务内执行两次成功，既有 provider 行保留，新增 Ollama Cloud 行可写入，测试事务已回滚；未修改既有迁移。
- Chrome 下复验主站 nonce CSP：动画及暂停/继续正常，主站内容、存储、网络隔离保留；12 张列表预览均无运行中的 JS、CSS、SVG 动画，前后截图一致。
- 国际化键检查 3 项通过；Linux amd64 后端编译通过，包含本次 Vite 构建的前端资源。未在本机执行 Docker 镜像构建。

服务器核实仍运行 `0.2.27 / fc4a43c72`，项目 `deploy`，三个 Compose 文件为原始配置、wheel 和 pelican 覆盖。磁盘约剩余 26GB。本次本地验证未连接生产数据库或触发实际上游探测。部署需先构建唯一标签镜像，再重新备份当前生产数据，沿用现有 Compose 和数据卷切换；12 月 3 日备份不能代替本次部署前的新备份。
