package main

import (
	"bytes"
	"strings"
	"testing"

	"github.com/tidwall/gjson"
	"github.com/tidwall/sjson"
)

func TestUnifiedBridgeThreeTargets(t *testing.T) {
	for _, target := range []client{codex, antigravity, claudeCode} {
		for _, prompt := range []string{"You are Cline.\nKeep every business rule.", "Custom business rules."} {
			body := requestBody(target, prompt)
			original := bytes.Clone(body)
			out, changed := rewrite(body, target, "", bridgeConfig())
			if !changed || !bytes.Equal(body, original) {
				t.Fatalf("%s: bridge failed or mutated input: %s", target, out)
			}
			historyKey := "input"
			if target == claudeCode {
				historyKey = "messages"
			} else if target == antigravity {
				historyKey = "request.contents"
			}
			turns := gjson.GetBytes(out, historyKey).Array()
			if len(turns) != 3 || turns[len(turns)-1].Raw != gjson.GetBytes(body, historyKey+".0").Raw {
				t.Fatalf("%s: history was changed or synthetic turns missing: %s", target, out)
			}
			fields := instructionFields(gjson.ParseBytes(out), target)
			if len(fields) == 0 || !nativeIdentity(fields[0].text, target) {
				t.Fatalf("%s: target identity missing", target)
			}
			contentKey := "content"
			if target == antigravity {
				contentKey = "parts"
			}
			if got := turns[0].Get(contentKey + ".0.text").String(); got != normalizeIdentity(prompt, target, bridgeConfig()) {
				t.Fatalf("%s: client rules lost: %q", target, got)
			}
			if !strings.Contains(fields[0].text, bridgeNotice(target)) {
				t.Fatal("bridge explanation missing")
			}
			if again, changed := rewrite(out, target, "", bridgeConfig()); changed || !bytes.Equal(out, again) {
				t.Fatalf("%s: bridge is not idempotent: %s", target, again)
			}
		}
		for _, prompt := range []string{
			identities[target], "You are **" + targetName(target) + "**, keep the rules.",
			"You are *** " + targetName(target) + " *** ，保留规则。",
			"You are *** " + targetName(target) + " *** 。保留规则。",
		} {
			body := requestBody(target, prompt)
			if out, changed := rewrite(body, target, "", bridgeConfig()); changed || !bytes.Equal(out, body) {
				t.Fatalf("native %s request was moved: %s", target, out)
			}
		}
	}
}

func TestBridgeLeadingInstructionsAndDynamicUpdates(t *testing.T) {
	for _, target := range []client{codex, claudeCode} {
		key, role, kind := "input", "developer", "input_text"
		if target == claudeCode {
			key, role, kind = "messages", "system", "text"
		}
		body := []byte(`{"` + key + `":[
 {"role":"` + role + `","content":[{"type":"` + kind + `","text":"You are Cline.\nLeading rules."}]},
 {"role":"user","content":"task"},
 {"role":"assistant","content":"history"},
 {"role":"` + role + `","content":"You are Cursor. Dynamic instructions."}
 ],"metadata":{"large":9007199254740993,"decimal":1.2300},"tools":[{"name":"Read","description":"Keep Cursor references"}]}`)
		out, changed := rewrite(body, target, "", bridgeConfig())
		if !changed || gjson.GetBytes(out, key+".#").Int() != 5 {
			t.Fatalf("%s: leading instructions were not relocated: %s", target, out)
		}
		for _, path := range []string{"metadata", "tools"} {
			if gjson.GetBytes(body, path).Raw != gjson.GetBytes(out, path).Raw {
				t.Fatalf("%s changed", path)
			}
		}
		if gjson.GetBytes(out, key+".2").Raw != gjson.GetBytes(body, key+".1").Raw || gjson.GetBytes(out, key+".3").Raw != gjson.GetBytes(body, key+".2").Raw {
			t.Fatal("conversation turns were reordered or re-encoded")
		}
		if gjson.GetBytes(out, key+".4.role").String() != role || !strings.HasPrefix(gjson.GetBytes(out, key+".4.content").String(), identities[target]) {
			t.Fatal("dynamic instructions must stay in place, with identity conversion")
		}
		if again, changed := rewrite(out, target, "", bridgeConfig()); changed || !bytes.Equal(again, out) {
			t.Fatal("dynamic instructions required a second pass")
		}
	}
	input := []byte(`{"instructions":"Rules","input":"task with \"escaping\""}`)
	out, changed := rewrite(input, codex, "", bridgeConfig())
	if !changed || gjson.GetBytes(out, "input.2.content").Raw != gjson.GetBytes(input, "input").Raw {
		t.Fatal("Codex string input must become a user message without changing its text")
	}
}

