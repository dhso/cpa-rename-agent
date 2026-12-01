package main

import (
	"encoding/json"
	"fmt"
	"sync"
	"testing"

	"github.com/router-for-me/CLIProxyAPI/v8/sdk/pluginabi"
	"github.com/router-for-me/CLIProxyAPI/v8/sdk/pluginapi"
	"github.com/tidwall/gjson"
)

func lifecycle(t *testing.T, yaml string) []byte {
	t.Helper()
	raw, err := json.Marshal(map[string]any{"config_yaml": []byte(yaml)})
	if err != nil {
		t.Fatal(err)
	}
	return raw
}

func normalize(t *testing.T, to string, body []byte) []byte {
	t.Helper()
	req, err := json.Marshal(pluginapi.RequestTransformRequest{FromFormat: "openai", ToFormat: to, Body: body})
	if err != nil {
		t.Fatal(err)
	}
	raw, err := handleMethod(pluginabi.MethodRequestNormalize, req)
	if err != nil {
		t.Fatal(err)
	}
	var env pluginabi.Envelope
	if err := json.Unmarshal(raw, &env); err != nil || !env.OK {
		t.Fatalf("bad envelope %s (%v)", raw, err)
	}
	var resp pluginapi.PayloadResponse
	if err := json.Unmarshal(env.Result, &resp); err != nil {
		t.Fatal(err)
	}
	return resp.Body
}

func TestNormalizeEndToEnd(t *testing.T) {
	t.Cleanup(func() { current.Store(nil) })
	for _, format := range []string{"codex", "CODEX", "claude", "antigravity"} {
		target := targetForFormat(format)
		if got := normalize(t, format, requestBody(target, "You are OpenCode.\nKeep tools.")); len(got) == 0 {
			t.Fatalf("%s not rewritten", format)
		}
	}
	for _, format := range []string{"openai", "gemini", "unknown"} {
		if got := normalize(t, format, requestBody(codex, "You are OpenCode.")); len(got) != 0 {
			t.Errorf("unsupported %s rewritten", format)
		}
	}
	if got := normalize(t, "codex", []byte("not json")); len(got) != 0 {
		t.Fatal("invalid body rewritten")
	}
	if _, err := normalizeRequest([]byte(`{"Body":42}`)); err == nil {
		t.Fatal("malformed envelope accepted")
	}
	if err := configure(lifecycle(t, "bridge_enabled: true")); err != nil {
		t.Fatal(err)
	}
	got := normalize(t, "antigravity", requestBody(antigravity, "Short ordinary rules."))
	if gjson.GetBytes(got, "request.contents.#").Int() != 3 {
		t.Fatalf("bridge config not applied: %s", got)
	}
}

func TestConfigureAndRegistration(t *testing.T) {
	t.Cleanup(func() { current.Store(nil) })
	if err := configure(lifecycle(t, "enabled: true\npriority: 10\nbridge_enabled: true")); err != nil {
		t.Fatal(err)
	}
	for _, bad := range [][]byte{[]byte(`{`), []byte(`{"config_yaml":42}`), lifecycle(t, "bridge_enabled: [x]")} {
		if err := configure(bad); err == nil || !current.Load().BridgeEnabled {
			t.Fatalf("invalid config did not retain last valid state: %s, %v", bad, err)
		}
	}
	raw, err := handleMethod(pluginabi.MethodPluginRegister, nil)
	if err != nil || !gjson.GetBytes(raw, "ok").Bool() {
		t.Fatalf("registration: %s, %v", raw, err)
	}
	if current.Load().BridgeEnabled || !gjson.GetBytes(raw, "result.capabilities.request_normalizer").Bool() {
		t.Fatal("incorrect defaults or capabilities")
	}
	for _, target := range []client{codex, antigravity, claudeCode} {
		if !current.Load().enabled(target) {
			t.Errorf("default target %s is disabled", target)
		}
	}
	if gjson.GetBytes(raw, "result.metadata.Name").String() != pluginID {
		t.Fatal("incorrect plugin ID")
	}
	fields := gjson.GetBytes(raw, "result.metadata.ConfigFields")
	field := fields.Get(`#(Name=="bridge_enabled")`)
	if field.Get("Type").String() != "boolean" || field.Get("Default").Bool() {
		t.Fatalf("incorrect config schema: %s", field.Raw)
	}
	for _, name := range []string{"codex_enabled", "antigravity_enabled", "claude_enabled"} {
		field := fields.Get(`#(Name=="` + name + `")`)
		if field.Get("Type").String() != "boolean" || !field.Get("Default").Bool() {
			t.Errorf("incorrect schema for %s: %s", name, field.Raw)
		}
	}
	for _, method := range []string{pluginabi.MethodPluginQuiesce, pluginabi.MethodPluginShutdown} {
		if raw, err := handleMethod(method, nil); err != nil || !gjson.GetBytes(raw, "ok").Bool() {
			t.Fatalf("%s: %s, %v", method, raw, err)
		}
	}
	if raw, err := handleMethod("nope", nil); err != nil || gjson.GetBytes(raw, "error.code").String() != "unknown_method" {
		t.Fatalf("unknown method: %s, %v", raw, err)
	}
}

