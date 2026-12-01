package main

import (
	"strings"
	"testing"

	"github.com/tidwall/gjson"
)

func TestConfiguredIdentityKeywords(t *testing.T) {
	cfg := defaultConfig()
	var err error
	cfg.keywords, err = compileKeywords(" MyAgent, myagent, C++, Foo.Bar, Qoder, Qoder CLI ")
	if err != nil || len(cfg.keywords.names) != len(defaultKeywords.names)+3 {
		t.Fatalf("compile/deduplicate: %v, %v", cfg.keywords, err)
	}
	for _, tc := range []struct{ input, want string }{
		{"yOu ArE mYaGeNt, follow project rules.\nKeep tools.", "yOu ArE Codex, follow project rules.\nKeep tools."},
		{" \n<identity>You are **MyAgent**, keep this.</identity>", " \n<identity>You are **Codex**, keep this.</identity>"},
		{"You are *** MyAgent *** , keep this.", "You are *** Codex *** , keep this."},
		{"You are *** MyAgent *** . Keep this.", "You are *** Codex *** . Keep this."},
		{"You are ***MyAgent***，保留规则。", "You are ***Codex***，保留规则。"},
		{"You are *** MyAgent *** 。保留规则。", "You are *** Codex *** 。保留规则。"},
		{"You are ** MyAgent **, keep this.", "You are ** Codex **, keep this."},
		{"You are __ MyAgent __。保留规则。", "You are __ Codex __。保留规则。"},
		{"You are \t*** \tMyAgent \t***\t，保留规则。", "You are \t*** \tCodex \t***\t，保留规则。"},
		{"You are C++.", "You are Codex."},
		{"You are Foo.Bar; preserve this.", "You are Codex; preserve this."},
		{"You are Qoder CLI, keep this.", "You are Codex, keep this."},
		{"You are Qoder CLI. Keep this.", identities[codex] + " Keep this."},
		{"You are Cursor.", identities[codex]},
		{"You are MyAgentExtra.", "You are MyAgentExtra."},
		{"You are MyAgent.md", "You are MyAgent.md"},
		{"You are MyAgent SDK.", "You are MyAgent SDK."},
		{"You are *** MyAgent **.", "You are *** MyAgent **."},
		{"You are ** MyAgent ***.", "You are ** MyAgent ***."},
		{"You are *** MyAgentExtra ***.", "You are *** MyAgentExtra ***."},
		{"You are *** MyAgent ***.md", "You are *** MyAgent ***.md"},
		{"You are *** MyAgent\n ***.", "You are *** MyAgent\n ***."},
		{"Example: You are MyAgent.", "Example: You are MyAgent."},
		{"```text\nYou are MyAgent.\n```", "```text\nYou are MyAgent.\n```"},
		{"You are Cline, a highly skilled software engineer with extensive knowledge in many programming languages, frameworks, design patterns, and best practices.", identities[codex]},
	} {
		if got := normalizeIdentity(tc.input, codex, cfg); got != tc.want {
			t.Errorf("%q: got %q, want %q", tc.input, got, tc.want)
		}
	}
	chatgpt := "You are ChatGPT, a large language model trained by OpenAI."
	if got := normalizeIdentity(chatgpt, claudeCode, cfg); got != identities[claudeCode] {
		t.Fatal("custom keywords must retain built-in declarations")
	}
	alias := "You are ChatGPT, follow project rules."
	if got := normalizeIdentity(alias, codex, cfg); got != alias {
		t.Fatal("native aliases must remain protected with custom keywords")
	}
	for _, target := range []client{codex, antigravity, claudeCode} {
		prompt := "You are *** MyAgent ***，保留所有规则。"
		out, changed := rewrite(requestBody(target, prompt), target, "", cfg)
		if !changed || instructionFields(gjson.ParseBytes(out), target)[0].text != "You are *** "+targetName(target)+" ***，保留所有规则。" {
			t.Fatalf("custom keyword not applied to %s: %s", target, out)
		}
		if got := normalizeIdentity(identities[target], target, cfg); got != identities[target] {
			t.Fatal("native identities must remain protected with custom keywords")
		}
		if again, changed := rewrite(out, target, "", cfg); changed || string(again) != string(out) {
			t.Fatal("emphasized identity replacement must be idempotent")
		}
	}
}

