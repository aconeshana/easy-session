# EasySession 4 后端边界

SwiftUI → cmd/easysession → transport → migration → adapters、desktop、catalog、recap、store → core。每个进程处理一个任务，源记录只读。保留 3.x 一次请求协议，避免长期守护进程持有会话内容。由 store 管理收据和版本冲突，各适配器不再各自定义存储。

标准输入为一个 UTF-8 JSON 对象。标准输出为零或多行 {"progress":"阶段"} 和唯一一行最终 JSON。失败返回 {"error":"原因"}，不在标准错误打印对话。job 是可选 UUID，取消文件为 cancel-<job>。

|op|输入|最终值|
|---|---|---|
|library / list / logs|无|工作台对象 / 会话数组 / 收据数组|
|listPreview|row 含 src、path、previewVersion|turns、lastInput，无法确认时返回空对象|
|preview|row 含 src、path、cwd、id|items、timeline、packet、state、counts、warnings、version、cache、local、payload|
|create|row、version、target、exclude、events、desktopImport|按操作指纹去重的收据|
|organize|row、action、confirm|更新行或 ok|
|recap|row、engine、payload 等|带版本的缓存|
|sourcePreview|row、launcher、launch、confirm|command 或 script|
|launchPreview / terminal|key、launcher、tested、preview|启动预览或脚本路径|
|link / undo / verifyDesk / workspace / retrySource|key|收据或可重试来源|
|sample|无|合成行|

事件沿用 sessionrelay.events/2。items 为 [角色,文本] 对的数组，exclude 引用投影下标，events 引用源事件序号。version 是十进制纳秒时间字符串。收据字段可增加，读取旧对象后原样保留未知字段。Swift 保留自动打开深链与用户确认，后端只验证原生服务端成员关系。

列表按可见行读取。library 的 previewVersion 由修改时间（纳秒）和文件大小组成，读取前后均须匹配。刷新时版本变化会使内存缓存失效。预览只统计本地转录可辨认的用户输入，同一消息的多个文本块合为一轮。Codex 优先使用 user_message 事件，缺失时读取非 retained 的用户消息。Claude 忽略工具结果、旁支和压缩摘要。Antigravity 提取 USER_INPUT 中的请求。仅有附件时 lastInput 可为空。列表和完整输入弹窗均沿用本地脱敏，预览内容不写入收据或磁盘缓存。
