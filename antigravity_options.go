package main

import (
	"strings"

	"github.com/tidwall/gjson"
	"github.com/tidwall/sjson"
)

func prefixAntigravityWhenEmpty(body []byte, root gjson.Result) ([]byte, bool) {
	contents := root.Get("request.contents")
	if !contents.IsArray() || len(contents.Array()) == 0 {
		return body, false
	}
	path, system, ok := antigravitySystemField(root)
	if path != "" && !ok {
		return body, false
	}
	var parts []gjson.Result
	switch {
	case !system.Exists() || system.Type == gjson.Null:
	case system.Type == gjson.String:
		parts = []gjson.Result{gjson.ParseBytes(textPart(system.String()))}
	case system.IsObject():
		value := system.Get("parts")
		if value.IsArray() {
			parts = value.Array()
		} else if value.Exists() && value.Type != gjson.Null {
			return body, false
		}
	default:
		return body, false
	}
	retained := []string{string(textPart(antigravityPrefix))}
	for _, part := range parts {
		text := part.Get("text")
		if text.Type != gjson.String || !onlyFields(part, "text") {
			return body, false
		}
		if value := strings.TrimSpace(text.String()); value != "" && value != interleavedThinkingHint {
			return body, false
		}
		retained = append(retained, part.Raw)
	}
	out, err := setAntigravitySystem(body, path, system, retained)
	if err != nil {
		return body, false
	}
	return out, true
}

func splitAntigravityToolGroups(body []byte, root gjson.Result) ([]byte, bool) {
	tools := root.Get("request.tools")
	if !tools.IsArray() {
		return body, false
	}
	var groups []string
	changed := false
	for _, tool := range tools.Array() {
		key := ""
		var declarations []gjson.Result
		fields := 0
		if tool.IsObject() {
			tool.ForEach(func(name, value gjson.Result) bool {
				fields++
				if fields > 1 {
					return false
				}
				if candidate := name.String(); (candidate == "functionDeclarations" || candidate == "function_declarations") && value.IsArray() {
					key, declarations = candidate, value.Array()
				}
				return true
			})
		}
		valid := fields == 1 && key != "" && len(declarations) > 1
		for _, declaration := range declarations {
			name := declaration.Get("name")
			valid = valid && declaration.IsObject() && name.Type == gjson.String && strings.TrimSpace(name.String()) != ""
		}
		if !valid {
			groups = append(groups, tool.Raw)
			continue
		}
		for _, declaration := range declarations {
			groups = append(groups, `{"`+key+`":[`+declaration.Raw+`]}`)
		}
		changed = true
	}
	if !changed {
		return body, false
	}
	out, err := sjson.SetRawBytes(body, "request.tools", rawArray(groups))
	if err != nil {
		return body, false
	}
	return out, true
}
