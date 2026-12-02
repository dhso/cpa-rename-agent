# rename-agent 设计

## 目标与边界

插件实现 CPA v8 C ABI v1 的 `request_normalizer`。目标只取 `RequestTransformRequest.ToFormat`，支持 codex、antigravity、claude，去首尾空白并忽略大小写。入口协议、模型名称和提示词均不能证明客户端身份。

默认只转换已知身份。bridge_enabled 控制三个目标的非空初始指令移位，prefix_when_empty 控制三个目标的空指令身份补全；两项均默认 false、互不隐式开启。codex_enabled、antigravity_enabled、claude_enabled 分别约束对应目标的全部处理。只有 split_tool_groups 是 Antigravity 专属功能，没有旧桥接配置别名。

HTTP 指纹、认证、模型路由、工具契约和响应仍由 CPA 与客户端负责。桥接不声称复制完整官方系统提示词，不补充工具能力、权限、模型版本或运行环境。

## 模块与流程

```text
C ABI → 生命周期/请求信封 → ToFormat + 目标开关 → 请求范围校验
  → Antigravity 可选工具拆分
  → 统一桥接 / 空提示身份补全
  → 安全身份替换
  → 有变化返回 Body；否则返回空 Body
```

| 模块 | 职责 |
| --- | --- |
| main.go | C ABI 内存边界、错误信封、方法分发、SDK 请求解码 |
| config.go | 注册元数据、配置解析与不可变原子快照 |
| clients.go | 默认客户端名称、别名及有来源的完整声明 |
| profiles.go | 固定声明解析、身份替换与目标映射 |
| keywords.go | 默认逗号列表、配置编译、字面名称边界与目标身份识别 |
| rewrite.go | 协议字段定位、保护检查和变换调度 |
| jsonedit.go | 默认身份替换的字节修改计划与一次拼接 |
| bridge.go | 共享文本检查、思考提示提取、Codex/Claude 初始指令移位或空提示补全 |
| antigravity.go | Antigravity 身份数据、桥接布局、会话选择与回退 |
| antigravity_options.go | Antigravity 空提示前缀写入及专属工具组拆分 |

领域层只接收请求体、目标、模型与配置；不依赖 SDK 类型，不访问网络、文件或宿主 API。每项结构变换在局部完成，成功才发布结果；失败后保留已有独立变换并尝试安全身份替换。

## 宿主合同