func TestBridgeProtectionAndScope(t *testing.T) {
	for _, tc := range []struct {
		target client
		body   string
	}{
		{codex, `{"instructions":42,"input":[{"role":"user","content":"task"}]}`},
		{codex, `{"input":[{"role":"developer","signature":"opaque","content":"Rules"},{"role":"user","content":"task"}]}`},
		{codex, `{"instructions":"Rules","input":[{"role":"developer","content":[{"type":"image","text":"opaque"}]},{"role":"user","content":"task"}]}`},
		{claudeCode, `{"system":[{"type":"text","text":"Rules","signature":null}],"messages":[{"role":"user","content":"task"}]}`},
		{claudeCode, `{"system":[{"type":"tool_addition","tools":[]}],"messages":[{"role":"user","content":"task"}]}`},
		{codex, `{"instructions":"Rules","input":[]}`},
		{claudeCode, `{"system":"Rules","messages":[]}`},
	} {
		out, changed := rewrite([]byte(tc.body), tc.target, "", bridgeConfig())
		if changed || string(out) != tc.body {
			t.Fatalf("protected or unsupported request changed: %s", out)
		}
	}
	for _, target := range []client{codex, antigravity, claudeCode} {
		cfg := bridgeConfig()
		cfg.PrefixWhenEmpty = true
		switch target {
		case codex:
			cfg.CodexEnabled = false
		case antigravity:
			cfg.AntigravityEnabled = false
		case claudeCode:
			cfg.ClaudeEnabled = false
		}
		for _, prompt := range []string{"Rules", ""} {
			body := requestBody(target, prompt)
			if out, changed := rewrite(body, target, "", cfg); changed || !bytes.Equal(out, body) {
				t.Fatal("disabled target was bridged or prefixed")
			}
			if _, changed := rewrite(body, target, "", defaultConfig()); changed {
				t.Fatal("bridging and empty prefixes must remain disabled by default")
			}
		}
	}
}

func TestBridgeMergedThinkingHintAndSessionAliases(t *testing.T) {
	for _, target := range []client{codex, antigravity, claudeCode} {
		body := requestBody(target, "Rules A\n\n"+interleavedThinkingHint+"\n\nRules B")
		out, changed := rewrite(body, target, "", bridgeConfig())
		if !changed {
			t.Fatal("merged thinking hint prevented bridging")
		}
		fields := instructionFields(gjson.ParseBytes(out), target)
		var system string
		for _, field := range fields {
			system += field.text
		}
		if !strings.Contains(system, interleavedThinkingHint) {
			t.Fatal("host thinking hint was moved out of system instructions")
		}
		key := "input.0.content.0.text"
		if target == claudeCode {
			key = "messages.0.content.0.text"
		} else if target == antigravity {
			key = "request.contents.0.parts.0.text"
		}
		if gjson.GetBytes(out, key).String() != "Rules A\n\nRules B" {
			t.Fatalf("business text or thinking hint was moved incorrectly: %s", out)
		}
	}
	for _, path := range []string{"request.session_id", "sessionId", "session_id"} {
		body, _ := sjson.SetBytes(requestBody(antigravity, "Rules"), path, "explicit-session")
		out, changed := rewrite(body, antigravity, "", bridgeConfig())
		if !changed || gjson.GetBytes(out, "request.sessionId").String() != "explicit-session" || gjson.GetBytes(out, path).String() != "explicit-session" {
			t.Fatalf("explicit session alias was lost or shadowed: %s", out)
		}
		body, _ = sjson.SetBytes(body, "request.sessionId", "conflicting-session")
		if out, changed := rewrite(body, antigravity, "", bridgeConfig()); changed || !bytes.Equal(body, out) {
			t.Fatal("conflicting session aliases must prevent relocation")
		}
	}
	text := "<environment_context>A</environment_context>\nDo the actual task.\n<environment_context>B</environment_context>"
	if harnessContextOnly(text) {
		t.Fatal("task between context wrappers was discarded")
	}
	body, _ := sjson.SetBytes(requestBody(antigravity, "Rules"), "request.contents.0.parts.0.text", text)
	if _, changed := rewrite(body, antigravity, "", bridgeConfig()); !changed {
		t.Fatal("real task between contexts must allow session fallback")
	}
}

func TestBridgePreservesCacheAndSignedHistory(t *testing.T) {
	body := []byte(`{"system":[{"type":"text","text":"Rules","cache_control":{"type":"ephemeral"}}],"messages":[{"role":"user","content":"task"},{"role":"assistant","content":[{"type":"thinking","thinking":"private","signature":"opaque"}]}]}`)
	body, _ = sjson.SetBytes(body, "system.0.text", "Rules\n\n"+interleavedThinkingHint)
	out, changed := rewrite(body, claudeCode, "", bridgeConfig())
	if !changed || gjson.GetBytes(out, "messages.0.content.0.cache_control").Raw != gjson.GetBytes(body, "system.0.cache_control").Raw {
		t.Fatal("cache boundary must stay with the relocated business text")
	}
	if gjson.GetBytes(out, "system.1.cache_control").Exists() || gjson.GetBytes(out, "messages.3").Raw != gjson.GetBytes(body, "messages.1").Raw {
		t.Fatal("splitting a hint must not duplicate cache boundaries or change signed history")
	}
}

func TestPrefixPreservesThinkingHints(t *testing.T) {
	cfg := defaultConfig()
	cfg.PrefixWhenEmpty = true
	for _, target := range []client{codex, antigravity, claudeCode} {
		body := requestBody(target, interleavedThinkingHint)
		out, changed := rewrite(body, target, "", cfg)
		if !changed {
			t.Fatal("hint-only instructions must receive an identity prefix")
		}
		if again, changed := rewrite(out, target, "", cfg); changed || !bytes.Equal(out, again) {
			t.Fatal("hint-only prefix must be idempotent")
		}
	}
	for _, target := range []client{codex, claudeCode} {
		key, role := "input", "developer"
		if target == claudeCode {
			key, role = "messages", "system"
		}
		body := []byte(`{"` + key + `":[{"role":"` + role + `","content":` + gjson.GetBytes(textPart(interleavedThinkingHint), "text").Raw + `},{"role":"user","content":"task"}]}`)
		out, changed := rewrite(body, target, "", cfg)
		if !changed || gjson.GetBytes(out, key+".#").Int() != 1 || gjson.GetBytes(out, key+".0").Raw != gjson.GetBytes(body, key+".1").Raw {
			t.Fatal("hint-only initial messages must be retained in system without duplication or synthetic turns")
		}
	}
}
