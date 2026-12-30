# EasySession 4 后端边界

SwiftUI → cmd/easysession → transport → migration → adapters、desktop、catalog、recap、store → core。每个进程处理一个任务，源记录只读。保留 3.x 一次请求协议，避免长期守护进程持有会话内容。由 store 管理收据和版本冲突，各适配器不再各自定义存储。

标准输入为一个 UTF-8 JSON 对象。标准输出为零或多行 {"progress":"阶段"} 和唯一一行最终 JSON。失败返回 {"error":"原因"}，不在标准错误打印对话。job 是可选 UUID，取消文件为 cancel-<job>。

|op|输入|最终值|
|---|---|---|
|library / list / logs|无|工作台对象 / 会话数组 / 收据数组|
|listPreview|row 含 src、path、previewVersion|turns、lastInput，无法确认时返回空对象|
|history|row 含 src、path、id。展开时加 historyVersion、start、end|概览返回 historyVersion 和 timeline，展开返回单轮详情|
|preview|row 含 src、path、cwd、id|plans、sourceHash、items、timeline、packet、state、counts、warnings、version、cache、local、payload|
|window|row、version、sourceHash、target、exclude|重算保留范围的窗口和证据|
|checkpointRecap|同 window，加 confirm=true、完全相同的 evidence、summaryEngine 与匹配的 confirmedEngine|所选工具独立摘要 draft，需要用户核对后再创建工作会话|
|create|row、version、sourceHash、target、exclude、events、desktopImport、超预算时的 draft|按操作指纹去重的收据|
|organize|row、action、confirm|更新行或 ok|
|recap|row、engine、payload 等|带版本的缓存|
|sourcePreview|row、launcher、launch、confirm|command 或 script|
|launchPreview / terminal|key、launcher、tested、preview|启动预览或脚本路径|
|link / undo / verifyDesk / workspace / retrySource|key|收据或可重试来源|
|sample|无|合成行|

事件沿用 sessionrelay.events/2。items 为 [角色,文本] 对的数组，exclude 引用投影下标，events 引用源事件序号。version 是十进制纳秒时间字符串。收据字段可增加，读取旧对象后原样保留未知字段。Swift 保留自动打开深链与用户确认，后端只验证原生服务端成员关系。

列表按可见行读取。library 的 previewVersion 由修改时间（纳秒）和文件大小组成，读取前后均须匹配。刷新时版本变化会使内存缓存失效。预览只统计本地转录可辨认的用户输入，同一消息的多个文本块合为一轮。Codex 优先使用 user_message 事件，缺失时读取非 retained 的用户消息。Claude 忽略工具结果、旁支和压缩摘要。Antigravity 提取 USER_INPUT 中的请求。仅有附件时 lastInput 可为空。列表和完整输入弹窗均沿用本地脱敏，预览内容不写入收据或磁盘缓存。
## 4.1 本地检查点

- manifest.json 指向 checkpoint.json、recent/index.json 以及从零开始的 active 和 history 页。active 是选定窗口的历史文字，history 保存用户保留的可见记录。工具入参与返回值仅作历史数据，默认不带入新请求。非文本附件仅记录引用。未关联观察、系统提示、敏感字段与不可移植状态不在保真范围。
- start.json 最多 4096 字节。极短材料可内联。indexed_only 和 state_partial 标识未内联的部分。目标只按需读取特定字段或单页。history 和 active 按 manifest 中的 pattern 与 count 寻址。大字段以 first、pattern、parts、sha256 和 bytes 引用，按 1 到 parts 拼接 text。索引、消息和 payload 文件均不超过 8192 字节。receipt.json 和旧 events.json 属管理数据，不供模型加载。
- window 的 summaryOptions=true 仅在本机检查入口并返回有界摘录。非 REVIEW 时由 includeSummary=true 选择补充说明，原窗口不变。跨工具摘要和可选摘要必须逐次确认引擎。Antigravity App 使用 agy 生成摘要，不代表已在桌面端发送。
- NONE 无标记，PORTABLE 有明文和可核对边界，OPAQUE_ONLY 仅有不可移植状态，AMBIGUOUS 标记或分支不确定，INCOMPLETE 表示有缺口。Claude 的摘要需要同一会话和父标记。当前 agy 日志没有验证过的覆盖范围，CHECKPOINT 只作参考。没有解密、签名转移或原始历史注入。
- REUSE 取最后可信摘要和闭合尾部。其余情况优先 FULL。迁移时给 Codex、Claude 和 Antigravity 的历史预算分别为 128、32 和 24 KiB，另为系统、工具和输出预留 4、4、8 KiB。数值为产品预算，不代表模型实际容量。超预算为 REVIEW，仅以人工说明或单独确认的模型摘要和最近轮次继续。用户排除消息后停用所附源摘要并重新规划。
- covered_through.source_line 是前缀分界，不表示模型看过该前缀。coverage 记录摘录所在行和未检查区间。每次最多首条与最后七条可用消息，每条最多 420 个字符。人工编辑后不继承模型检查范围。源摘要只记录摘要本身的证据。用户实际需审阅首包和交接范围。
- 工具页以序号和源行定位。exchange 同轮内按唯一 ID、父级和先后顺序闭合，parallel_group 表示同一源记录中的调用。arguments_ref 和 result_ref 指向相应页。历史不重放。原生读取映射仍受原有白名单约束。
- 原 context.txt 收据仍支持关联和撤回。新包仅通过 start.json 与新 agy 会话首条输入匹配。摘要 ACP 使用独立工作目录和新会话，拒绝客户端工具授权，收到工具事件则停止。服务端仍可能保留记录。目标后续压缩和签名由工具自身管理。
### Antigravity → Codex Desktop 原生历史试验

