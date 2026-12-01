package main

import (
	"strings"
	"testing"
)

func TestIdentityDeclarations(t *testing.T) {
	for _, tc := range []struct {
		text   string
		source client
		before string
		after  string
	}{
		{"You are Codex, an agent based on GPT-5.2. Keep the tools.", codex, "", " Keep the tools."},
		{"You are a coding agent running in the Codex CLI, a terminal-based coding assistant.\nRules", codex, "", "\nRules"},
		{"<identity>\nyou are chatgpt, a large language model trained by openai.\nRules\n</identity>", codex, "<identity>\n", "\nRules\n</identity>"},
		{"You are ChatGPT.\nRules", codex, "", "\nRules"},
		{" \r\nYou are Claude Code, Anthropic's official CLI for Claude.\r\nRules", claudeCode, " \r\n", "\r\nRules"},
		{"you are opencode, the best coding agent on the planet.\n规则", openCode, "", "\n规则"},
		{"You are an AI agent running in OpenCode, a coding agent harness. Help the user.", openCode, "", " Help the user."},
		{"<identity>\nYou are Antigravity, a powerful agentic AI assistant designed by the Google Deepmind team.\nKeep this rule.\n</identity>", antigravity, "<identity>\n", "\nKeep this rule.\n</identity>"},
		{"You are Claude Code\nRules", claudeCode, "", "\nRules"},
		{"You are *** Cursor *** 。保留规则。", "cursor", "", "保留规则。"},
		{"You are *** Claude Code ***. Keep rules.", claudeCode, "", " Keep rules."},
		{"<identity>You are *** Antigravity *** 。业务</identity>", antigravity, "<identity>", "业务</identity>"},
	} {
		t.Run(tc.text, func(t *testing.T) {
			match, ok := matchIdentity(tc.text)
			if !ok || match.client != tc.source {
				t.Fatalf("match = %+v, %v; want %s", match, ok, tc.source)
			}
			target := codex
			if tc.source == codex {
				target = claudeCode
			}
			if got := replaceIdentity(tc.text, match, target); got != tc.before+identities[target]+tc.after {
				t.Fatalf("unexpected replacement: %q", got)
			}
			if got := replaceIdentity(tc.text, match, tc.source); got != tc.text {
				t.Fatalf("native declaration changed: %q", got)
			}
		})
	}
}

func TestIdentityDoesNotMatchMentionsOrExamples(t *testing.T) {
	for _, text := range []string{
		"", "Help users with software engineering tasks.", "Compare Codex, Claude Code and OpenCode.",
		"Example: You are Codex.", "```text\nYou are Codex.\n```", "Rules\nYou are Codex.",
		"You are Codexian.", "You are Claude Code reviewer.", "You are OpenCodependent.",
		"You are Codex, follow this business rule.", "You are OpenCode, keep the original tools.",
		"You are ChatGPTExtra.", "You are ChatGPT.md", "You are ChatGPT SDK.",
		"You are ChatGPT, a large language model trained by OpenAI with project access.",
		"Example: You are ChatGPT, a large language model trained by OpenAI.",
		"<identity>\nYou are Antigravity.", "<example>You are Codex.</example>",
	} {
		if match, ok := matchIdentity(text); ok {
			t.Errorf("matched ordinary content %q: %+v", text, match)
		}
	}
}

func TestTargetUsesSelectedFormat(t *testing.T) {
	for format, want := range map[string]client{
		"codex": codex, " CODEX ": codex, "antigravity": antigravity,
		"claude": claudeCode, "openai": "", "gemini": "", "opencode": "", "": "",
	} {
		if got := targetForFormat(format); got != want {
			t.Errorf("%q = %q, want %q", format, got, want)
		}
	}
	for target, declaration := range identities {
		match, ok := matchIdentity(declaration)
		if !ok || match.client != target || !strings.HasPrefix(declaration, "You are ") {
			t.Errorf("invalid target declaration %s: %q", target, declaration)
		}
	}
}
