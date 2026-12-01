package main

import "regexp"

type clientKind string

const (
	terminalClient  clientKind = "terminal"
	editorClient    clientKind = "editor"
	assistantClient clientKind = "assistant"
	agentClient     clientKind = "agent"
	harnessClient   clientKind = "harness"
)

type clientProfile struct {
	id           client
	kind         clientKind
	names        []string
	declarations []string
	patterns     []*regexp.Regexp
}

// Names support explicit "You are <name>" declarations; full prompt variants require separate evidence.
var clientProfiles = []clientProfile{
	{id: codex, kind: terminalClient, names: []string{"Codex", "OpenAI Codex", "Codex CLI", "ChatGPT"},
		declarations: []string{
			"You are Codex, OpenAI's coding agent",
			"You are a coding agent running in the Codex CLI, a terminal-based coding assistant",
			"You are ChatGPT, a large language model trained by OpenAI",
		},
		patterns: []*regexp.Regexp{regexp.MustCompile(`(?i)^You are Codex, an agent based on GPT-[a-z0-9][a-z0-9.+-]*$`)}},
	{id: claudeCode, kind: terminalClient, names: []string{"Claude Code"},
		declarations: []string{"You are Claude Code, Anthropic's official CLI for Claude"}},
	{id: openCode, kind: terminalClient, names: []string{"OpenCode"},
		declarations: []string{"You are OpenCode, the best coding agent on the planet", "You are an AI agent running in OpenCode, a coding agent harness"}},
	{id: "github-copilot-cli", kind: terminalClient, names: []string{"GitHub Copilot CLI", "Copilot CLI"}},
	{id: "gemini-cli", kind: terminalClient, names: []string{"Gemini CLI"}},
	{id: "aider", kind: terminalClient, names: []string{"Aider"}},
	{id: "qoder-cli", kind: terminalClient, names: []string{"Qoder CLI"}},
	{id: "qwen-code", kind: terminalClient, names: []string{"Qwen Code"}},
	{id: "rovo-dev-cli", kind: terminalClient, names: []string{"Rovo Dev CLI"}},
	{id: "factory-droid", kind: terminalClient, names: []string{"Factory Droid"}},

	{id: antigravity, kind: editorClient, names: []string{"Antigravity"},
		declarations: []string{"You are Antigravity, a powerful agentic AI assistant designed by the Google Deepmind team"}},
	{id: "cursor", kind: editorClient, names: []string{"Cursor"}},
	{id: "windsurf", kind: editorClient, names: []string{"Windsurf"}},
	{id: "kiro", kind: editorClient, names: []string{"Kiro"}},
	{id: "qoder", kind: editorClient, names: []string{"Qoder"}},
	{id: "trae", kind: editorClient, names: []string{"Trae"}},
	{id: "zed-ai", kind: editorClient, names: []string{"Zed AI"}},
	{id: "void-editor", kind: editorClient, names: []string{"Void Editor"}},
	{id: "pearai", kind: editorClient, names: []string{"PearAI"}},

	{id: "github-copilot", kind: assistantClient, names: []string{"GitHub Copilot"}},
	{id: "gemini-code-assist", kind: assistantClient, names: []string{"Gemini Code Assist"}},
	{id: "codeium", kind: assistantClient, names: []string{"Codeium"}},
	{id: "cline", kind: assistantClient, names: []string{"Cline"},
		declarations: []string{"You are Cline, a highly skilled software engineer with extensive knowledge in many programming languages, frameworks, design patterns, and best practices"}},
	{id: "roo-code", kind: assistantClient, names: []string{"Roo Code"}},
	{id: "kilo-code", kind: assistantClient, names: []string{"Kilo Code"}},
	{id: "continue", kind: assistantClient, names: []string{"Continue.dev"}},
	{id: "amazon-q-developer", kind: assistantClient, names: []string{"Amazon Q Developer", "Amazon CodeWhisperer"}},
	{id: "jetbrains-ai", kind: assistantClient, names: []string{"JetBrains AI Assistant"}},
	{id: "junie", kind: assistantClient, names: []string{"JetBrains Junie"}},
	{id: "tabnine", kind: assistantClient, names: []string{"Tabnine"}},
	{id: "sourcegraph-cody", kind: assistantClient, names: []string{"Sourcegraph Cody"}},
	{id: "augment-code", kind: assistantClient, names: []string{"Augment Code"}},
	{id: "replit-ghostwriter", kind: assistantClient, names: []string{"Replit Ghostwriter", "Ghostwriter"}},
	{id: "refact-ai", kind: assistantClient, names: []string{"Refact.ai"}},
	{id: "tabby", kind: assistantClient, names: []string{"Tabby"}},
	{id: "gitlab-duo", kind: assistantClient, names: []string{"GitLab Duo"}},
	{id: "intellicode", kind: assistantClient, names: []string{"Visual Studio IntelliCode"}},
	{id: "codebuddy", kind: assistantClient, names: []string{"CodeBuddy"}},
	{id: "blackbox-ai", kind: assistantClient, names: []string{"Blackbox AI"}},
	{id: "pieces", kind: assistantClient, names: []string{"Pieces for Developers"}},
	{id: "qodo", kind: assistantClient, names: []string{"Qodo", "CodiumAI"}},

	{id: "replit-agent", kind: agentClient, names: []string{"Replit Agent"}},
	{id: "devin", kind: agentClient, names: []string{"Devin"}},
	{id: "openhands", kind: agentClient, names: []string{"OpenHands"}},
	{id: "swe-agent", kind: agentClient, names: []string{"SWE-agent"}},
	{id: "goose", kind: agentClient, names: []string{"Goose"}},
	{id: "openclaw", kind: agentClient, names: []string{"OpenClaw", "Clawdbot", "Moltbot"}},
	{id: "hermes", kind: agentClient, names: []string{"Hermes Agent", "Hermes"}},
	{id: "workbuddy", kind: agentClient, names: []string{"WorkBuddy"}},

	{id: "claude-agent", kind: harnessClient, names: []string{"Claude Agent"}},
	{id: "deepseek-harness", kind: harnessClient, names: []string{"DeepSeek Harness"},
		declarations: []string{"You are an AI agent powered by DeepSeek Harness"}},
	{id: "pi", kind: harnessClient,
		declarations: []string{"You are a coding assistant running inside pi, a coding agent harness", "You are an expert coding assistant operating inside pi, a coding agent harness"}},
}
