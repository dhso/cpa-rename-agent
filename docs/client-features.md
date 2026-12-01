# 客户端特征与证据目录

本目录对应 `clients.go` 的分类数据与 `profiles.go` 的通用匹配规则；核对日期为 2026-11-30。区分实际客户端、协议形态和文本自称：仅识别**指令声明的身份**，不凭入口协议、模型名或普通产品关键词鉴定真实客户端。

## 来源声明

| 来源类别 | 支持的声明形态 | 证据与可信边界 |
| --- | --- | --- |
| Codex | `You are Codex, an agent based on GPT-…`；`You are a coding agent running in the Codex CLI, a terminal-based coding assistant.` | 前者来自参考项目的兼容测试样例；后者来自固定提交的官方开源提示词。模型后缀允许版本数字与小数，不把句点误当模型版本结束。未以本机抓包验证所有客户端版本。 |
| Codex（兼容名称） | `You are ChatGPT`；完整句式 `You are ChatGPT, a large language model trained by OpenAI.` | 2026-12-01 用户明确指定 ChatGPT 为 Codex 内置兼容名称，不证明实际客户端来源。目标为 Codex 时保留；转其他目标时，已知完整句式整句替换，其他声明只替换名称，保留后续规则。配置补充名称后仍保留此行为与名称边界规则。 |
| Antigravity | `You are Antigravity, a powerful agentic AI assistant designed by the Google Deepmind team.`，包括位于开头 `<identity>` 中的情形 | 参考项目报告来自 CLI 1.5.11/1.5.13 的 296 字节身份块，提供长度和 SHA-256。来源是参考项目报告，非本项目独立抓包。 |
| Claude Code | `You are Claude Code, Anthropic's official CLI for Claude.` | 固定 CPA SDK 源码中的 claudeCodeCLIIdentity 常量及测试样例；这证明 CPA 的兼容约定，不能证明某次请求来自官方 CLI。 |
| OpenCode | `You are OpenCode, the best coding agent on the planet.`；`You are an AI agent running in OpenCode, a coding agent harness.` | 前者来自官方 v1.2.0 的 anthropic 提示词；后者来自固定提交的 gpt 提示词。不同模型/版本采用不同提示词，不能假设所有 OpenCode 请求都会自报身份。 |
| Cline | 以 `You are Cline, a highly skilled software engineer` 开始的完整首句 | 核实官方 v3.13.3 的 system.ts，完整句逐字匹配，不把未知业务修饰语一并删除。 |
| DeepSeek Harness | `You are an AI agent powered by DeepSeek Harness.` | 核实官方固定提交的默认提示词快照，只匹配该身份句；不凭 dsh、DeepSeek 模型名判断客户端。 |
| Pi | `You are a coding assistant running inside pi, a coding agent harness.` | 核实官方固定提交的 prompt builder；参考项目的 expert/operating 变体作为兼容样例。裸 Pi、pi 和一般性描述不匹配。 |

分类目录 names 同时生成 identity_keywords 的默认逗号列表，管理界面预填全部内置名称与别名。用户填写的名称与内置集合合并，忽略大小写去重；省略或留空仍保留全部内置名称。名称按字面、大小写不敏感匹配，只允许位于开头 You are 后，并要求明确的名称边界。You are Cursor, follow these business rules. 会仅替换 Cursor，保留后面的规则；只有完整句式得到精确匹配时才替换整句。

`You are Codex, based on GPT-5. You are running as a coding agent in the Codex CLI on a user's computer.`、`You are Codex, a coding agent based on GPT-5.` 及 `You are Antigravity, a powerful agentic AI coding assistant designed by the Google Deepmind team working on Advanced Agentic Coding.` 沿用名称匹配：目标相同时保留，跨目标仅替换名称，保留模型、运行环境及厂商描述。

匹配保留前导空白、句后业务文字和已有容器。支持 You are *** Cursor ***，保留规则。这样的成对强调及中英文标点，名字两侧可有水平空白。自定义名称不扩展为整句删除规则；名称后是未知空格限定语（例如 Cursor SDK）、文件名后缀或标识符子串时不匹配。已有目标身份独立于可编辑列表识别并保留。用户若刻意在指令开头使用同样声明，文本层无法判断其是否只是例子；不将本功能当作身份认证。

