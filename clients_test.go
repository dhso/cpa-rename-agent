package main

import (
	"bytes"
	"strings"
	"testing"

	"github.com/tidwall/gjson"
)

func TestIdentityPromptRegression(t *testing.T) {
	for _, target := range []client{codex, claudeCode, antigravity} {
		for _, tc := range []struct {
			name       string
			source     client
			text, want string
		}{
			{"codex-cli", codex, "You are a coding agent running in the Codex CLI, a terminal-based coding assistant.", identities[target]},
			{"codex-environment", codex, "You are Codex, based on GPT-5. You are running as a coding agent in the Codex CLI on a user's computer.", "You are " + targetName(target) + ", based on GPT-5. You are running as a coding agent in the Codex CLI on a user's computer."},
			{"codex-agent", codex, "You are Codex, a coding agent based on GPT-5.", "You are " + targetName(target) + ", a coding agent based on GPT-5."},
			{"chatgpt", codex, "You are ChatGPT, a large language model trained by OpenAI.", identities[target]},
			{"claude-code", claudeCode, "You are Claude Code, Anthropic's official CLI for Claude.", identities[target]},
			{"antigravity-coding", antigravity, "You are Antigravity, a powerful agentic AI coding assistant designed by the Google Deepmind team working on Advanced Agentic Coding.", "You are " + targetName(target) + ", a powerful agentic AI coding assistant designed by the Google Deepmind team working on Advanced Agentic Coding."},
			{"chatgpt-alias", codex, "You are ChatGPT, follow project rules.", "You are " + targetName(target) + ", follow project rules."},
			{"chatgpt-emphasized", codex, "<identity>You are *** cHaTgPt ***，保留规则。</identity>", "<identity>You are *** " + targetName(target) + " ***，保留规则。</identity>"},
		} {
			t.Run(string(target)+"/"+tc.name, func(t *testing.T) {
				prompt := tc.text + "\nKeep business rules."
				if got := nativeIdentity(prompt, target); got != (tc.source == target) {
					t.Fatalf("native identity = %v, want %v", got, tc.source == target)
				}
				for _, cfg := range []config{defaultConfig(), bridgeConfig()} {
					body := requestBody(target, prompt)
					out, changed := rewrite(body, target, "", cfg)
					if tc.source == target {
						if changed || !bytes.Equal(out, body) {
							t.Fatalf("native declaration changed (bridge=%v): %s", cfg.BridgeEnabled, out)
						}
						continue
					}
					fields := instructionFields(gjson.ParseBytes(out), target)
					if !changed || len(fields) == 0 {
						t.Fatalf("declaration was not converted: %s", out)
					}
					got := fields[0].text
					if cfg.BridgeEnabled {
						path := "input.0.content.0.text"
						if target == claudeCode {
							path = "messages.0.content.0.text"
						} else if target == antigravity {
							path = "request.contents.0.parts.0.text"
						}
						got = gjson.GetBytes(out, path).String()
					}
					want := tc.want + "\nKeep business rules."
					if got != want {
						t.Fatalf("bridge=%v: got %q, want %q", cfg.BridgeEnabled, got, want)
					}
					if again, changed := rewrite(out, target, "", cfg); changed || !bytes.Equal(again, out) {
						t.Fatalf("bridge=%v: conversion is not idempotent", cfg.BridgeEnabled)
					}
				}
			})
		}
	}
}

func TestClientCatalogAndTargetMatrix(t *testing.T) {
	ids, names := map[client]bool{}, map[string]bool{}
	for _, profile := range clientProfiles {
		if profile.id == "" || ids[profile.id] {
			t.Fatalf("empty or duplicate profile ID %q", profile.id)
		}
		ids[profile.id] = true
		switch profile.kind {
		case terminalClient, editorClient, assistantClient, agentClient, harnessClient:
		default:
			t.Fatalf("unknown category %q for %s", profile.kind, profile.id)
		}
		declarations := append([]string{}, profile.declarations...)
		for _, name := range profile.names {
			key := strings.ToLower(name)
			if name == "" || names[key] {
				t.Fatalf("empty or ambiguous client name %q", name)
			}
			names[key] = true
			declarations = append(declarations, "You are "+name)
		}
		if len(declarations) == 0 {
			t.Fatalf("profile %s has no tested declarations", profile.id)
		}
		for _, declaration := range declarations {
			t.Run(string(profile.id)+"/"+declaration, func(t *testing.T) {
				prompt := declaration + ".\nKeep tools and business rules."
				match, ok := matchIdentity(prompt)
				if !ok || match.client != profile.id {
					t.Fatalf("wrong profile: %+v, %v", match, ok)
				}
				for _, target := range []client{codex, antigravity, claudeCode} {
					body := requestBody(target, prompt)
					out, changed := rewrite(body, target, "", defaultConfig())
					if changed != (profile.id != target) {
						t.Fatalf("%s changed = %v", target, changed)
					}
					want := prompt
					if changed {
						want = identities[target] + "\nKeep tools and business rules."
					}
					if got := instructionFields(gjson.ParseBytes(out), target)[0].text; got != want {
						t.Fatalf("%s: got %q, want %q", target, got, want)
					}
				}
			})
		}
	}
}

func TestSpecificHarnessAndEditorDeclarations(t *testing.T) {
	for text, want := range map[string]client{
		"You are an AI agent powered by DeepSeek Harness.":                                "deepseek-harness",
		"You are a coding assistant running inside PI, a coding agent harness.":           "pi",
		"You are an expert coding assistant operating inside pi, a coding agent harness.": "pi",
		"You are **Cursor**. Keep this rule.":                                             "cursor",
		"You are __Refact.ai__. Keep this rule.":                                          "refact-ai",
		"You are Qoder CLI.":                                                              "qoder-cli",
		"You are Qoder.":                                                                  "qoder",
	} {
		if match, ok := matchIdentity(text); !ok || match.client != want {
			t.Errorf("%q: got %+v, %v; want %s", text, match, ok, want)
		}
	}
	for _, text := range []string{
		"Describe pi, dsh, Hermes and Cursor.", "You are Pi.", "You are a Cursor user.",
		"You are Cursor SDK.", "You are **Cursor.", "You are Cursor__.",
		"You are Codex.\nCursor and Windsurf are supported editors.",
	} {
		match, ok := matchIdentity(text)
		if strings.HasPrefix(text, "You are Codex.") {
			if !ok || match.client != codex {
				t.Fatal("later editor mentions changed the declared identity")
			}
		} else if ok {
			t.Errorf("ordinary or ambiguous content matched: %q", text)
		}
	}
}
