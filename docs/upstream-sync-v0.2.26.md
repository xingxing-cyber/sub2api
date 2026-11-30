# 同步官方 v0.2.26

同步日期：2026-11-30。本项目原提交 `1af80f9b2`（v0.2.25），合并官方 `v0.2.26` 及随后更新版本号的 `f53641e53`。

## 更新与兼容性

- 接入工具调用、并行工具索引、图片输入、流式收尾和用量采样修复，以及长请求内存优化。
- 接入实际响应模型展示开关（默认关闭）、Codex 图片模型声明、Kimi K3.1 Pro、上游错误统计和代理信息展示。
- 保留官方网络不可达短冷却和代理鉴权失败较长冷却；Grok 和启用 `never_temp_unschedulable` 的账号仍豁免这条临时禁用路径。
- 三处文本冲突涉及服务注入、网络故障冷却和账号列表测试。按合并后的依赖重新运行 Wire，保留监控检测服务、退出清理及官方新增 Ops 依赖；前端采用官方已更新的样式断言。
- 不与官方本轮改动重叠的定制文件均未改变。监控 V3、降智检测、实时指标、Grok 重试和支付定制保留。

相对 v0.2.25，没有新增或修改数据库迁移文件、Ent schema 或生成的数据库结构。响应模型开关使用现有渠道配置字段。

需要在部署后验收的行为变化：

1. Chat 转 Responses 因长度截断时以 `response.incomplete` 收尾。
2. Antigravity 全池配额耗尽返回 503/502，原来针对 429 响应体的透传规则不再适用于此场景。
3. 原生 Anthropic 流中断时，`message_start` 已上报的输出 Token 计入用量与计费。
4. Kimi `k3.1-pro` 裸模型名由零价格改用官方参考价。实际费用还取决于部署中的价格与渠道配置。

## 验证

- 前端全量 397 个测试文件、3,326 项测试通过。
- 变更文件 ESLint、Vue TypeScript 检查和 Vite 生产构建通过。
- Go `-tags unit`：配置、协议转换、Antigravity/OpenAI/请求模型/用量基础包、repository、handler、server/middleware/routes、payment、migrations、cmd/server 全部通过。
- 为冲突处补充 4 个回归场景，覆盖 Grok 与“永不临时禁用”账号在网络不可达和代理鉴权失败时保持可调度、不写数据库或本地冷却，同时返回 failover 错误；连同官方正常账号冷却回归通过。
- 包含前端资源的 Linux/amd64 与 Windows/amd64 程序构建通过；Linux 产物核验为 x86-64 ELF，Windows 验证程序显示 `0.2.26 / upstream-v0.2.26-validation`。
- 后端 service 整包测试通过，耗时约 322 秒；新增冷却豁免回归另外执行通过。
- 尝试运行新增回归的 `-race` 检查，但当前 Windows 环境缺少 CGO 所需的 `gcc`，竞态检测未完成。

日志、缓存和验证程序保存在本地 `.cache/`，不提交。未连接生产数据库、执行真实模型或支付请求，也未在本机构建 Docker 镜像。

## 部署

本轮仅同步代码。服务器需要另外拉取并构建镜像、保留原运行镜像、完成备份后再切换应用容器。继续使用现有 PostgreSQL、Redis、配置和数据卷。

已知源码目录 `/root/xingxing-sub2api`，实际部署配置目录 `/root/hakimi-sub2api/deploy`，Compose 项目名 `deploy`，镜像 `xingxing-sub2api:local`。部署前应核对实际运行版本；若尚未部署 v0.2.23，则累计更新中仍包含此前的数据库迁移。不要使用 `docker compose down -v`，也不要直接用默认官方镜像替换二开镜像。
