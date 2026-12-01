package main

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"strings"
	"testing"

	"github.com/tidwall/gjson"
	"github.com/tidwall/sjson"
)

func bridgeConfig() config {
	cfg := defaultConfig()
	cfg.BridgeEnabled = true
	return cfg
}

func TestAntigravityPrefixCapture(t *testing.T) {
	hash := sha256.Sum256([]byte(antigravityPrefix))
	if len(antigravityPrefix) != 296 || hex.EncodeToString(hash[:]) != "acea3799fe9d52bc0fbabb261219491f2e707e87f12a337a6d1c81aa717bcd39" {
		t.Fatal("Antigravity identity does not match the documented capture")
	}
}

func TestBridgeAlwaysMovesNonemptyPrompt(t *testing.T) {
	for _, prompt := range []string{"Short rule.", strings.Repeat("Long rules. ", 200), "You are Claude Code.\nKeep the tools.", "请保留业务指令。"} {
		body := requestBody(antigravity, prompt)
		body, _ = sjson.SetBytes(body, "request.contents.0.parts.0.text", "hello")
		out, changed := rewrite(body, antigravity, "", bridgeConfig())
		if !changed {
			t.Fatalf("nonempty prompt not moved: %q", prompt)
		}
		if got := gjson.GetBytes(out, "request.systemInstruction.parts.0.text").String(); got != antigravityPrefix+bridgeInstructions {
			t.Fatalf("unexpected system instruction %q", got)
		}
		if got := gjson.GetBytes(out, "request.contents.0.parts.0.text").String(); got != normalizeIdentity(prompt, antigravity, bridgeConfig()) {
			t.Fatalf("business text or normalized identity changed: %q", got)
		}
		if got := gjson.GetBytes(out, "request.contents.1.role").String(); got != "model" {
			t.Fatalf("ack role = %s", got)
		}
		if got := gjson.GetBytes(out, "request.contents.1.parts.0.text").String(); got != bridgeAcknowledgment {
			t.Fatalf("ack text = %s", got)
		}
		if got := gjson.GetBytes(out, "request.contents.2").Raw; got != gjson.GetBytes(body, "request.contents.0").Raw {
			t.Fatal("original user turn changed")
		}
		if got := gjson.GetBytes(out, "request.sessionId").String(); got != "-6615550055289275125" {
			t.Fatalf("FNV-1a64(hello) = %s", got)
		}
		if again, changed := rewrite(out, antigravity, "", bridgeConfig()); changed || !bytes.Equal(out, again) {
			t.Fatal("bridge is not idempotent")
		}
	}
}

func TestBridgeRetainsThinkingHintSessionAndHistory(t *testing.T) {
	body := []byte(`{"request":{"sessionId":"keep-me","systemInstruction":{"role":"user","extra":true,"parts":[{"text":"Rules A"},{"text":"Rules B"}]},"contents":[
 {"role":"user","parts":[{"text":"task"},{"inlineData":{"mimeType":"image/png","data":"data"}}]},
 {"role":"model","parts":[{"functionCall":{"name":"Read","args":{"path":"a"}},"thoughtSignature":"keep-signature"}]},
 {"role":"user","parts":[{"functionResponse":{"name":"Read","response":{"result":"keep-result"}}}]}],
 "tools":[{"functionDeclarations":[{"name":"Read","parameters":{"type":"OBJECT"}}]}]}}`)
	body, _ = sjson.SetRawBytes(body, "request.systemInstruction.parts.-1", textPart(interleavedThinkingHint))
	out, changed := rewrite(body, antigravity, "", bridgeConfig())
	if !changed || gjson.GetBytes(out, "request.sessionId").String() != "keep-me" {
		t.Fatal("bridge failed or changed explicit sessionId")
	}
	if gjson.GetBytes(out, "request.systemInstruction.parts.1.text").String() != interleavedThinkingHint || !gjson.GetBytes(out, "request.systemInstruction.extra").Bool() {
		t.Fatal("thinking hint or system metadata lost")
	}
	if gjson.GetBytes(out, "request.contents.0.parts.#").Int() != 2 {
		t.Fatal("multipart prompt was not preserved")
	}
	for i, turn := range gjson.GetBytes(body, "request.contents").Array() {
		if got := gjson.GetBytes(out, "request.contents").Array()[i+2].Raw; got != turn.Raw {
			t.Fatalf("history turn %d changed", i)
		}
	}
	if gjson.GetBytes(out, "request.tools").Raw != gjson.GetBytes(body, "request.tools").Raw {
		t.Fatal("tool contract changed")
	}
}