func TestKeywordConfigurationAndMetadata(t *testing.T) {
	t.Cleanup(func() { current.Store(nil) })
	if err := configure(lifecycle(t, "identity_keywords: 'MyAgent, MYAGENT, C++, codex, CHATGPT, Qoder CLI'\nbridge_enabled: true")); err != nil {
		t.Fatal(err)
	}
	previous := *current.Load()
	if !previous.BridgeEnabled || len(previous.keywords.names) != len(defaultKeywords.names)+2 || !previous.keywords.contains("MyAgent") || !previous.keywords.contains("C++") {
		t.Fatal("keyword configuration not published")
	}
	for _, profile := range clientProfiles {
		for _, name := range profile.names {
			if !previous.keywords.contains(name) {
				t.Fatalf("custom keywords dropped built-in %s", name)
			}
		}
	}
	for _, bad := range []string{"identity_keywords: [MyAgent]", "identity_keywords: \"bad\\nname\"", "bridge_enabled: [true]"} {
		if err := configure(lifecycle(t, bad)); err == nil || *current.Load() != previous {
			t.Fatalf("invalid configuration replaced the snapshot: %s, %v", bad, err)
		}
	}
	if err := configure(nil); err != nil || *current.Load() != defaultConfig() {
		t.Fatal("omission must restore all default keywords and disable bridging")
	}
	for _, profile := range clientProfiles {
		for _, name := range profile.names {
			if !current.Load().keywords.contains(name) {
				t.Fatalf("default keywords omit %s", name)
			}
		}
	}
	raw, err := handleMethod("plugin.register", nil)
	if err != nil {
		t.Fatal(err)
	}
	fields := gjson.GetBytes(raw, "result.metadata.ConfigFields")
	keywords := fields.Get(`#(Name=="identity_keywords")`)
	if keywords.Get("Type").String() != "string" || keywords.Get("Default").String() != defaultKeywords.csv || !strings.Contains(defaultKeywords.csv, "Cursor") {
		t.Fatal("management field must be prefilled with the current keyword list")
	}
	if fields.Get(`#(Name=="antigravity_bridge")`).Exists() {
		t.Fatal("removed bridge configuration was still advertised")
	}
	for _, csv := range []string{"Codex", "ChatGPT", "", " , , "} {
		if err := configure(lifecycle(t, "identity_keywords: MyAgent")); err != nil {
			t.Fatal(err)
		}
		if err := configure(lifecycle(t, "identity_keywords: '"+csv+"'")); err != nil {
			t.Fatal(err)
		}
		matcher := current.Load().keywords
		if matcher.csv != defaultKeywords.csv {
			t.Fatalf("empty or built-in-only config must keep exactly the built-ins: %q", csv)
		}
		for _, format := range []string{"codex", "antigravity", "claude"} {
			target := targetForFormat(format)
			for _, tc := range []struct {
				source client
				prompt string
			}{
				{codex, "You are ChatGPT."},
				{codex, "You are ChatGPT, a large language model trained by OpenAI."},
				{"cursor", "You are Cursor."},
				{codex, "You are a coding agent running in the Codex CLI, a terminal-based coding assistant."},
			} {
				got := normalize(t, format, requestBody(target, tc.prompt))
				if tc.source == target {
					if len(got) != 0 {
						t.Fatal("native declarations must remain unchanged")
					}
					continue
				}
				fields := instructionFields(gjson.ParseBytes(got), target)
				if len(fields) != 1 || fields[0].text != identities[target] {
					t.Fatalf("config %q changed built-in behavior for %s: %q", csv, target, tc.prompt)
				}
			}
		}
	}
}
