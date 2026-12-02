# rename-agent

用于 **CLIProxyAPI v8（CPA）** 的请求规范化插件。按 CPA 选中的 `codex`、`antigravity`、`claude` 目标适配身份，支持可编辑关键词和三个渠道统一的提示词桥接。

默认关闭桥接，只转换指令开头的已知身份声明。开启桥接后，缺少目标身份的初始指令移入合成对话，系统层保留目标身份与宿主思考提示。提示词匹配不能证明实际客户端来源。

## 安装与配置

需要支持动态插件的 CPA 构建（CGO），不支持 `no-plugin` 变体。本项目固定编译 SDK 为 `v8.0.35`，并核对了 CPA `v8.1.10` 的 normalizer 接口与 Antigravity 文本合并、会话别名行为；真实宿主和上游仍需联调。

执行 `make build`，将 `bin/rename-agent.<so|dylib|dll>` 放进 CPA 的 `plugins/<GOOS>/<GOARCH>/` 或 `plugins/`。发布后的压缩包可从 [Releases](https://github.com/dhso/cpa-rename-agent/releases) 下载。

从旧版 `cpa-rename-agent` 升级时，先停止 CPA，将 `plugins.configs.cpa-rename-agent` 下的配置移至 `plugins.configs.rename-agent`，用新版 `rename-agent` 库替换旧的 `cpa-rename-agent` 库后再启动，避免两份插件同时加载。仓库地址与 `store-sources` URL 保持不变。

若旧配置含 `version`，使用上述无版本文件名的库时移除此字段；保留版本锁定时，新库文件须命名为 `rename-agent-v<version>.<so|dylib|dll>`，并将配置中的 `version` 同步更新为新安装版本（不含 `v` 前缀）。

将以下片段合并到 CPA 配置：

```yaml
plugins:
  enabled: true
  dir: "plugins"
  configs:
    rename-agent:
      enabled: true
      priority: 10
      codex_enabled: true
      antigravity_enabled: true
      claude_enabled: true
      bridge_enabled: false
      prefix_when_empty: false
      split_tool_groups: false
```

| 配置 | 默认 | 控制范围 |
| --- | --- | --- |
| `codex_enabled` | true | Codex 身份转换、桥接和空提示补前缀 |
| `antigravity_enabled` | true | Antigravity 身份转换、桥接及结构选项 |
| `claude_enabled` | true | Claude 身份转换、桥接和空提示补前缀 |
| `bridge_enabled` | false | 三个目标的非空初始指令移位，各自受目标开关约束 |
| `prefix_when_empty` | false | 三个目标的空系统提示补身份前缀，独立于桥接 |
| `identity_keywords` | 当前全部名称与别名，逗号分隔 | 与内置名称合并、忽略大小写去重；管理界面预填完整列表 |
| `split_tool_groups` | false | 独立拆分 Antigravity 纯函数声明组 |

配置表单按“渠道总开关 → 通用桥接与空提示开关 → 关键词 → Antigravity 工具分组”排列，只有 split_tool_groups 是 Antigravity 专属选项。[CPA v8.1.10 的 ConfigField](https://github.com/router-for-me/CLIProxyAPI/blob/v8.1.10/sdk/pluginapi/types.go#L63) 只有单个 Description 字符串，不支持按界面语言选择文案，因此当前描述中英并列显示；没有新增语言配置或插件内翻译机制。

省略目标开关时保持开启。关闭某目标后，对该目标完全放行。CPA 的 `enabled` 控制整个插件。所有开关依据 `ToFormat`，不按入口 URL、供应商实例或账号判断。

重载后检查 `GET /v0/management/plugins` 的 `registered` 和 `effective_enabled`。发布 registry 与 Release 后，可把 `https://raw.githubusercontent.com/dhso/cpa-rename-agent/main/registry.json` 加入 `plugins.store-sources`。本地修改不等于已发布。

## 关键词与身份替换

`identity_keywords` 与 [clients.go](clients.go) 中的全部内置名称及别名合并，忽略大小写去重。管理界面显示完整默认值，可以在末尾追加自己的名称，也可以只填写补充名称；省略或留空均保留内置集合。例如：

```yaml
identity_keywords: "MyAgent, MyOtherAgent"
```

匹配忽略大小写，去掉每项首尾空白，忽略空项与重复项；重叠名称取最长匹配。名称按字面处理，不接受正则；支持 `C++`、`Refact.ai` 和成对的 `***`、`**`、`__`，强调标记内部允许空格或制表符，例如 `You are *** Cursor ***，保留规则。`。名称后支持中英文逗号/句号等声明边界，不会把 `CursorPosition`、`Cursor.md` 或 `Cursor SDK` 当成 Cursor。名称内不允许控制字符。

只检查指令片段开头或开头的 `<identity>` 内，不改正文中的产品名、用户消息、助手历史或工具结果。已知完整身份句沿用精确整句替换；其他命中只替换名字，保留逗号后的规则。例如，目标为 Codex 时：

```text
You are MyAgent, follow project rules.  →  You are Codex, follow project rules.
```

目标已有自身身份声明时保留原文。内置名称及有来源的特殊完整声明（例如 Pi 的完整首句）始终保留；空字符串仅表示没有补充名称。未识别的身份文本保持原样；开启桥接时仍可移位。声明来源和固定句式见 [客户端特征目录](docs/client-features.md)。

`ChatGPT` 是 Codex 的内置兼容名称，`You are ChatGPT` 声明沿用相同的名称边界规则。转 Codex 时跳过；转其他目标时，已知完整句式 `You are ChatGPT, a large language model trained by OpenAI.` 整句替换，其他声明只替换名称并保留后续规则。配置补充名称后仍支持这些声明。

## 三渠道指令适配

`bridge_enabled` 与 `prefix_when_empty` 均默认关闭，独立控制三个目标的非空指令移位与空提示补全：

1. 初始可用指令已声明目标身份：不重复移位。
2. 有非空初始指令且缺少目标身份：仅在 bridge_enabled 开启时，按关键词转换声明，将业务规则放进合成 user，再加入固定确认语，后接原始历史。
3. 初始指令缺失、为空或只有宿主思考提示：仅在 prefix_when_empty 开启时补目标身份，保留思考提示；不插入合成对话。
4. 签名、非文本、未知属性、歧义来源或缺少有效历史：跳过相应变换，仍可进行安全的身份替换。

| bridge_enabled | prefix_when_empty | 结构变换 |
| --- | --- | --- |
| false | false | 不移位，也不补空提示 |
| true | false | 只移位非空初始指令 |
| false | true | 只为空提示补身份 |
| true | true | 非空时移位，空时补身份 |

上述开关不控制默认身份替换；全部处理仍受对应渠道总开关约束。

| 目标 | 初始指令 | 合成历史 | 新系统身份 |
| --- | --- | --- | --- |
| Codex | `instructions` + `input` 开头连续的 system/developer 消息 | user → assistant → 剩余 input | Codex 最小身份 + 桥接说明 |
| Claude | `system` + `messages` 开头连续的 system 消息 | user → assistant → 剩余 messages | Claude Code 最小身份 + 桥接说明 |
| Antigravity | `request.systemInstruction` 或 `request.system_instruction` | user → model → 原始 contents | 296 字节 Antigravity 身份 + 桥接说明 |

Codex 的字符串 `input` 可转换为单条原始 user 消息。会话中途的系统/开发者指令保留原位置，仅进行默认身份替换。Claude 的 `cache_control` 随原文本块保留；带签名或其他未知属性的指令不移动。宿主的固定穿插思考提示既支持独立片段，也支持与业务文本用双换行合并的形式，始终留在系统层。

Antigravity 沿用非 Agent、图像模型、纯原生搜索与搜索机器人排除条件。双系统指令字段并存时整条请求放行。系统容器的其他属性保留，单独的 snake_case 系统字段在结构变换后规范为 camelCase。

Antigravity 移位前读取 `request.sessionId`、`request.session_id`、顶层 `sessionId/session_id`；非空显式值保留并写入 canonical 字段，冲突或未知类型会阻止移位。缺少 ID 时，跳过已知上下文包装和签名/思考片段，从首条可用 user 文本计算有符号十进制 FNV-1a64。没有可用文本则不移位。仅补空提示不创建 ID。

**桥接会降低原系统/开发者规则的指令优先级，确认语也是合成内容。** 相同首条任务文本会产生相同回退 ID。插件无法读取 HTTP 会话头；最终出站 ID 的优先级与凭据作用域由宿主决定，不能把插件输出当成最终线上 ID。严格会话隔离应提供明确的独立会话标识。

## 空提示补全与工具分组

`prefix_when_empty: true` 为 Codex、Antigravity、Claude 的空提示独立补目标身份。要求对应目标有非空对话历史；保留空白、思考提示及允许的属性，不创建合成轮次或 sessionId。bridge_enabled 不会隐式开启空提示补全。

`split_tool_groups: true` 仅对 Antigravity 将只有一个 functionDeclarations/function_declarations 字段、且含多个具名声明的工具组拆成单声明组。带其他组属性、重复字段、混合工具类型或无效声明时不拆分。声明顺序和原始 JSON 保留；它不依赖桥接或非空历史。

## 开发与验证

```bash
make check
make smoke
go test -race ./...
go test -run='^$' -fuzz=FuzzRewrite -fuzztime=10s -parallel=2
go test -run='^$' -bench=BenchmarkRewriteLargeRequest -benchmem
```

需要 Go 1.26+、C 编译器；原生 smoke 另需 Python 3 标准库。测试包含三目标、统一开关、自定义名称、签名保护、动态指令、会话别名、思考提示合并、JSON goldens 和 C ABI 内存释放。模块边界和宿主约束见 [设计文档](docs/design.md)。

插件不记录请求正文，不做网络探测，不修改 HTTP 头、认证、模型路由、工具名称、参数或响应。单测和原生 smoke 不能证明上游会采信提示词，也不能保证消除 429。

## 许可

MIT，第三方说明见 [NOTICE](NOTICE)。桥接行为参考 [antigravity-prompt-bridge](https://github.com/ukiyo-dev/antigravity-prompt-bridge)，名称目录参考 [antigravity-coding-filter](https://github.com/jellyfish-p/cpa-plugin-antigravity-coding-filter)；实现独立编写。
