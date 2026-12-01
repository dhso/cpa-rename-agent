package main

import (
	"encoding/json"
	"strings"

	"github.com/tidwall/gjson"
)

type textField struct {
	value gjson.Result
	text  string
}

func instructionFields(root gjson.Result, target client) []textField {
	var fields []textField
	add := func(value gjson.Result) {
		if value.Type == gjson.String {
			fields = append(fields, textField{value, value.String()})
		}
	}
	content := func(value gjson.Result, partType string) {
		if value.Type == gjson.String {
			add(value)
		} else if value.IsArray() {
			for _, part := range value.Array() {
				if part.Get("type").String() == partType && !hasThinkingMetadata(part) {
					add(part.Get("text"))
				}
			}
		}
	}
	messages := func(items gjson.Result, partType string, includeDeveloper bool) {
		if !items.IsArray() {
			return
		}
		for _, item := range items.Array() {
			if kind := item.Get("type"); kind.Exists() && kind.String() != "message" {
				continue
			}
			role := item.Get("role").String()
			if (role == "system" || (includeDeveloper && role == "developer")) && !hasThinkingMetadata(item) {
				content(item.Get("content"), partType)
			}
		}
	}
	switch target {
	case codex:
		add(root.Get("instructions"))
		messages(root.Get("input"), "input_text", true)
	case claudeCode:
		content(root.Get("system"), "text")
		messages(root.Get("messages"), "text", false)
	case antigravity:
		_, sys, ok := antigravitySystemField(root)
		if !ok {
			break
		}
		if sys.Type == gjson.String {
			add(sys)
		} else if parts := sys.Get("parts"); sys.IsObject() && parts.IsArray() {
			for _, part := range parts.Array() {
				if !hasThinkingMetadata(part) {
					add(part.Get("text"))
				}
			}
		}
	}
	return fields
}

func hasThinkingMetadata(value gjson.Result) bool {
	thought := value.Get("thought")
	return (thought.Exists() && thought.Type != gjson.False) ||
		value.Get("thoughtSignature").Exists() || value.Get("thought_signature").Exists() || value.Get("signature").Exists()
}

func antigravitySystemField(root gjson.Result) (string, gjson.Result, bool) {
	path := ""
	var system gjson.Result
	for _, key := range []string{"request.systemInstruction", "request.system_instruction"} {
		if value := root.Get(key); value.Exists() {
			if path != "" {
				return "", gjson.Result{}, false // Two instruction sources have no unambiguous precedence.
			}
			path, system = key, value
		}
	}
	return path, system, path != "" && !hasThinkingMetadata(system)
}

func rewrite(body []byte, target client, model string, cfg config) ([]byte, bool) {
	if !cfg.enabled(target) || !gjson.ValidBytes(body) {
		return body, false
	}
	root := gjson.ParseBytes(body)
	if !root.IsObject() || (target == antigravity && !eligibleAntigravity(root, model)) {
		return body, false
	}
	shaped := false
	if target == antigravity {
		if cfg.SplitToolGroups {
			if out, changed := splitAntigravityToolGroups(body, root); changed {
				body, root, shaped = out, gjson.ParseBytes(out), true
			}
		}
		if cfg.BridgeEnabled {
			if out, changed := bridgeAntigravity(body, root, cfg); changed {
				return out, true
			}
		}
		if cfg.PrefixWhenEmpty {
			if out, changed := prefixAntigravityWhenEmpty(body, root); changed {
				return out, true
			}
		}
	} else if cfg.BridgeEnabled || cfg.PrefixWhenEmpty {
		if out, changed := bridgeInstructionsRequest(body, root, target, cfg); changed {
			out, _ = rewriteIdentities(out, gjson.ParseBytes(out), target, cfg)
			return out, true
		}
	}
	out, changed := rewriteIdentities(body, root, target, cfg)
	return out, shaped || changed
}

func rewriteIdentities(body []byte, root gjson.Result, target client, cfg config) ([]byte, bool) {
	var edits []textEdit
	for _, field := range instructionFields(root, target) {
		text := normalizeIdentity(field.text, target, cfg)
		if text == field.text {
			continue
		}
		replacement, err := json.Marshal(text)
		if err != nil {
			return body, false
		}
		edits = append(edits, textEdit{field.value, replacement})
	}
	return applyTextEdits(body, edits)
}

func eligibleAntigravity(root gjson.Result, model string) bool {
	if root.Get("request.systemInstruction").Exists() && root.Get("request.system_instruction").Exists() {
		return false
	}
	if kind := root.Get("requestType"); kind.Exists() && kind.String() != "agent" {
		return false
	}
	if model == "" {
		model = root.Get("model").String()
	}
	if strings.Contains(strings.ToLower(model), "image") {
		return false
	}
	for _, field := range instructionFields(root, antigravity) {
		if strings.HasPrefix(strings.TrimSpace(field.text), "You are a search engine bot.") {
			return false
		}
	}
	var search, functions bool
	if tools := root.Get("request.tools"); tools.IsArray() {
		for _, tool := range tools.Array() {
			for _, key := range []string{"googleSearch", "googleSearchRetrieval", "google_search", "google_search_retrieval"} {
				search = search || tool.Get(key).Exists()
			}
			for _, key := range []string{"functionDeclarations", "function_declarations"} {
				declarations := tool.Get(key)
				if declarations.IsArray() {
					for _, declaration := range declarations.Array() {
						name := declaration.Get("name")
						functions = functions || (declaration.IsObject() && name.Type == gjson.String && strings.TrimSpace(name.String()) != "")
					}
				}
			}
		}
	}
	return !search || functions
}
