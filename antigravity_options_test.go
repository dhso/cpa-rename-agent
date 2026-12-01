package main

import (
	"bytes"
	"strings"
	"testing"

	"github.com/tidwall/gjson"
	"github.com/tidwall/sjson"
)

const twoFunctions = `[{"functionDeclarations":[{"name":"Read","description":"Keep Cursor references","parameters":{"type":"OBJECT","properties":{"n":{"default":9007199254740993}}}},{"name":"Write","parameters":{"type":"OBJECT"}}]}]`

func allAntigravityOptions() config {
	cfg := bridgeConfig()
	cfg.PrefixWhenEmpty, cfg.SplitToolGroups = true, true
	return cfg
}

func TestPrefixWhenEmptyWithoutSyntheticTurns(t *testing.T) {
	hint := string(textPart(interleavedThinkingHint))
	for _, system := range []string{
		"", `null`, `""`, `" \n\t"`, `{}`, `{"parts":[]}`, `{"parts":null}`,
		`{"role":"user","parts":[` + hint + `],"extra":"keep"}`,
		gjson.Parse(hint).Get("text").Raw,
	} {
		for _, path := range []string{"request.systemInstruction", "request.system_instruction"} {
			body := []byte(`{"request":{"contents":[{"role":"user","parts":[{"text":"hello"}]}],"sessionId":"keep-session"}}`)
			if system != "" {
				var err error
				body, err = sjson.SetRawBytes(body, path, []byte(system))
				if err != nil {
					t.Fatal(err)
				}
			}
			cfg := defaultConfig()
			cfg.PrefixWhenEmpty = true
			out, changed := rewrite(body, antigravity, "", cfg)
			if !changed || gjson.GetBytes(out, "request.systemInstruction.parts.0.text").String() != antigravityPrefix {
				t.Fatalf("empty system %s was not prefixed: %s", system, out)
			}
			for _, field := range []string{"request.contents", "request.sessionId"} {
				if gjson.GetBytes(out, field).Raw != gjson.GetBytes(body, field).Raw {
					t.Fatalf("prefix-only option changed %s", field)
				}
			}
			if strings.Contains(system, "Interleaved thinking") && gjson.GetBytes(out, "request.systemInstruction.parts.1.text").String() != interleavedThinkingHint {
				t.Fatal("thinking hint was not retained")
			}
			if strings.Contains(system, `"extra"`) && gjson.GetBytes(out, "request.systemInstruction.extra").String() != "keep" {
				t.Fatal("system container attributes were lost")
			}
			if gjson.GetBytes(out, "request.system_instruction").Exists() {
				t.Fatal("prefix output must use a single canonical system field")
			}
			if again, changed := rewrite(out, antigravity, "", cfg); changed || !bytes.Equal(again, out) {
				t.Fatal("empty-system prefix is not idempotent")
			}
		}
	}
}

func TestPrefixWhenEmptyExclusions(t *testing.T) {
	cfg := defaultConfig()
	cfg.PrefixWhenEmpty = true
	for _, system := range []string{
		`"Keep business rules."`, `42`, `[]`, `{"parts":42}`,
		`{"parts":[{"inlineData":{"data":"opaque"}}]}`,
		`{"parts":[{"text":"","thoughtSignature":"opaque"}]}`,
		`{"parts":[{"text":"","extra":true}]}`,
		`{"signature":"opaque","parts":[]}`,
	} {
		body, _ := sjson.SetRawBytes(requestBody(antigravity, ""), "request.systemInstruction", []byte(system))
		if out, changed := rewrite(body, antigravity, "", cfg); changed || !bytes.Equal(body, out) {
			t.Fatalf("unsupported or nonempty system %s changed: %s", system, out)
		}
	}
	for _, contents := range []string{`null`, `[]`, `"not an array"`} {
		body, _ := sjson.SetRawBytes(requestBody(antigravity, ""), "request.contents", []byte(contents))
		if out, changed := rewrite(body, antigravity, "", cfg); changed || !bytes.Equal(body, out) {
			t.Fatal("a missing conversation must not receive an identity prefix")
		}
	}
}