## 分类目录

分类按主要使用形态组织，便于维护；它不是产品能力判断，也不决定请求发往哪个供应商。具有不同使用形态的客户端采用独立 ID，例如 GitHub Copilot/Copilot CLI、Qoder/Qoder CLI；同一 profile 的旧名称只表示兼容名称。

| 分类 | 目录中的客户端与兼容名称 |
| --- | --- |
| terminal：终端客户端 | Codex（OpenAI Codex、Codex CLI、ChatGPT）、Claude Code、OpenCode、GitHub Copilot CLI（Copilot CLI）、Gemini CLI、Aider、Qoder CLI、Qwen Code、Rovo Dev CLI、Factory Droid |
| editor：编辑器/IDE | Antigravity、Cursor、Windsurf、Kiro、Qoder、Trae、Zed AI、Void Editor、PearAI |
| assistant：助手扩展 | GitHub Copilot、Gemini Code Assist、Codeium、Cline、Roo Code、Kilo Code、Continue.dev、Amazon Q Developer（Amazon CodeWhisperer）、JetBrains AI Assistant、JetBrains Junie、Tabnine、Sourcegraph Cody、Augment Code、Replit Ghostwriter（Ghostwriter）、Refact.ai、Tabby、GitLab Duo、Visual Studio IntelliCode、CodeBuddy、Blackbox AI、Pieces for Developers、Qodo（CodiumAI） |
| agent：通用/自主 Agent | Replit Agent、Devin、OpenHands、SWE-agent、Goose、OpenClaw（Clawdbot、Moltbot）、Hermes Agent（Hermes）、WorkBuddy |
| harness：框架与运行层 | Claude Agent、DeepSeek Harness、Pi（仅支持有来源的完整声明，不注册裸名称） |

除前表已核实的完整身份句外，其余新增名称主要来自 coding-filter 的名称目录，只保证显式简短声明兼容。它们的真实默认提示词可能不自报名称，或采用这里尚未收录的句式；目录覆盖不等于所有版本的真实客户端自动识别覆盖。

## 目标与协议字段

| CPA 目标格式 | 目标身份 | 支持的指令位置 |
| --- | --- | --- |
| codex | `You are Codex, OpenAI's coding agent.` | instructions；input 内 system/developer 消息的 content 字符串或 input_text |
| antigravity | Antigravity 声明 | request 包装中单独出现的 systemInstruction/system_instruction 字符串或 parts 文本 |
| claude | Claude Code 声明 | 顶层 system，以及 messages 中 system 消息的字符串或 text 数组 |

默认模式保留目标原生声明及模型信息。bridge_enabled 默认关闭，开启后按目标身份正向判断，在 Codex、Antigravity、Claude 三渠道移位安全的非空、非原生初始指令；空指令身份补全独立由 prefix_when_empty 控制，同样默认关闭。系统层保留目标身份及宿主思考提示。目标身份适配不复制完整官方提示词，不添加虚构的工具、权限或运行环境。

prefix_when_empty 对三个目标生效，受各自渠道总开关约束；Antigravity 使用已记录的 296 字节身份数据，其他两个目标使用最小身份声明。只有 split_tool_groups 是 Antigravity 专属选项，不要求命中客户端名称，也不改写声明里的名称、描述或参数。

OpenCode 某些提示词不带名称，甚至沿用其他客户端风格。没有可验证声明时，默认模式保持原样；开启统一桥接时，仍移动符合结构条件的非空初始指令，不把这解释为来源识别成功。移位副本中的明确身份名称会按关键词转换。

## 可追溯来源

