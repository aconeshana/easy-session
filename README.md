![EasySession 封面，基纽队长借流动的光带在 Codex、Claude Code 和 Antigravity 之间交换会话上下文](docs/assets/easy-session-hero.png)

<sub>原创同人致敬插画。本项目与《龙珠》及其权利方无关联，亦未获其背书。</sub>

# EasySession

在 Mac 上按工具和项目查找本地编程会话，核对历史，再把选中的内容交给另一个工具继续。4.0 使用 SwiftUI、AppKit 和随应用打包的 Go 后端。安装后不需要额外的语言运行时。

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

构建使用本机临时签名，没有公证。已有构建移入 dist 下的 previous 目录，不改动已安装的应用。工具图标在运行时取自本机应用，缺失时使用系统占位图。仓库不分发厂商图片。

## 使用

1. 在侧栏展开 Harness，进入项目，选择会话。菜单栏可跨工具搜索。
2. 选择目标和已有工作目录。在核对页从最新一轮往上查看，排除不需要的消息。工具事件需显式勾选。
3. 检查敏感内容后再生成目标。Codex Desktop 可能要求确认工作目录，打开后请展开项目核对实际归属。
4. 在迁移记录中查看收据。agy 需要将交接文档作为新会话的背景提交，再关联这个新 ID。仅当接收服务获准处理内容时才发送。

新迁入标题采用「【from Claude Code】 原始标题」这样的格式。Codex 桌面端和 CLI 写入原生标题，Claude Code 和 agy 在本地收据显示建议标题。既有会话不会批量改名。

本地预览不调用模型。可选 AI Recap 和目标工具续聊可能向所选服务提交内容并消耗额度。过滤规则不能识别所有敏感信息。收据、选中事件和交接文本可能含明文，存放在 ~/Library/Application Support/SessionRelay。归档或移除前查看作用范围。撤回受目标状态和内容校验限制，不能代替备份。

参见 [能力与架构](ARCHITECTURE.md) 和 [贡献指南](CONTRIBUTING.md)。

## 来源与许可

跨工具只读检索的思路参考 [Wake](https://github.com/iAmCorey/Wake)。本项目为独立实现，没有引入 Wake 源码或依赖。

本项目的源代码及作者有权授权的配套文档采用 [MIT 许可](LICENSE)。README 同人封面不在此许可范围内。角色、品牌、商标及其他第三方权益归各自权利人所有，本项目不主张或授予这些权益。