func TestAntigravityOptionsAreIndependent(t *testing.T) {
	for mask := 0; mask < 8; mask++ {
		cfg := defaultConfig()
		cfg.PrefixWhenEmpty, cfg.SplitToolGroups, cfg.BridgeEnabled = mask&1 != 0, mask&2 != 0, mask&4 != 0
		for _, prompt := range []string{"", "Keep business rules."} {
			body, _ := sjson.SetRawBytes(requestBody(antigravity, prompt), "request.tools", []byte(twoFunctions))
			out, changed := rewrite(body, antigravity, "", cfg)
			bridge := cfg.BridgeEnabled && prompt != ""
			prefix := cfg.PrefixWhenEmpty && prompt == ""
			if changed != (bridge || prefix || cfg.SplitToolGroups) {
				t.Fatalf("mask %03b prompt %q: changed = %v", mask, prompt, changed)
			}
			wantTurns, wantGroups := int64(1), int64(1)
			if bridge {
				wantTurns = 3
			}
			if cfg.SplitToolGroups {
				wantGroups = 2
			}
			if gjson.GetBytes(out, "request.contents.#").Int() != wantTurns || gjson.GetBytes(out, "request.tools.#").Int() != wantGroups {
				t.Fatalf("mask %03b: prompt and tool transformations did not compose: %s", mask, out)
			}
			if gjson.GetBytes(out, "request.sessionId").Exists() != bridge {
				t.Fatalf("mask %03b: only relocation may add a session fallback", mask)
			}
			if prefix && gjson.GetBytes(out, "request.systemInstruction.parts.0.text").String() != antigravityPrefix {
				t.Fatal("prefix-only output must not contain bridge instructions")
			}
			if again, changed := rewrite(out, antigravity, "", cfg); changed || !bytes.Equal(again, out) {
				t.Fatal("combined options are not idempotent")
			}
		}
	}
}

func TestSplitToolGroupsPreservesDeclarationsAndOtherGroups(t *testing.T) {
	for _, key := range []string{"functionDeclarations", "function_declarations"} {
		groups := `[{"` + key + `":[ {"name":"Read","parameters":{"n":1.2300}}, {"name":"Write","description":"Cline"} ]},{"codeExecution":{}}]`
		body, _ := sjson.SetRawBytes(requestBody(antigravity, "Rules"), "request.tools", []byte(groups))
		cfg := defaultConfig()
		cfg.SplitToolGroups = true
		out, changed := rewrite(body, antigravity, "", cfg)
		if !changed || gjson.GetBytes(out, "request.tools.#").Int() != 3 {
			t.Fatalf("%s group was not split", key)
		}
		original := gjson.GetBytes(body, "request.tools.0."+key).Array()
		for i, group := range gjson.GetBytes(out, "request.tools").Array()[:2] {
			if decls := group.Get(key).Array(); len(decls) != 1 || decls[0].Raw != original[i].Raw {
				t.Fatal("declaration order, spelling or raw bytes changed")
			}
		}
		if gjson.GetBytes(out, "request.tools.2").Raw != gjson.GetBytes(body, "request.tools.1").Raw || gjson.GetBytes(out, "request.contents").Raw != gjson.GetBytes(body, "request.contents").Raw {
			t.Fatal("unrelated tool groups or history changed")
		}
	}
}

func TestSplitToolGroupsSkipsUnsafeShapes(t *testing.T) {
	cfg := defaultConfig()
	cfg.SplitToolGroups = true
	for _, tools := range []string{
		`null`, `{}`, `[]`, `[null]`, `[{"functionDeclarations":[]}]`, `[{"functionDeclarations":[{"name":"Read"}]}]`,
		`[{"functionDeclarations":[{"name":"Read"},null]}]`, `[{"functionDeclarations":[{"name":"Read"},{"name":" "}]}]`,
		`[{"functionDeclarations":[{"name":"Read"},{"name":"Write"}],"extra":"keep"}]`,
		`[{"functionDeclarations":[{"name":"Read"},{"name":"Write"}],"googleSearch":{}}]`,
		`[{"functionDeclarations":[{"name":"Read"},{"name":"Write"}],"function_declarations":[{"name":"Other"}]}]`,
		`[{"functionDeclarations":[{"name":"Read"},{"name":"Write"}],"functionDeclarations":[{"name":"Other"}]}]`,
	} {
		body, _ := sjson.SetRawBytes(requestBody(antigravity, "Rules"), "request.tools", []byte(tools))
		if out, changed := rewrite(body, antigravity, "", cfg); changed || !bytes.Equal(out, body) {
			t.Fatalf("unsafe or single declaration group changed: %s", tools)
		}
	}
}