「历史事件」的识别数包括仅本机可见的记录，可迁入数按全部事件和保留消息计算，含可手选的文字引用。已选数是当前实际勾选项。默认勾选全部可转换的原生轨迹或结构化读取，可取消或恢复推荐。每页显示 60 项，翻页不影响选择。手动排除继续生效。FULL 且未选择原生轨迹时沿用 externalAgentConfig/import。既有副本不变，更改事件选择后重新导入。

在随桌面端提供的 codex-cli 0.180.0-alpha.5.1 上，外部导入将 Claude 工具块转为 agentMessage。原生路径改用 thread/start 创建空白 paginated 线程，保留服务端生成的元数据。写入前检查目录、线程 ID、文件类型和空白状态。只追加新轮次与已闭合的历史记录，不修改 SQLite。thread/resume 在本地建立分页历史索引，随后另启进程检查项目、可见消息、工具和用时。此实现依赖本机 rollout 格式，版本不兼容时核对收据，勿重复导入。

无 ID 的调用按完整连续编号批次与紧邻的结果顺序对应，这是根据源日志结构推断的关联。运行中、批次不完整和未支持的工具保留引用。模型侧的历史命令只记录类别，结果只保留状态、退出码和白名单数值。Antigravity App 已选、已关联且通过过滤的工具结果可在 commandExecution.aggregatedOutput 中显示，过长或受保护时显示本地引用。正文不进入 response_item，不迁移原始 shell 输入或权限。轮次用时取用户消息至末条已完成回复的记录时间差，不等于精确 CPU 时间。单次工具没有显式起止时间时不填持续时长。

### Codex Desktop 的历史与续聊

完整迁历史，原生管上下文。用户保留、来源可读且经过过滤的用户与助手正文均写入可回读历史，包括压缩边界前的旧轮。此前的摘要记录只用作边界，不新增一轮用户提问。FULL 不预先压缩，后续由 Codex 自行决定何时压缩。REUSE 在原边界写入明文 compacted，replacement_history 只含历史提示、本地索引与摘要，随后追加尾部。加密状态或无法核对的压缩边界不复用，要求确认摘要。续聊先保留可用消息及摘要，剩余预算仅带入能完整容纳的最近成对工具信息。历史展示不受工具上下文预算截断。REVIEW 使用经确认的说明，若单个尾轮仍超过预算，续聊通过索引按需查阅，回读仍保留正文。无法保证特定模型不会再压缩。

这条路径仅对 Codex Desktop 启用。其他目标按窗口或交接包继续，收据的 manifest.json 可定位 history 分片。不能从分片还原被排除、不可读或因安全原因未复制的内容。

本机合成回归使用桌面内置的可执行文件，模型端为本机回环模拟服务。将 CODEX_BIN 设为该文件的绝对路径后执行以下命令。测试重启 app-server 回读历史和工具正文，再恢复同一 ID，检查真实请求中的旧消息、摘要、尾部与新输入，并回读模拟回复。它不验证桌面视觉、线上模型或未来的自动压缩时机。

```sh
box=$(mktemp -d)
go test -c ./internal/migration -o "$box/probe" &&
  (cd internal/migration && env -i HOME="$box" PATH=/usr/bin:/bin:/usr/sbin:/sbin EASYSESSION_CONTEXT_SERVER="$CODEX_BIN" "$box/probe" -test.run TestNativeContext -test.v)
```

设置 EASYSESSION_TRACE_SERVER 为桌面版内置 codex 可执行文件路径，运行 go test ./internal/migration -run Trace -v，可在临时 HOME 和 CODEX_HOME 中用 testdata/trace.txt 复测项目列表、511 秒轮次及三条工具记录。此项仅验证服务端回读，界面折叠及本地化统计需在桌面端另行验收。


会话概览使用 history。折叠时只传用户输入节选与计数，按时间正序排列，默认定位最新一轮。展开时以 line 作为 start，以下一轮的行号作为 end（不含该行，末轮为 0）。historyVersion 使用纳秒修改时间和文件大小，源变化后拒绝旧范围。列表与概览共用输入识别，Codex 优先读取原生提交事件，旧转录回退到用户消息。展开核对完整脱敏输入与回复节选，工具结果沿用省略策略。迁移和摘要仍通过 preview 构造完整计划，选中项继续使用原始投影和事件序号。