func TestBridgeSessionUsesRealUserText(t *testing.T) {
	body := []byte(`{"request":{"systemInstruction":"Rules","contents":[
 {"role":"model","parts":[{"text":"assistant text"}]},
 {"role":"user","parts":[{"functionResponse":{"name":"Read","response":{"text":"not user text"}}}]},
 {"role":"user","parts":[{"text":"  "},{"text":"hello"}]}]}}`)
	out, changed := rewrite(body, antigravity, "", bridgeConfig())
	if !changed || gjson.GetBytes(out, "request.sessionId").String() != "-6615550055289275125" {
		t.Fatalf("incorrect user-text fallback: %s", out)
	}
	other, _ := sjson.SetBytes(body, "request.contents.2.parts.1.text", "different task")
	other, _ = rewrite(other, antigravity, "", bridgeConfig())
	if gjson.GetBytes(other, "request.sessionId").String() == gjson.GetBytes(out, "request.sessionId").String() {
		t.Fatal("different first user texts produced the same fallback")
	}
}

func TestBridgeSkipsHarnessContextForSessionID(t *testing.T) {
	for _, contents := range []string{
		`[{"role":"user","parts":[{"text":"<environment_context>\n<cwd>/workspace/project</cwd>\n</environment_context>"}]},{"role":"user","parts":[{"text":"hello"}]}]`,
		`[{"role":"user","parts":[{"text":"<environment_context>same environment</environment_context>"},{"text":"<codex_apps_client_time_context>same time</codex_apps_client_time_context>"},{"text":"hello"}]}]`,
		`[{"role":"user","parts":[{"text":"<system-reminder>same developer instructions</system-reminder>"}]},{"role":"user","parts":[{"text":"hello"}]}]`,
		`[{"role":"user","parts":[{"text":"<environment_context>same environment</environment_context>\n<codex_apps_client_time_context>same time</codex_apps_client_time_context>"},{"text":"hello"}]}]`,
		`[{"role":"user","parts":[{"thought":true,"text":"internal thought"},{"text":"hello"}]}]`,
	} {
		body, err := sjson.SetRawBytes(requestBody(antigravity, "Rules"), "request.contents", []byte(contents))
		if err != nil {
			t.Fatal(err)
		}
		out, changed := rewrite(body, antigravity, "", bridgeConfig())
		if !changed || gjson.GetBytes(out, "request.sessionId").String() != "-6615550055289275125" {
			t.Fatalf("session ID must be based on hello, not harness context: %s", out)
		}
		before := gjson.GetBytes(body, "request.contents").Array()
		after := gjson.GetBytes(out, "request.contents").Array()
		for i, turn := range before {
			if after[i+2].Raw != turn.Raw {
				t.Fatal("session selection must not remove or change context history")
			}
		}
		last := len(gjson.GetBytes(body, "request.contents").Array()) - 1
		parts := gjson.GetBytes(body, "request.contents").Array()[last].Get("parts").Array()
		other, err := sjson.SetBytes(body, fmt.Sprintf("request.contents.%d.parts.%d.text", last, len(parts)-1), "different task")
		if err != nil {
			t.Fatal(err)
		}
		other, _ = rewrite(other, antigravity, "", bridgeConfig())
		if gjson.GetBytes(other, "request.sessionId").String() == gjson.GetBytes(out, "request.sessionId").String() {
			t.Fatal("different tasks received the same context-derived session ID")
		}
	}
}

func TestBridgeContextOnlyRequiresExistingSession(t *testing.T) {
	for _, text := range []string{
		"<environment_context>same environment</environment_context>",
		"<codex_apps_client_time_context>same time</codex_apps_client_time_context>",
		"<system-reminder>same instructions</system-reminder>",
	} {
		body, _ := sjson.SetBytes(requestBody(antigravity, "You are Cline."), "request.contents.0.parts.0.text", text)
		out, changed := rewrite(body, antigravity, "", bridgeConfig())
		if !changed || gjson.GetBytes(out, "request.sessionId").Exists() || gjson.GetBytes(out, "request.contents").Raw != gjson.GetBytes(body, "request.contents").Raw {
			t.Fatal("context-only requests must fall back to identity conversion without moving history")
		}
		body, _ = sjson.SetBytes(body, "request.sessionId", "existing")
		out, changed = rewrite(body, antigravity, "", bridgeConfig())
		if !changed || gjson.GetBytes(out, "request.sessionId").String() != "existing" || gjson.GetBytes(out, "request.contents.#").Int() != 3 {
			t.Fatal("an existing session ID must bypass task-text fallback selection")
		}
	}
}

func TestSessionTaskTextPreservesUserExamples(t *testing.T) {
	for _, text := range []string{
		"Explain <environment_context>example</environment_context>.",
		"<environment_context>metadata</environment_context>\nDo the actual task.",
		"```xml\n<environment_context>example</environment_context>\n```",
		"<custom_context>user-authored task</custom_context>",
	} {
		raw, _ := json.Marshal([]any{map[string]any{"role": "user", "parts": []any{map[string]string{"text": text}}}})
		if got := firstUserText(gjson.ParseBytes(raw)); got != text {
			t.Fatalf("ordinary user text was discarded: %q", text)
		}
	}
}