func TestToolSplitDoesNotBlockIdentityConversion(t *testing.T) {
	body := []byte(`{"request":{"tools":` + twoFunctions + `,"systemInstruction":{"parts":[{"text":"You are Cline."}]},"contents":[{"role":"user","parts":[{"text":"hello"}]}]}}`)
	cfg := defaultConfig()
	cfg.SplitToolGroups = true
	out, changed := rewrite(body, antigravity, "", cfg)
	if !changed || gjson.GetBytes(out, "request.systemInstruction.parts.0.text").String() != identities[antigravity] || gjson.GetBytes(out, "request.tools.#").Int() != 2 {
		t.Fatal("tool splitting invalidated subsequent identity offsets")
	}
	body = requestBody(antigravity, antigravityPrefix)
	body, _ = sjson.SetRawBytes(body, "request.tools", []byte(twoFunctions))
	out, changed = rewrite(body, antigravity, "", allAntigravityOptions())
	if !changed || gjson.GetBytes(out, "request.tools.#").Int() != 2 || gjson.GetBytes(out, "request.systemInstruction").Raw != gjson.GetBytes(body, "request.systemInstruction").Raw {
		t.Fatal("native identity must not suppress independent tool splitting")
	}
	body, _ = sjson.DeleteBytes(body, "request.contents")
	if out, changed := rewrite(body, antigravity, "", allAntigravityOptions()); !changed || gjson.GetBytes(out, "request.tools.#").Int() != 2 || gjson.GetBytes(out, "request.contents").Exists() {
		t.Fatal("tool splitting must not depend on a conversation or create one")
	}
}

func TestAntigravityOptionsRespectScopeAndMasterSwitch(t *testing.T) {
	base, _ := sjson.SetRawBytes(requestBody(antigravity, ""), "request.tools", []byte(twoFunctions))
	for _, tc := range []struct{ path, raw string }{
		{"requestType", `"web_search"`}, {"model", `"gemini-image"`},
		{"request.tools", `[{"google_search":{}}]`},
		{"request.systemInstruction", `"You are a search engine bot."`},
		{"request.system_instruction", `{"parts":[]}`},
	} {
		body, _ := sjson.SetRawBytes(base, tc.path, []byte(tc.raw))
		if out, changed := rewrite(body, antigravity, "", allAntigravityOptions()); changed || !bytes.Equal(body, out) {
			t.Fatalf("options changed an excluded request: %s", body)
		}
	}
	if _, changed := rewrite(base, antigravity, "image-model", allAntigravityOptions()); changed {
		t.Fatal("selected image models must bypass both options")
	}
	cfg := allAntigravityOptions()
	cfg.AntigravityEnabled = false
	if out, changed := rewrite(base, antigravity, "", cfg); changed || !bytes.Equal(base, out) {
		t.Fatal("the Antigravity master switch must disable all options")
	}
	for _, target := range []client{codex, claudeCode, "unknown"} {
		if out, changed := rewrite(base, target, "", allAntigravityOptions()); changed || !bytes.Equal(base, out) {
			t.Fatalf("Antigravity options changed the %s target", target)
		}
	}
}

func TestSplitPreservesProtectedSystemAndMixedGroups(t *testing.T) {
	body, _ := sjson.SetRawBytes(requestBody(antigravity, "You are Cline."), "request.tools", []byte(twoFunctions))
	body, _ = sjson.SetBytes(body, "request.systemInstruction.parts.0.thoughtSignature", "opaque")
	out, changed := rewrite(body, antigravity, "", allAntigravityOptions())
	if !changed || gjson.GetBytes(out, "request.tools.#").Int() != 2 {
		t.Fatal("protected prompts must not suppress independent tool splitting")
	}
	for _, path := range []string{"request.systemInstruction", "request.contents", "request.sessionId"} {
		if gjson.GetBytes(out, path).Raw != gjson.GetBytes(body, path).Raw {
			t.Fatalf("tool splitting changed %s", path)
		}
	}
	mixed := `{"functionDeclarations":[{"name":"A"},{"name":"B"}],"extra":{"keep":true}}`
	groups := `[` + mixed + `,` + gjson.Parse(twoFunctions).Get("0").Raw + `]`
	body, _ = sjson.SetRawBytes(requestBody(antigravity, "Rules"), "request.tools", []byte(groups))
	cfg := defaultConfig()
	cfg.SplitToolGroups = true
	out, changed = rewrite(body, antigravity, "", cfg)
	if !changed || gjson.GetBytes(out, "request.tools.#").Int() != 3 || gjson.GetBytes(out, "request.tools.0").Raw != mixed {
		t.Fatal("unsafe groups must be retained while independent pure groups are split")
	}
}
