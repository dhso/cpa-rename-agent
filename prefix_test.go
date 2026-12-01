package main

import (
	"bytes"
	"strings"
	"testing"

	"github.com/tidwall/gjson"
	"github.com/tidwall/sjson"
)

func TestPrefixAndBridgeSwitchesThreeTargets(t *testing.T) {
	for _, target := range []struct {
		client  client
		history string
	}{{codex, "input"}, {antigravity, "request.contents"}, {claudeCode, "messages"}} {
		for mask := 0; mask < 4; mask++ {
			cfg := defaultConfig()
			cfg.BridgeEnabled, cfg.PrefixWhenEmpty = mask&1 != 0, mask&2 != 0
			for _, prompt := range []string{"Keep rules.", "", interleavedThinkingHint} {
				body := requestBody(target.client, prompt)
				original := bytes.Clone(body)
				out, changed := rewrite(body, target.client, "", cfg)
				business := prompt == "Keep rules."
				want := cfg.PrefixWhenEmpty
				if business {
					want = cfg.BridgeEnabled
				}
				if changed != want || !bytes.Equal(body, original) || (!changed && !bytes.Equal(out, body)) {
					t.Fatalf("%s mask %02b prompt %q: changed=%v, want %v", target.client, mask, prompt, changed, want)
				}
				if changed {
					fields := instructionFields(gjson.ParseBytes(out), target.client)
					if len(fields) == 0 || !nativeIdentity(fields[0].text, target.client) || strings.Contains(fields[0].text, bridgeNotice(target.client)) != business {
						t.Fatal("identity prefix or bridge explanation is incorrect")
					}
					turns := gjson.GetBytes(out, target.history).Array()
					wantTurns := 1
					if business {
						wantTurns = 3
					}
					if len(turns) != wantTurns || turns[len(turns)-1].Raw != gjson.GetBytes(body, target.history+".0").Raw {
						t.Fatal("prefixing must not insert synthetic turns or change original history")
					}
					if !business && gjson.GetBytes(out, "request.sessionId").Exists() {
						t.Fatal("prefixing must not create a session ID")
					}
				}
				if again, changed := rewrite(out, target.client, "", cfg); changed || !bytes.Equal(again, out) {
					t.Fatal("independent bridge/prefix options must be idempotent")
				}
			}
		}
	}
}

func TestPrefixEmptyInstructionShapes(t *testing.T) {
	cfg := defaultConfig()
	cfg.PrefixWhenEmpty = true
	for _, target := range []struct {
		client          client
		system, history string
	}{{codex, "instructions", "input"}, {claudeCode, "system", "messages"}} {
		empty := []string{"", `null`, `""`, `" \n\t"`}
		if target.client == claudeCode {
			empty = append(empty, `[]`, `[{"type":"text","text":""}]`)
		}
		for _, value := range empty {
			body := requestBody(target.client, "")
			var err error
			if value == "" {
				body, err = sjson.DeleteBytes(body, target.system)
			} else {
				body, err = sjson.SetRawBytes(body, target.system, []byte(value))
			}
			if err != nil {
				t.Fatal(err)
			}
			out, changed := rewrite(body, target.client, "", cfg)
			fields := instructionFields(gjson.ParseBytes(out), target.client)
			if !changed || len(fields) == 0 || !strings.HasPrefix(fields[0].text, identities[target.client]) || gjson.GetBytes(out, target.history).Raw != gjson.GetBytes(body, target.history).Raw {
				t.Fatalf("%s empty system %s: missing prefix or changed history: %s", target.client, value, out)
			}
		}
	}
	for _, target := range []struct {
		client client
		body   string
	}{
		{codex, `{"instructions":42,"input":[{"role":"user","content":"task"}]}`},
		{codex, `{"input":[{"role":"developer","signature":"opaque","content":""},{"role":"user","content":"task"}]}`},
		{claudeCode, `{"system":[{"type":"text","text":"","signature":null}],"messages":[{"role":"user","content":"task"}]}`},
		{claudeCode, `{"system":[{"type":"text","text":"","extra":true}],"messages":[{"role":"user","content":"task"}]}`},
		{claudeCode, `{"system":[{"type":"image","text":""}],"messages":[{"role":"user","content":"task"}]}`},
		{codex, `{"input":[]}`}, {claudeCode, `{"messages":[]}`},
	} {
		if out, changed := rewrite([]byte(target.body), target.client, "", cfg); changed || string(out) != target.body {
			t.Fatalf("prefixing changed a protected or unsupported request: %s", out)
		}
	}
}
