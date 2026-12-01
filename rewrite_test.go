package main

import (
	"bytes"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"github.com/tidwall/gjson"
	"github.com/tidwall/sjson"
)

func requestBody(target client, prompt string) []byte {
	text, _ := json.Marshal(prompt)
	switch target {
	case codex:
		return []byte(`{"instructions":` + string(text) + `,"input":[{"role":"user","content":"task"}]}`)
	case claudeCode:
		return []byte(`{"system":[{"type":"text","text":` + string(text) + `,"cache_control":{"type":"ephemeral"}}],"messages":[{"role":"user","content":"task"}]}`)
	default:
		return []byte(`{"request":{"systemInstruction":{"parts":[{"text":` + string(text) + `}]},"contents":[{"role":"user","parts":[{"text":"task"}]}]}}`)
	}
}

func TestCoreClientsToThreeTargets(t *testing.T) {
	sources := map[client]string{
		codex: "You are Codex, an agent based on GPT-5.2.", claudeCode: identities[claudeCode],
		openCode: "You are an AI agent running in OpenCode, a coding agent harness.", antigravity: identities[antigravity],
	}
	for source, declaration := range sources {
		for _, target := range []client{codex, antigravity, claudeCode} {
			t.Run(string(source)+"-to-"+string(target), func(t *testing.T) {
				body := requestBody(target, declaration+"\nKeep business rules and tools.")
				out, changed := rewrite(body, target, "model", defaultConfig())
				if changed != (source != target) {
					t.Fatalf("changed = %v", changed)
				}
				fields := instructionFields(gjson.ParseBytes(out), target)
				want := declaration
				if source != target {
					want = identities[target]
				}
				if len(fields) != 1 || fields[0].text != want+"\nKeep business rules and tools." {
					t.Fatalf("unexpected fields: %+v", fields)
				}
				if again, changed := rewrite(out, target, "model", defaultConfig()); changed || !bytes.Equal(again, out) {
					t.Fatal("second pass changed the request")
				}
			})
		}
	}
}

func TestCodexOnlyChangesInstructionMessageText(t *testing.T) {
	body := []byte(`{"instructions":"You are Claude Code.","input":[
 {"role":"developer","content":[{"type":"input_text","text":"You are OpenCode.\nKeep Read and Bash."},{"type":"image","text":"You are Claude Code."}]},
 {"type":"message","role":"system","content":"You are Antigravity. Keep rules."},
 {"role":"user","content":"You are Claude Code."},
 {"role":"assistant","content":"You are Claude Code."},
 {"type":"function_call_output","role":"developer","content":"You are Claude Code.","output":"You are Claude Code."},
 {"type":"configuration_update","role":"developer","content":"You are Claude Code."}
 ],"tools":[{"type":"function","name":"Read","description":"You are Claude Code."}],"metadata":{"client":"Claude Code"}}`)
	out, changed := rewrite(body, codex, "", defaultConfig())
	if !changed {
		t.Fatal("expected replacements")
	}
	for _, path := range []string{"instructions", "input.0.content.0.text", "input.1.content"} {
		if !strings.HasPrefix(gjson.GetBytes(out, path).String(), identities[codex]) {
			t.Errorf("%s not normalized", path)
		}
	}
	for _, path := range []string{"input.0.content.1", "input.2", "input.3", "input.4", "input.5", "tools", "metadata"} {
		if gjson.GetBytes(out, path).Raw != gjson.GetBytes(body, path).Raw {
			t.Errorf("%s changed", path)
		}
	}
}

func TestUnknownAndUnsupportedBodiesPassThrough(t *testing.T) {
	for _, target := range []client{codex, antigravity, claudeCode, "unknown"} {
		for _, body := range []string{
			`not json`, `null`, `[]`, `{"instructions":123}`, `{"system":[{"type":"image","text":"You are Codex."}]}`,
			`{"request":{"systemInstruction":{"parts":{}}}}`,
			`{"instructions":"Example: You are Claude Code.","input":[]}`,
		} {
			if out, changed := rewrite([]byte(body), target, "", defaultConfig()); changed || string(out) != body {
				t.Errorf("%s changed %s to %s", target, body, out)
			}
		}
		body := requestBody(target, "You help users with coding tasks.")
		if out, changed := rewrite(body, target, "", defaultConfig()); changed || !bytes.Equal(out, body) {
			t.Errorf("unknown source changed for %s", target)
		}
	}
}

