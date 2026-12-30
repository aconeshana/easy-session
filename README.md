![EasySession 封面，基纽队长借流动的光带在 Codex、Claude Code 和 Antigravity 之间交换会话上下文](docs/assets/easy-session-hero.png)

<sub>原创同人致敬插画。本项目与《龙珠》及其权利方无关联，亦未获其背书。</sub>

# EasySession

在 Mac 上按工具和项目查找本地编程会话，核对历史，再把选中的内容交给另一个工具继续。4.1 使用 SwiftUI、AppKit 和随应用打包的 Go 后端。安装后不需要额外的语言运行时。

为兼容旧版，保留原有 bundle ID、SessionRelay 数据目录和版本化协议标识。请勿同时运行两个版本。

## 本地构建

开发环境需要 Apple Silicon、macOS 14 以上、Xcode 命令行工具和 Go 1.26 或更新版本。SQLite 使用 CGO，构建需要系统 C 编译器。首次下载依赖后可以离线执行测试。命令行工具按需从 ~/.local/bin 查找。

```sh
go mod download
go mod verify
go test ./...
go vet ./...
go test -race ./...
bash build.sh
codesign --verify --deep --strict dist/EasySession.app
bash smoke.sh
open dist/EasySession.app
```

签名应用自测需要图形登录环境。它在独立临时目录中验证菜单栏、项目分组、排序、快速搜索、合成预览、生成交接文件与撤回，不调用模型。后端也可单独构建。

```sh
go build -o dist/easysession ./cmd/easysession
printf '%s\n' '{"op":"logs"}' | HOME="$(mktemp -d)" dist/easysession
```

构建使用本机临时签名，没有公证。已有构建移入 dist 下的 previous 目录，不改动已安装的应用。工具图标在运行时取自本机应用。Claude Code 优先使用已校验的本机官方扩展图标，缺失时回退到 Claude 应用或系统终端符号。仓库不分发厂商图片。

## 使用

1. 在侧栏展开 Harness，进入项目，选择会话。菜单栏可跨工具搜索。左下角的外观菜单可选择跟随系统、浅色或深色，默认跟随系统，重启后保留选择。
2. 选择目标，核对只读的项目和存储位置。迁移沿用原目录，未识别或目录不存在时停止。核对页从最新一轮往上查看，可排除消息。「历史事件」默认勾选全部可可靠转换的轨迹或配对读取，按页浏览，可取消。文字引用需手动选择。
3. 检查敏感内容后再生成目标。Codex Desktop 可能要求确认工作目录，打开后请展开项目核对实际归属。
4. 在迁移记录中查看收据。agy 需要将交接文档作为新会话的背景提交，再关联这个新 ID。仅当接收服务获准处理内容时才发送。

### Antigravity App · 新会话转交

选择 Antigravity App 并核对原项目路径。先在结果页检查转交文件，再点「打开 Antigravity」。这一步会复制最多 4 KiB 的 JSON 到系统剪贴板，不会发送消息。按 ⇧⌘K 选择目标项目，未列出时先添加该文件夹。把完整内容粘贴到**新会话**，确认并发送，等回复后再提新任务。返回迁移记录点「发送后核验会话」。只有本地 App 索引、项目目录、首条输入和已完成回复唯一匹配才关联 ID。

这是由桌面端创建的新会话，原始历史和工具记录保存在本地检查点。超长会话可手写摘要，也可明确选择 Antigravity CLI 单独归纳已预览的节选。来源为 agy 时只提供手写摘要。

### 按需读取历史

迁入 Codex Desktop 时，旧轮次和新对话的上下文分开处理。保留的用户和助手消息经脱敏后可在历史里回看。若能核实来源已有的明文摘要，续聊沿用该摘要与后续对话。否则在安全预算内直接迁入，由 Codex 管理后续压缩。历史工具结果的展示受选择、配对与安全过滤限制。[协议说明](docs/contract.md)列出了适用范围。

核对页的「隐私与迁移范围」中可展开技术详情。可验证的明文摘要配合后续对话使用。没有可用摘要时，预算内保留完整消息，超预算时核对历史后进入摘要步骤。也可勾选「下一步补充摘要」给短对话添加说明，保留原窗口。默认不依赖大模型，可手写。模型选项优先列出目标对应的工具，用户可主动选择 Codex、Claude Code 或 Antigravity CLI。只有确认摘录与服务后才使用该工具的当前账号和额度，迁移本身不依赖源订阅。模型只看到列出的摘录，可能遗漏细节。

目标摘要按已有七个字段归纳用户目标、验证结果、决策依据、文件、阻塞和下一步。分类参考 [Entire session-handoff](https://github.com/entireio/skills/tree/main/skills/session-handoff)，独立编写提示词，无需安装技能或 Entire CLI。

agy 使用新会话。先检查并粘贴 `start.json`，附上新的任务。它最多 4 KiB，长对话按需查看索引。在结果页打开本地索引，进入对应目录后可用 `jq '.decisions, .open_items' checkpoint.json` 或 `jq '.turns[-1]' recent/index.json`。没有 jq 时单独读取所需 JSON 文件。目录在项目外，目标可能要求访问授权。无需给整个主目录授权。撤回不会清除本地档案或已经提交的远端内容。详见 [分片协议](docs/contract.md)。

新迁入标题采用「【from Claude Code】 原始标题」这样的格式。Codex 桌面端和 CLI 写入原生标题，Claude Code 和 agy 在本地收据显示建议标题。既有会话不会批量改名。

本地预览不调用模型。可选模型摘要和目标工具续聊可能向所选服务提交内容并消耗额度。过滤规则不能识别所有敏感信息。收据、保留消息、工具参数、结果和交接分片可能含明文，存放在 ~/Library/Application Support/SessionRelay。归档或移除前查看作用范围。撤回受目标状态和内容校验限制，不能代替备份。

参见 [能力与架构](ARCHITECTURE.md) 和 [贡献指南](CONTRIBUTING.md)。

## 来源与许可

跨工具只读检索的思路参考 [Wake](https://github.com/iAmCorey/Wake)。本项目为独立实现，没有引入 Wake 源码或依赖。

本项目的源代码及作者有权授权的配套文档采用 [MIT 许可](LICENSE)。README 同人封面不在此许可范围内。角色、品牌、商标及其他第三方权益归各自权利人所有，本项目不主张或授予这些权益。