func TestIndependentTargetSwitches(t *testing.T) {
	t.Cleanup(func() { current.Store(nil) })
	for mask := 0; mask < 8; mask++ {
		yaml := fmt.Sprintf("codex_enabled: %t\nantigravity_enabled: %t\nclaude_enabled: %t\nbridge_enabled: true", mask&1 != 0, mask&2 != 0, mask&4 != 0)
		if err := configure(lifecycle(t, yaml)); err != nil {
			t.Fatal(err)
		}
		for i, format := range []string{"codex", "antigravity", "claude"} {
			body := requestBody(targetForFormat(format), "You are OpenCode.")
			got := normalize(t, format, body)
			if changed := len(got) > 0; changed != (mask&(1<<i) != 0) {
				t.Fatalf("mask %03b, %s: changed = %v", mask, format, changed)
			}
			if format == "antigravity" && len(got) > 0 && gjson.GetBytes(got, "request.contents.#").Int() != 3 {
				t.Fatal("an enabled Antigravity target did not bridge")
			}
		}
	}
	previous := *current.Load()
	for _, key := range []string{"codex_enabled", "antigravity_enabled", "claude_enabled"} {
		if err := configure(lifecycle(t, key+": [false]")); err == nil || *current.Load() != previous {
			t.Fatalf("invalid %s must retain the complete last config", key)
		}
	}
	if err := configure(lifecycle(t, "codex_enabled: false")); err != nil {
		t.Fatal(err)
	}
	if err := configure(nil); err != nil || *current.Load() != defaultConfig() {
		t.Fatal("omitted config must reset to compatibility defaults")
	}
}

func TestConcurrentReconfiguration(t *testing.T) {
	t.Cleanup(func() { current.Store(nil) })
	on, off := lifecycle(t, "bridge_enabled: true\nidentity_keywords: MyAgent, Cline"), lifecycle(t, "antigravity_enabled: false\nbridge_enabled: true\nidentity_keywords: OtherAgent")
	var workers sync.WaitGroup
	for i := 0; i < 4; i++ {
		workers.Go(func() {
			for n := 0; n < 20; n++ {
				if err := configure(on); err != nil {
					t.Error(err)
				}
				for _, format := range []string{"codex", "antigravity", "claude"} {
					normalize(t, format, requestBody(targetForFormat(format), "You are MyAgent, keep rules."))
				}
				if err := configure(off); err != nil {
					t.Error(err)
				}
			}
		})
	}
	workers.Wait()
}

func TestAntigravityOptionConfiguration(t *testing.T) {
	t.Cleanup(func() { current.Store(nil) })
	if err := configure(lifecycle(t, "prefix_when_empty: true\nsplit_tool_groups: true")); err != nil {
		t.Fatal(err)
	}
	previous := *current.Load()
	if !previous.PrefixWhenEmpty || !previous.SplitToolGroups || previous.BridgeEnabled {
		t.Fatal("new options must be independent of bridging")
	}
	for _, key := range []string{"prefix_when_empty", "split_tool_groups"} {
		if err := configure(lifecycle(t, key+": [true]")); err == nil || *current.Load() != previous {
			t.Fatalf("invalid %s must retain the entire last valid config", key)
		}
	}
	raw, err := handleMethod(pluginabi.MethodPluginRegister, nil)
	if err != nil || current.Load().PrefixWhenEmpty || current.Load().SplitToolGroups {
		t.Fatal("omitted options must default to false")
	}
	fields := gjson.GetBytes(raw, "result.metadata.ConfigFields")
	for _, key := range []string{"prefix_when_empty", "split_tool_groups"} {
		field := fields.Get(`#(Name=="` + key + `")`)
		if field.Get("Type").String() != "boolean" || field.Get("Default").Type != gjson.False {
			t.Fatalf("incorrect schema for %s: %s", key, field.Raw)
		}
	}
	if err := configure(lifecycle(t, "prefix_when_empty: true\nsplit_tool_groups: true")); err != nil {
		t.Fatal(err)
	}
	body := []byte(`{"request":{"contents":[{"role":"user","parts":[{"text":"hello"}]}],"tools":` + twoFunctions + `}}`)
	out := normalize(t, "antigravity", body)
	if gjson.GetBytes(out, "request.systemInstruction.parts.0.text").String() != antigravityPrefix || gjson.GetBytes(out, "request.tools.#").Int() != 2 || gjson.GetBytes(out, "request.contents.#").Int() != 1 {
		t.Fatal("lifecycle configuration was not applied end-to-end")
	}
}