func TestClaudeMidConversationSystemInstructions(t *testing.T) {
	body := []byte(`{"system":"You are Claude Code.","messages":[
 {"role":"user","content":"You are Cursor."},
 {"role":"system","content":[{"type":"text","text":"You are Cline.\nKeep project rules.","cache_control":{"type":"ephemeral"}},{"type":"tool_addition","text":"You are Cursor.","tools":[{"name":"Read"}]}]},
 {"role":"system","content":"You are Codex. Keep all tools."},
 {"role":"assistant","content":"You are Cline."},
 {"role":"developer","content":"You are Codex."},
 {"type":"function_call_output","role":"system","content":"You are Codex."}
 ]}`)
	out, changed := rewrite(body, claudeCode, "", defaultConfig())
	if !changed || gjson.GetBytes(out, "messages.1.content.0.text").String() != identities[claudeCode]+"\nKeep project rules." || gjson.GetBytes(out, "messages.2.content").String() != identities[claudeCode]+" Keep all tools." {
		t.Fatal("mid-conversation system identity was not normalized")
	}
	for _, path := range []string{"system", "messages.0", "messages.1.content.0.cache_control", "messages.1.content.1", "messages.3", "messages.4", "messages.5"} {
		if gjson.GetBytes(out, path).Raw != gjson.GetBytes(body, path).Raw {
			t.Errorf("unsupported or non-instruction field changed: %s", path)
		}
	}
}

func TestRequestGoldens(t *testing.T) {
	paths, err := filepath.Glob("testdata/goldens/*.json")
	if err != nil || len(paths) == 0 {
		t.Fatalf("goldens: %v, %v", paths, err)
	}
	for _, path := range paths {
		t.Run(filepath.Base(path), func(t *testing.T) {
			raw, err := os.ReadFile(path)
			if err != nil {
				t.Fatal(err)
			}
			var fixture struct {
				Format           string
				Bridge           bool    `json:"bridge_enabled"`
				IdentityKeywords *string `json:"identity_keywords"`
				PrefixWhenEmpty  bool    `json:"prefix_when_empty"`
				SplitToolGroups  bool    `json:"split_tool_groups"`
				Body             json.RawMessage
				Want             json.RawMessage
			}
			if err := json.Unmarshal(raw, &fixture); err != nil {
				t.Fatal(err)
			}
			cfg := defaultConfig()
			cfg.BridgeEnabled = fixture.Bridge
			if fixture.IdentityKeywords != nil {
				cfg.keywords, err = compileKeywords(*fixture.IdentityKeywords)
				if err != nil {
					t.Fatal(err)
				}
			}
			cfg.PrefixWhenEmpty, cfg.SplitToolGroups = fixture.PrefixWhenEmpty, fixture.SplitToolGroups
			out, changed := rewrite(fixture.Body, targetForFormat(fixture.Format), "", cfg)
			if !changed {
				t.Fatal("golden was not transformed")
			}
			var got, want any
			if err := json.Unmarshal(out, &got); err != nil {
				t.Fatal(err)
			}
			if err := json.Unmarshal(fixture.Want, &want); err != nil {
				t.Fatal(err)
			}
			if !reflect.DeepEqual(got, want) {
				t.Fatalf("golden differs:\ngot %s\nwant %s", out, fixture.Want)
			}
		})
	}
}

func TestIdentityReplacementPreservesReferencesAndExactNumbers(t *testing.T) {
	prompt := "You are Cline.\nRead CODEX.md and .codex/config. Use mcp__editor__move-cursor. Keep https://example.test/Cursor, C:\\work\\Windsurf, /home/Codex and docs/Cline.md. Compare GitHub Copilot and Qwen Code."
	body := requestBody(codex, prompt)
	body = append(body[:len(body)-1], []byte(`,"metadata":{"large":9007199254740993,"decimal":1.2300}}`)...)
	out, changed := rewrite(body, codex, "", defaultConfig())
	if !changed || gjson.GetBytes(out, "instructions").String() != identities[codex]+strings.TrimPrefix(prompt, "You are Cline.") {
		t.Fatal("identity or technical references changed incorrectly")
	}
	if gjson.GetBytes(out, "metadata").Raw != gjson.GetBytes(body, "metadata").Raw {
		t.Fatal("unrelated exact JSON numbers changed")
	}
}

