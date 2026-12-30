# EasySession 4 架构

每次操作启动一个独立的签名 Go 进程，主窗口和菜单栏共享 SwiftUI Store。进程通过标准输入输出交换 [JSON 消息](docs/contract.md)。本机目录是唯一持久状态，不要求后台服务。工作台刷新时读取元数据，打开预览才解析选中转录。

```mermaid
flowchart TD
  UI[macos · SwiftUI + AppKit] --> CLI[cmd/easysession]
  CLI --> transport
  transport --> migration
  transport --> catalog
  migration --> catalog
  migration --> checkpoint
  checkpoint --> core
  migration --> recap
  catalog --> recap
  migration --> adapters
  catalog --> adapters
  recap --> adapters
  adapters --> desktop
  migration --> desktop
  adapters --> store
  migration --> store
  catalog --> store
  recap --> store
  store --> core
  desktop --> core
```

|目录|维护范围|
|---|---|
|macos|导航、审核时间线、事件选择、菜单栏、项目确认和精确深链|
|cmd/easysession、internal/transport|启动、请求分发、进度、可展示错误。请求失败不回传厂商原始日志|
|internal/core|环境、事件、消息、计划、兼容 JSON 字段、脱敏和指纹|
|internal/adapters|工具注册、只读发现、各来源解析器、目标编码和可信启动命令|
|internal/catalog|聚合来源、同一工具内按 ID 去重、用户标记与摘要搜索|
|internal/migration|投影、配对、标题、重复请求、写入和回读、恢复与撤回|
|internal/desktop|Codex app-server 的 JSON-RPC、通知、项目匹配、导入和核验|
|internal/store|SQLite、目录锁、原子文件写入、收据和本地整理状态|
|internal/recap|按用户输入聚合、确定性预览、显式选择的摘要服务和缓存|

## 能力边界

|入口|来源|目标|验证方式|
|---|---|---|---|
|Codex Desktop|本地转录|内置 app-server 的 SESSIONS 导入角色消息，事件为 Markdown 引用|新进程查询项目、核对角色和正文，自动打开 ID 后人工核对项目树|
|Codex CLI|本地转录和压缩归档|独立线程，受限历史读取可转函数记录|回读消息及调用结果。桌面历史展示另行验证|
|Claude Code|项目 JSONL|兼容项目转录，部分 Read 调用和结果配对|回读 JSONL，在原工作目录使用已认证入口恢复|
|Antigravity App|可见的本地日志|只读|与 CLI 独立，不写厂商数据库|
|agy|CLI 日志|JSON 首包和新目标会话|同目录、创建时间及首条文档唯一匹配后绑定新 ID|

新目标标题从来源元数据生成，独立于短标题、目标目录和时间。只有已识别的 Codex 来源才细分 App 和 CLI。清理控制字符和敏感值后，空标题回退到首个可见用户输入或来源 ID。显示上限为 256 个 Unicode 码点。老收据不因改名而重新写入历史。Claude 和 agy 仅记录建议标题。

## 验证与故障恢复

- 保留 sessionrelay/1 消息语义和 sessionrelay.events/2 事件格式。按目标使用估算字节预算，先保留系统、工具、输出空间。最新一轮过大时整轮引用，可从最近索引逐页读取。事件面板最多显示最近 300 个事件，每次可选择 40 个。选择从属消息被排除时拒绝写入。
- 同轮、唯一配对、顺序正确且文件引用和数值结果符合白名单的读取事件，才可能结构化映射。其他按能力引用或排除。引用不执行，不携带权限、隐藏推理、签名或 Skill 内容。新目标自行维护其签名。工作树不会复制。
- create 复核源版本并获取操作锁，写入前建立收据。已提交但状态不明时先核验原收据，禁止自动再建。Codex 项目通过系统打开目录，等待用户确认信任，再查询登记状态。已删除的项目 ID 不能自动替换为残留的旧候选。
- 桌面成员关系、窗口可见性和模型可续做分别验证。只对本应用创建的目标副本执行原生归档，撤回前核对路径与内容哈希。已变化的目标保留现场。管理标记按版本写入原 collection.sqlite3。
- 可选摘要仅在用户确认文本后发送，使用独立临时工作目录、受限 CLI 和版本化缓存。离线测试不需要账户。