func TestBridgeEmptyAndExistingSessionIDs(t *testing.T) {
	for _, value := range []string{`null`, `""`, `"  "`} {
		body := requestBody(antigravity, "Rules")
		body, _ = sjson.SetRawBytes(body, "request.sessionId", []byte(value))
		body, _ = sjson.SetBytes(body, "request.contents.0.parts.0.text", "hello")
		out, changed := rewrite(body, antigravity, "", bridgeConfig())
		if !changed || gjson.GetBytes(out, "request.sessionId").String() != "-6615550055289275125" {
			t.Fatalf("empty session %s did not receive the real user fallback: %s", value, out)
		}
	}
	body := []byte(`{"request":{"sessionId":"existing","systemInstruction":"Rules","contents":[{"role":"user","parts":[{"inlineData":{"data":"image"}}]}]}}`)
	out, changed := rewrite(body, antigravity, "", bridgeConfig())
	if !changed || gjson.GetBytes(out, "request.sessionId").String() != "existing" {
		t.Fatal("an explicit session ID must allow image-only user history without a fallback")
	}
}

func TestAntigravityExclusions(t *testing.T) {
	base := requestBody(antigravity, "Short ordinary rules.")
	for _, tc := range []struct{ path, value string }{
		{"requestType", `"web_search"`},
		{"model", `"gemini-image"`},
		{"request.contents", `[]`},
		{"request.contents", `null`},
		{"request.systemInstruction.parts", `[{"inlineData":{"data":"x"}}]`},
		{"request.systemInstruction.parts", `[{"text":"Rules","thoughtSignature":"signed"}]`},
		{"request.systemInstruction.parts", `[{"text":42}]`},
		{"request.systemInstruction.parts.0.text", `"You are a search engine bot."`},
		{"request.tools", `[{"googleSearch":{}}]`},
		{"request.tools", `[{"googleSearchRetrieval":{}}]`},
		{"request.tools", `[{"google_search":{}}]`},
		{"request.tools", `[{"google_search_retrieval":{}}]`},
		{"request.tools", `[{"googleSearch":{},"functionDeclarations":{"0":{"name":"Read"}}}]`},
		{"request.tools", `[{"googleSearch":{},"functionDeclarations":[null]}]`},
		{"request.tools", `[{"googleSearch":{},"functionDeclarations":[{"name":"  "}]}]`},
		{"request.sessionId", `42`},
		{"request.contents", `[{"role":"user","parts":[{"inlineData":{"data":"x"}}]}]`},
	} {
		t.Run(tc.path+tc.value, func(t *testing.T) {
			body, err := sjson.SetRawBytes(base, tc.path, []byte(tc.value))
			if err != nil {
				t.Fatal(err)
			}
			if out, changed := rewrite(body, antigravity, "", bridgeConfig()); changed || !bytes.Equal(body, out) {
				t.Fatalf("excluded request changed: %s", out)
			}
		})
	}
	for _, prompt := range []string{antigravityPrefix, identities[antigravity]} {
		body := requestBody(antigravity, prompt)
		if out, changed := rewrite(body, antigravity, "", bridgeConfig()); changed || !bytes.Equal(body, out) {
			t.Fatal("native identity changed")
		}
	}
	if _, changed := rewrite(base, antigravity, "image-model", bridgeConfig()); changed {
		t.Fatal("selected image model not excluded")
	}
	for _, search := range []string{"googleSearch", "googleSearchRetrieval", "google_search", "google_search_retrieval"} {
		for _, functions := range []string{"functionDeclarations", "function_declarations"} {
			tools := `[{"` + search + `":{}},{"` + functions + `":[{"name":"Read"}]}]`
			mixed, _ := sjson.SetRawBytes(base, "request.tools", []byte(tools))
			if _, changed := rewrite(mixed, antigravity, "", bridgeConfig()); !changed {
				t.Fatalf("functions plus search should remain eligible: %s", tools)
			}
		}
	}
}

func TestAntigravityInstructionFieldAliases(t *testing.T) {
	body := []byte(`{"request":{"system_instruction":{"role":"user","parts":[{"text":"You are Cline."}]},"contents":[{"role":"user","parts":[{"text":"hello"}]}]}}`)
	out, changed := rewrite(body, antigravity, "", defaultConfig())
	if !changed || gjson.GetBytes(out, "request.system_instruction.parts.0.text").String() != identities[antigravity] {
		t.Fatal("snake_case instruction was not normalized")
	}
	out, changed = rewrite(body, antigravity, "", bridgeConfig())
	if !changed || gjson.GetBytes(out, "request.system_instruction").Exists() || !strings.HasPrefix(gjson.GetBytes(out, "request.systemInstruction.parts.0.text").String(), antigravityPrefix) {
		t.Fatal("bridge did not emit a single canonical instruction field")
	}
	both, _ := sjson.SetRawBytes(body, "request.systemInstruction", []byte(`{"parts":[{"text":"You are Codex."}]}`))
	for _, cfg := range []config{defaultConfig(), bridgeConfig()} {
		if out, changed := rewrite(both, antigravity, "", cfg); changed || !bytes.Equal(out, both) {
			t.Fatal("conflicting instruction field aliases must pass through unchanged")
		}
	}
}