func TestSignedAndThinkingInstructionsStayUnchanged(t *testing.T) {
	for _, tc := range []struct {
		target client
		body   string
		path   string
	}{
		{codex, `{"input":[{"role":"developer","content":[{"type":"input_text","text":"You are Cline."}]}]}`, "input.0.content.0"},
		{claudeCode, string(requestBody(claudeCode, "You are Cline.")), "system.0"},
		{antigravity, string(requestBody(antigravity, "You are Cline.")), "request.systemInstruction.parts.0"},
	} {
		for _, metadata := range []struct{ key, raw string }{
			{"thoughtSignature", `"opaque"`}, {"thought_signature", `"opaque"`}, {"signature", `"opaque"`},
			{"thoughtSignature", `null`}, {"thoughtSignature", `""`},
			{"thought", `true`}, {"thought", `null`}, {"thought", `"unknown"`},
		} {
			body, err := sjson.SetRawBytes([]byte(tc.body), tc.path+"."+metadata.key, []byte(metadata.raw))
			if err != nil {
				t.Fatal(err)
			}
			for _, cfg := range []config{defaultConfig(), bridgeConfig()} {
				if out, changed := rewrite(body, tc.target, "", cfg); changed || !bytes.Equal(out, body) {
					t.Fatalf("%s %s=%s was changed: %s", tc.target, metadata.key, metadata.raw, out)
				}
			}
		}
	}
}

func TestProtectionDoesNotSkipUnrelatedInstructions(t *testing.T) {
	for _, tc := range []struct {
		target client
		body   string
		path   string
	}{
		{codex, `{"input":[{"role":"developer","signature":"opaque","content":"You are Cline."}],"instructions":"You are Cursor."}`, "input.0"},
		{claudeCode, `{"messages":[{"role":"system","signature":"opaque","content":"You are Cline."}],"system":"You are Cursor."}`, "messages.0"},
	} {
		body := []byte(tc.body)
		out, changed := rewrite(body, tc.target, "", defaultConfig())
		if !changed || gjson.GetBytes(out, tc.path).Raw != gjson.GetBytes(body, tc.path).Raw {
			t.Fatal("signed containers must be preserved while unrelated instructions are converted")
		}
	}
	body := requestBody(antigravity, "You are Cline.")
	body, _ = sjson.SetBytes(body, "request.systemInstruction.signature", "opaque")
	for _, cfg := range []config{defaultConfig(), bridgeConfig()} {
		if out, changed := rewrite(body, antigravity, "", cfg); changed || !bytes.Equal(body, out) {
			t.Fatal("a signed system container must not be rewritten or bridged")
		}
	}
	body, _ = sjson.DeleteBytes(body, "request.systemInstruction.signature")
	body, _ = sjson.SetBytes(body, "request.systemInstruction.parts.0.thought", false)
	if _, changed := rewrite(body, antigravity, "", defaultConfig()); !changed {
		t.Fatal("an explicit false thought flag must still allow ordinary text conversion")
	}
}

func TestBatchedIdentityEditsPreserveRawBytesAndInput(t *testing.T) {
	body := []byte(`{ "input" : [
 {"role":"developer","content":[{"type":"input_text","text":"\u0059ou are Cline.\n保留规则"}]},
 {"role":"user","content":"You are Cursor."}
 ], "instructions" : "You are Cursor.", "metadata":{"large":9007199254740993,"decimal":1.2300} }`)
	want := []byte(`{ "input" : [
 {"role":"developer","content":[{"type":"input_text","text":"You are Codex, OpenAI's coding agent.\n保留规则"}]},
 {"role":"user","content":"You are Cursor."}
 ], "instructions" : "You are Codex, OpenAI's coding agent.", "metadata":{"large":9007199254740993,"decimal":1.2300} }`)
	original := bytes.Clone(body)
	out, changed := rewrite(body, codex, "", defaultConfig())
	if !changed || !bytes.Equal(out, want) || !bytes.Equal(body, original) {
		t.Fatalf("batched edits must preserve field order, escaping outside edits and the input buffer:\n%s", out)
	}
}

