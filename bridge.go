package main

import (
	"strings"

	"github.com/tidwall/gjson"
	"github.com/tidwall/sjson"
)

type bridgePrompt struct {
	moved, retained  []string
	nonempty, native bool
}

func bridgeNotice(target client) string {
	return strings.Replace(bridgeInstructions, "Antigravity", targetName(target), 1)
}

func bridgePrefix(target client, moved bool) string {
	prefix := identities[target]
	if target == antigravity {
		prefix = antigravityPrefix
	}
	if moved {
		if !strings.HasSuffix(prefix, "\n") {
			prefix += "\n\n"
		}
		prefix += bridgeNotice(target)
	}
	return prefix
}

func contentTextPart(kind, text string) []byte {
	part := textPart(text)
	if kind != "" {
		part, _ = sjson.SetBytes(part, "type", kind)
	}
	return part
}

func onlyFields(value gjson.Result, allowed ...string) bool {
	if !value.IsObject() {
		return false
	}
	valid := true
	seen := map[string]bool{}
	value.ForEach(func(key, _ gjson.Result) bool {
		name := key.String()
		valid = !seen[name]
		seen[name] = true
		if valid {
			valid = false
			for _, field := range allowed {
				valid = valid || name == field
			}
		}
		return valid
	})
	return valid
}

func splitThinkingHint(text string) (string, bool) {
	var moved []string
	found := false
	for _, paragraph := range strings.Split(text, "\n\n") {
		if strings.TrimSpace(paragraph) == interleavedThinkingHint {
			found = true
		} else {
			moved = append(moved, paragraph)
		}
	}
	return strings.Join(moved, "\n\n"), found
}

func (prompt *bridgePrompt) add(part gjson.Result, kind string, target client, cfg config) bool {
	allowed := []string{"text"}
	if kind != "" {
		allowed = append(allowed, "type")
		if target == claudeCode {
			allowed = append(allowed, "cache_control")
		}
		if part.Get("type").String() != kind {
			return false
		}
	}
	text := part.Get("text")
	if text.Type != gjson.String || !onlyFields(part, allowed...) {
		return false
	}
	moved, hint := splitThinkingHint(text.String())
	if hint {
		retained := contentTextPart(kind, interleavedThinkingHint)
		if strings.TrimSpace(moved) == "" {
			var err error
			retained, err = sjson.SetBytes([]byte(part.Raw), "text", interleavedThinkingHint)
			if err != nil {
				return false
			}
		}
		prompt.retained = append(prompt.retained, string(retained))
		if strings.TrimSpace(moved) == "" {
			return true
		}
	}
	if strings.TrimSpace(moved) != "" {
		if !prompt.nonempty {
			prompt.native = nativeIdentity(moved, target)
		}
		prompt.nonempty = true
	}
	moved = normalizeIdentity(moved, target, cfg)
	raw := part.Raw
	if moved != text.String() {
		out, err := sjson.SetBytes([]byte(raw), "text", moved)
		if err != nil {
			return false
		}
		raw = string(out)
	}
	prompt.moved = append(prompt.moved, raw)
	return true
}

func (prompt *bridgePrompt) content(value gjson.Result, kind string, target client, cfg config) bool {
	switch {
	case !value.Exists() || value.Type == gjson.Null:
		return true
	case value.Type == gjson.String:
		return prompt.add(gjson.ParseBytes(contentTextPart(kind, value.String())), kind, target, cfg)
	case value.IsArray():
		for _, part := range value.Array() {
			if !prompt.add(part, kind, target, cfg) {
				return false
			}
		}
		return true
	default:
		return false
	}
}

func instructionMessage(item gjson.Result, target client) bool {
	if kind := item.Get("type"); kind.Exists() && kind.String() != "message" {
		return false
	}
	role := item.Get("role").String()
	return role == "system" || (target == codex && role == "developer")
}

func bridgeInstructionsRequest(body []byte, root gjson.Result, target client, cfg config) ([]byte, bool) {
	systemKey, historyKey, kind := "system", "messages", "text"
	if target == codex {
		systemKey, historyKey, kind = "instructions", "input", "input_text"
	}
	history := root.Get(historyKey)
	var turns []gjson.Result
	if target == codex && history.Type == gjson.String && strings.TrimSpace(history.String()) != "" {
		turns = []gjson.Result{gjson.Parse(`{"role":"user","content":` + history.Raw + `}`)}
	} else if history.IsArray() {
		turns = history.Array()
	}
	if len(turns) == 0 {
		return body, false
	}
	prompt := bridgePrompt{}
	if !prompt.content(root.Get(systemKey), kind, target, cfg) {
		return body, false
	}
	leading := 0
	for leading < len(turns) && instructionMessage(turns[leading], target) {
		item := turns[leading]
		if !onlyFields(item, "type", "role", "content") || !prompt.content(item.Get("content"), kind, target, cfg) {
			return body, false
		}
		leading++
	}
	if prompt.native || leading == len(turns) {
		return body, false
	}
	if (prompt.nonempty && !cfg.BridgeEnabled) || (!prompt.nonempty && !cfg.PrefixWhenEmpty) {
		return body, false
	}
	parts := append([]string{string(contentTextPart(kind, bridgePrefix(target, prompt.nonempty)))}, prompt.retained...)
	if !prompt.nonempty {
		parts = append(parts, prompt.moved...)
	}
	var out []byte
	var err error
	if target == codex {
		texts := make([]string, 0, len(parts))
		for _, part := range parts {
			texts = append(texts, gjson.Get(part, "text").String())
		}
		out, err = sjson.SetBytes(body, systemKey, strings.Join(texts, "\n\n"))
	} else {
		out, err = sjson.SetRawBytes(body, systemKey, rawArray(parts))
	}
	if err != nil {
		return body, false
	}
	if !prompt.nonempty && leading == 0 {
		return out, true
	}
	ackKind := kind
	if target == codex {
		ackKind = "output_text"
	}
	var messages []string
	if prompt.nonempty {
		messages = []string{
			`{"role":"user","content":` + string(rawArray(prompt.moved)) + `}`,
			`{"role":"assistant","content":[` + string(contentTextPart(ackKind, bridgeAcknowledgment)) + `]}`,
		}
	}
	for _, turn := range turns[leading:] {
		messages = append(messages, turn.Raw)
	}
	out, err = sjson.SetRawBytes(out, historyKey, rawArray(messages))
	if err != nil {
		return body, false
	}
	return out, true
}