编译依赖固定为 CLIProxyAPI v8.0.35。另核对了 [v8.1.10](https://github.com/router-for-me/CLIProxyAPI/tree/v8.1.10) 的源代码，C ABI 仍为 1，RequestTransformRequest 的 FromFormat、ToFormat、Model、Stream、Body 保持一致，没有 HTTP 头、认证或会话元数据。

- SDK translator 在原生翻译之后调用 normalizer；没有翻译器时也可能直接传入源请求。因此必须校验目标结构，不能仅凭 ToFormat 改写任意 JSON。
- 空 PayloadResponse.Body 表示不替换。调用错误由宿主 fail-open 处理；配置错误可能使宿主取消注册，直到配置恢复。
- v8.1.10 的 Antigravity 翻译器会用双换行合并 systemInstruction 的文本 parts，包含固定穿插思考提示。插件必须在合并后仍能提取完整提示段落。
- v8.0.35 的请求体 sessionId 优先于后续头部派生值。v8.1.10 的有凭据请求会优先使用已派生会话，再对显式会话施加凭据作用域及 agent envelope。插件输出不代表最终出站 ID。
- 最新宿主支持 request.session_id 与顶层 sessionId/session_id。插件须在生成回退前识别它们，避免用新 canonical 值遮蔽已有显式 ID。
- Claude 执行器和 payload finalizer 仍可能在 normalizer 之后处理提示词；最终出站行为必须联调验证。

原生入口验证 ABI、空指针及请求长度，size_t 不得超过 C.int；结果由插件分配、宿主通过插件 free 回调释放。recover 将 Go panic 转为错误信封。

## 名称与身份规则

identity_keywords 是一个逗号分隔字符串，管理字段类型为 string，默认由 clientProfiles.names 的内置名称与别名生成并完整预填。配置值作为补充，与全部内置名称合并，按大小写折叠去重；省略、空字符串或只有空项时均保留内置集合。首尾空白去除，名称内的控制字符会使配置失败。每次重载从内置集合重新合并，不保留上一份配置中的补充名称。

compileKeywords 统一合并内置与补充名称，并在配置发布前编译为 QuoteMeta 转义的大小写不敏感正则，仅匹配字面名称并选择最长项。每个配置快照持有不可变 matcher，请求不重复编译。

只匹配片段开头或闭合的开头 identity 容器内的 You are <名称>，共用名称起始解析，支持成对 *** / ** / __ 及标记内部的水平空白，保留名称的准确字节范围。名称后须结束，或出现中英文逗号、分号、冒号、换行及中文句末标点；英文句号、问号、感叹号仍要求后接空白或结束，避免把文件后缀当成声明边界。未闭合/不配对标记、跨行名称、普通子串和未知空格后缀不命中。

目标原生身份独立于补充名称识别，保留已有模型信息。列表命中后，若是已有的精确完整声明，替换完整身份句；否则只替换名称，保留强调、标点与业务后缀。有来源的固定完整声明始终保留，包括无直接名称的 Pi 等句式。来源和限制见 client-features.md。

ChatGPT 按用户要求注册为 Codex 的内置兼容名称，名称匹配、默认关键词生成和原生身份判断共用 clientProfiles.names。转 Codex 时保留原文；跨目标时，完整句式 `You are ChatGPT, a large language model trained by OpenAI.` 整句替换，其他声明只替换名称，沿用名称边界规则；配置补充名称后这些行为保持一致。

未开启桥接时仍扫描 Codex instructions 与 system/developer input，Claude system 与 role:system messages，Antigravity 单一系统指令字段。仅转换安全文本，不扫描用户/助手消息、工具结果、工具定义或任意未知对象。

消息、系统容器或文本携带 thoughtSignature、thought_signature、signature 时不改，包括空值与 null；thought 只有缺失或显式 false 才允许默认文本转换。结构桥接更保守，只接收明确的纯文本形态。未受保护的兄弟指令仍可转换。

默认身份改写使用 gjson Index/Raw 定位字符串，校验范围、原始字节、非重叠和长度，排序后一次拼接。其余 JSON 字节和输入缓冲区保持不变；结构变换以 sjson 更新固定字段，复用历史和声明的 Raw。

## 三目标初始指令适配

移位与空提示补全均要求有非空对话历史。以初始可用业务文本检查目标身份；已符合目标身份时保留，不重复插入。原生目标判定不要求固定模型版本或完整官方提示词逐字相同。非空业务指令仅由 bridge_enabled 控制移位；没有业务指令时仅由 prefix_when_empty 控制补身份，两项开关互相独立。

Codex 收集 instructions，以及 input 开头连续的 type 缺失或 message、role 为 system/developer 的消息。Claude 收集 system 和 messages 开头连续的 system 消息。遇到首条其他历史项即停止收集；会话中途的动态指令保持位置，只进行身份替换。初始消息除 type/role/content 外有额外属性时不移动，避免丢失未知语义。

Codex 接受字符串或 input_text 片段，字符串 input 可变成原样 user 消息。Claude 接受字符串或 type:text 片段，保留 cache_control。其他属性、非文本块、签名或未知指令结构阻止桥接，不能通过丢弃字段强行移动。

非空业务指令先按关键词规范身份，再进入合成 user；后接固定英文 assistant 确认，再追加剩余历史。Codex 确认使用 output_text，Claude 使用 text。新系统身份为最小目标声明加桥接说明；说明仅把第一条合成 user 解释为客户端规则，后续用户消息仍是实际任务。

原指令为空或只含思考提示时，仅在 prefix_when_empty 开启后补身份并保留原空白/提示，不创建合成轮次。bridge_enabled 开启而 prefix_when_empty 关闭时，空指令原样放行。会话内已有初始指令但没有实际对话时不补。结构变换成功后仍处理剩余动态身份，保证单次完成和幂等。

共享文本处理按双换行划分段落，只提取完整匹配 CPA 固定穿插思考提示的段落，支持独立或合并片段。业务文本顺序和其他内容保留，只匹配完整段落，不删除业务段落中的同名子串；文本层无法证明固定段落的注入来源。

## Antigravity 特有约束

共享范围检查排除明确非 agent、图像模型、纯原生搜索和搜索机器人。搜索与函数声明兼容 camelCase/snake_case；存在至少一个具名函数才认为有函数工具。双系统指令字段并存时整条请求放行。

桥接处理 systemInstruction/system_instruction 字符串或纯 text parts。系统容器的其他属性保留；结构输出统一为 systemInstruction。新系统为已记录的 296 字节身份加桥接说明及保留的思考提示，合成 user → model → 原 contents。移位文本中的名称也按当前关键词规则转换。

移位前检查 request.sessionId、request.session_id、顶层 sessionId/session_id：非空显式值一致时保留并写入 canonical 字段；冲突或非字符串/非 null 类型阻止移位。原别名不改，宿主可继续规范化。

没有显式 ID 时，查找原历史首条可用 user 文本，跳过签名/思考片段、functionResponse 内部文本及连续完整的 environment_context、codex_apps_client_time_context、system-reminder 包装。包装外存在任务文字时不能跳过整段。取原文本字节计算 FNV-1a64，转 int64 十进制字符串；无文本则不移位。筛选不删除历史。

同首句会得到同一回退 ID，文本筛选不能取代明确会话标识。既有显式 ID、别名和宿主派生 ID 的最终线上作用域由宿主决定，不对跨账号、跨会话隔离作超出接口的保证。

prefix_when_empty 的三个目标共用开关语义；Antigravity 的具体写入额外受本节范围校验约束，不创建 sessionId。split_tool_groups 仅对 Antigravity 拆分仅有一个声明字段、含多个具名声明的纯函数组，跳过混合、重复和歧义字段；保留声明顺序和 Raw。处理顺序为拆工具 → 桥接 → 空提示补前缀 → 身份替换。

## 配置、验证与发布

注册名、registry ID、宿主配置键和库文件基础名统一为 `rename-agent`，发布包采用 `rename-agent_<version>_<goos>_<goarch>.zip`，与 `codex-timezone` 的命名方式一致。仓库和 Go module 路径仍为 `github.com/dhso/cpa-rename-agent`；旧 `cpa-rename-agent` 配置键由宿主管理，升级时须按 README 手动迁移并替换旧库。

配置从默认值完整解析，成功后通过 atomic.Pointer 发布不可变快照；错误保留上一份，不继承前次省略值。宿主 enabled/priority 等字段允许存在。插件不记录请求正文、不出站请求、不维护跨请求会话状态。

ConfigFields 按三个目标总开关、bridge_enabled、prefix_when_empty、identity_keywords、split_tool_groups 排序，末项是唯一的 Antigravity 专属选项。CPA 的管理接口保持声明顺序，但 ConfigField.Description 仅为字符串；当前采用中英并列说明。自动根据界面语言切换需要宿主 schema 与管理前端共同支持，插件不添加无效的 locale 字段或全局语言开关。

make check 执行 vet 和测试；goldens 覆盖三目标身份、桥接、独立空提示前缀与工具分组。回归包含三个目标的桥接/空提示四种开关组合、关键词边界与重载、渠道总开关、初始/动态指令、缓存与签名、原历史和精确数值、合并思考提示、会话别名及上下文夹任务。FuzzRewrite 检查有效 JSON、输入保真和全部目标的幂等性；race 检查并发配置读取。

make smoke 构建 c-shared，通过 Python ctypes 验证注册、配置、自定义关键词、三个目标桥接、指针/长度检查、free 和 shutdown。CI 运行 check + smoke；Release 各平台原生构建并 smoke，zip 根目录包含库、LICENSE、NOTICE，另发布 checksums.txt。平台构建不替代旧系统基线、真实 CPA 插件链和上游联调。

参考实现、提示词数据与第三方来源集中见 client-features.md 和 NOTICE。插件不能保证消除上游 429，也不能把错误归因于单一提示词特征。