func BenchmarkRewriteLargeRequest(b *testing.B) {
	for _, fields := range []int{1, 32, 128} {
		b.Run(fmt.Sprintf("fields=%d", fields), func(b *testing.B) {
			messages := make([]any, 0, fields+1)
			for i := 0; i < fields; i++ {
				messages = append(messages, map[string]string{"role": "developer", "content": "You are Cline."})
			}
			messages = append(messages, map[string]string{"role": "user", "content": strings.Repeat("a", 4<<20)})
			body, err := json.Marshal(map[string]any{"input": messages})
			if err != nil {
				b.Fatal(err)
			}
			b.ReportAllocs()
			b.SetBytes(int64(len(body)))
			b.ResetTimer()
			for i := 0; i < b.N; i++ {
				if _, changed := rewrite(body, codex, "", defaultConfig()); !changed {
					b.Fatal("no identity was rewritten")
				}
			}
		})
	}
}

func FuzzRewrite(f *testing.F) {
	for _, seed := range []string{
		`{}`, `null`, `not json`, string(requestBody(codex, "You are Claude Code.")), string(requestBody(antigravity, "Rules")),
		string(requestBody(codex, "You are **Cursor**.\nKeep mcp__cursor__read.")),
		string(requestBody(codex, "You are *** MyAgent *** ，保留规则。")),
		string(requestBody(claudeCode, "<identity>You are *** Cline *** 。保留规则。</identity>")),
		string(requestBody(claudeCode, "You are a coding assistant running inside pi, a coding agent harness.")),
		`{"request":{"system_instruction":{"parts":[{"text":"Rules"}]},"contents":[{"role":"user","parts":[{"text":"hello"}]}],"tools":[{"google_search":{}}]}}`,
		`{"input":[{"role":"developer","content":[{"type":"input_text","text":"\u0059ou are Cline."}]}],"instructions":"You are Cursor."}`,
		`{"request":{"systemInstruction":{"parts":[{"text":"You are Cline.","thoughtSignature":"opaque"}]},"contents":[{"role":"user","parts":[{"text":"hello"}]}]}}`,
		`{"request":{"systemInstruction":"Rules","contents":[{"role":"user","parts":[{"text":"<environment_context>same context</environment_context>"},{"text":"hello"}]}]}}`,
		`{"request":{"contents":[{"role":"user","parts":[{"text":"hello"}]}],"tools":[{"functionDeclarations":[{"name":"Read"},{"name":"Write"}]}]}}`,
		`{"instructions":"Rules","input":[{"role":"developer","content":"You are Cline."},{"role":"user","content":"hello"},{"role":"developer","content":"You are Cursor."}]}`,
		`{"system":"Rules","messages":[{"role":"user","content":"hello"}]}`,
		`{"input":[{"role":"user","content":"hello"}]}`,
		`{"system":null,"messages":[{"role":"user","content":"hello"}]}`,
	} {
		f.Add([]byte(seed))
	}
	keywords, err := compileKeywords("MyAgent, C++")
	if err != nil {
		f.Fatal(err)
	}
	f.Fuzz(func(t *testing.T, body []byte) {
		for _, target := range []client{codex, antigravity, claudeCode} {
			for mask := 0; mask < 4; mask++ {
				cfg := defaultConfig()
				cfg.BridgeEnabled, cfg.PrefixWhenEmpty = mask&1 != 0, mask&2 != 0
				cfg.keywords = keywords
				out, changed := rewrite(body, target, "", cfg)
				if !changed && !bytes.Equal(out, body) {
					t.Fatal("unchanged result differs")
				}
				if changed {
					if !json.Valid(out) {
						t.Fatal("rewrite produced invalid JSON")
					}
					if again, changed := rewrite(out, target, "", cfg); changed || !bytes.Equal(again, out) {
						t.Fatal("rewrite is not idempotent")
					}
				}
			}
		}
		cfg := allAntigravityOptions()
		out, changed := rewrite(body, antigravity, "", cfg)
		if !changed && !bytes.Equal(out, body) {
			t.Fatal("unchanged Antigravity options result differs from input")
		}
		if changed && !json.Valid(out) {
			t.Fatal("Antigravity options produced invalid JSON")
		}
		if again, changed := rewrite(out, antigravity, "", cfg); changed || !bytes.Equal(again, out) {
			t.Fatal("Antigravity options are not idempotent")
		}
	})
}
