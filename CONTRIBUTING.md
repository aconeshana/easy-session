# 参与 EasySession

先写出来源、目标入口和需要继续的任务。用小分支提交独立 PR，说明兼容边界、验证步骤和可逆方案。代码贡献遵循 [MIT](LICENSE)。

## Less is more

- 走一遍普通用户的最短路径。安全的本地准备自动完成，每一步只保留必要的决定和一个主动作。
- 按钮写用户要做的事。文件格式、技术指标放进详情，恢复和重试只在相关状态出现。
- 只在选择会改变结果时展示选项。发送内容给模型前说明接收方和范围，必须由用户确认。区分已提交、已写入和已验证。

## 添加一个只读来源

1. 在 internal/adapters 新增文件。Discover 接收环境和 Emit，只读枚举稳定 ID、转录路径、已核实工作目录和标题。未知目录留空。Parse 接收单条记录和 Parser，通过 Add 添加可见消息。禁止执行历史指令。
2. 在 Registry 注册 ID、名称、能力、可执行入口和两个函数。Resume 留空表示只读，工作台和向导按注册表展示。不要用会话标题推断目录。
3. 可运行示例见 [TestAdditionalReadOnlyAdapter](internal/adapters/parser_test.go)。执行 `go test ./internal/adapters -run TestAdditionalReadOnlyAdapter -v`，将合成输入换成新协议的最小例子，覆盖缺字段、损坏行、隐藏内容、工具结果与错误。
4. 需要支持写入时，另外实现目标编码、启动、回读、冲突处理和撤回。在 internal/migration 明确允许的字段和降级方式，在 internal/transport 补全含重复请求的测试，再开放目标入口。新事件须考虑旧收据和既有 schema。

## 验收

参照 [构建说明](README.md) 运行测试、静态检查、竞态检测和打包。更改消息边界时同步 [协议](docs/contract.md)。可用 `go test ./internal/transport -run TestDirections -v` 单独验证多方向写入。测试中的 Codex 子进程只模拟本机协议。

运行 `go test ./internal/transport -run "TestMigrationGuards|TestLongHandoffExchanges" -v` 可离线检查四种来源适配器到五个目标入口的同源限制和源哈希校验。Codex 桌面端与 CLI 共用来源适配器。长会话用例从 agy 向 Antigravity App 转交 145 轮合成记录，检查 435 次调用在跨轮复用 ID、结果乱序时的归档关联。测试不启动原生应用，也不验证模型续聊。

提交前检查 `git diff --cached --check` 和 `git diff --cached --stat`。仅逐项添加已审核文件。新文件受白名单约束。不要上传真实转录、收据、截图、日志、令牌或个人路径。需要真实客户端时先取得授权，仅在独立合成目录中操作，分别记录项目树、目标 ID、源哈希和文件变化。不要擅自调用模型或变更账户配置。

### 本机界面验收

先跑 Go 测试与 smoke.sh，只在需要交互验收时运行一次 `bash qa.sh --run`。沿用同一个专用测试 App（EasyBatchFixture25，名称中的 25 固定不变），不要按版本另建应用身份。每次运行都在用户 Library 的 Application Support/EasySession-QA/runs 下生成新合成目录，build.txt 记录版本、提交与构建文件哈希。只准备数据可用 `bash qa.sh --prepare`。如已有本机 QA 安装位置，fixture-root 文件可指定其父目录。更新签名后若系统再次要求授权，按实际提示确认。不要用测试应用操作真实会话、调用模型或打开外部客户端。

### 版本与发布

- 版本遵循 SemVer。每次从已合并的 main 提交打带注释的 Git 标签。Nightly 用 `vX.Y.Z-nightly.YYYYMMDD.n`，其中 X.Y.Z 是下一目标版本，日期按 UTC，同一目标版本同日的 n 从 1 递增。例 `v4.1.0-nightly.20261231.1`。
- 候选版用 `vX.Y.Z-rc.n`，n 从 1 递增。正式版用 `vX.Y.Z`，从通过验收的 main 提交中选择。标签发布后不可移动或覆盖，修正时使用新版本或下一个可用序号。
- 发布说明对比上一对应标签与目标提交，列出功能、验证范围、已知限制和待验收项。正式发布前逐项确认纳入的功能。打标签与发布 GitHub Release、上传安装包分开操作。
- macOS 的 CFBundleVersion 是递增的构建编号，与 SemVer 分开记录。例如 Build 36 对应上述首个 Nightly，末尾的 1 表示当天序号。

### Codex 列表刷新验收

运行 `bash smoke.sh` 会检查实际刷新入口使用的状态判断。归档、取消归档、撤回、移除空项目和永久删除归档后，若 Codex 正在运行且桌面刷新未确认，应同时给出「重启 Codex」和「稍后」。保留非空项目、仍有旧桌面登记或批量操作仅部分成功时，不得覆盖已成功项的刷新入口。仅本地隐藏、操作未成功、桌面未运行或已确认实时刷新时不提示重启。

用合成项目核对提示中的项目名，切换项目后不残留上次操作的状态。点「稍后」或取消确认不得退出应用。重启前需用户确认任务结束，正常退出后核验新进程。拒绝或超时不强杀。服务端回读、进程已重开和用户可见的侧栏更新分别验收。