- [coding-filter 固定快照 9ee9e43](https://github.com/jellyfish-p/cpa-plugin-antigravity-coding-filter/tree/9ee9e43e093f593c170acaf05592ef36e7d6b668)：MIT，提供扩展名称目录、Pi 兼容变体和技术引用保护的核对样例。产品名称不直接作为全文匹配规则。
- [Cline 官方 system.ts，v3.13.3](https://github.com/cline/cline/blob/v3.13.3/src/core/prompts/system.ts)：Cline 完整默认身份首句。
- [DeepSeek Harness 官方提示词快照，2e39e70](https://github.com/deepseek-ai/deepseek-harness/blob/2e39e70496aa02986ca6a820c5d497e816b69d7e/snapshots/sdk/text-turn/system-prompt.expected.md)：默认 persona 的来源。
- [Pi 官方 prompt builder，63dec26](https://github.com/earendil-works/pi/blob/63dec2621d3cb2e1f4d7cefd6df061e78c6de979/packages/coding-agent/src/core/system-prompt.ts)：running inside pi 声明的来源。
- [参考项目固定快照 a651ca0](https://github.com/ukiyo-dev/antigravity-prompt-bridge/tree/a651ca0f3a2df443da2d2cba75f969c9e026cfb9)：README、bridge.go 与测试。只参考行为与身份提示词数据，未复制其实现源码；该快照未提供 LICENSE，不将其视为获得源码再分发许可。
- [Codex 官方 default.md，1ba4c7b](https://github.com/openai/codex/blob/1ba4c7b4fb7f6e89b702c5bc496b127e2172ad5f/codex-rs/protocol/src/prompts/base_instructions/default.md)：Codex CLI 声明的来源。
- [OpenCode 官方 gpt.txt，0531bd4](https://github.com/anomalyco/opencode/blob/0531bd49eb7d4ab017ad7f456303becfcc42740a/packages/core/src/plugin/system-prompt/gpt.txt)：OpenCode harness 声明的来源。
- [OpenCode 官方 anthropic.txt，v1.2.0](https://github.com/anomalyco/opencode/blob/v1.2.0/packages/opencode/src/session/prompt/anthropic.txt)：旧版 OpenCode 声明。
- [OpenCode 官方 anthropic.txt，0531bd4](https://github.com/anomalyco/opencode/blob/0531bd49eb7d4ab017ad7f456303becfcc42740a/packages/core/src/plugin/system-prompt/anthropic.txt)：首段无身份声明，说明不能依赖统一前缀识别所有模型路径。
- [CPA v8.0.35 Claude 兼容实现](https://github.com/router-for-me/CLIProxyAPI/blob/v8.0.35/internal/runtime/executor/claude_executor_cloaking.go)：Claude Code 身份常量与后续处理。
- [CPA v8.0.35 Antigravity 执行器](https://github.com/router-for-me/CLIProxyAPI/blob/v8.0.35/internal/runtime/executor/antigravity_executor_request.go)：请求体会话 ID 与头部派生 ID 的优先次序。

296 字节 Antigravity 前缀的 UTF-8 SHA-256 为 `acea3799fe9d52bc0fbabb261219491f2e707e87f12a337a6d1c81aa717bcd39`，由单测固定。桥接说明和确认语由本项目自行编写，说明首条合成 user 承载任务与工具规则，并保留原生 Antigravity 身份。

## 规则更新约束

添加部署自有名称时直接编辑 identity_keywords，无需修改代码。扩展默认目录时，在 clients.go 添加 profile 的稳定 ID、分类与 names；新增完整 declarations 或 patterns 仍需固定来源与相邻反例。名称重叠采用最长字面匹配，Qoder 与 Qoder CLI 不会相互截断。

同步记录版本/固定来源、精确匹配范围和不能识别的情况，并添加正例与相邻反例。目录测试自动验证 ID/名称冲突、分类值以及全部名称/固定声明到三个目标的转换；正则变体仍需明确的回归样例。修改目标结构时同步更新设计文档与 JSON goldens。只有弱关键词而没有明确声明的样例，不直接升级为自动替换规则。

`clients_test.go` 的 `TestIdentityPromptRegression` 固定覆盖用户提供的六条完整提示词：四条 Codex（含 ChatGPT）、Claude Code 和 Antigravity。每条验证三个目标下的身份归类、同目标跳过、跨目标替换、桥接开关、后续业务规则保留及幂等性。

本项目没有实现 HTTP User-Agent、版本头、设备/账户标识、认证特征、工具双向改名或返回值转换；工具和请求体元数据也不用于猜客户端身份。这些扩展需要独立的宿主边界与真实协议证据。
