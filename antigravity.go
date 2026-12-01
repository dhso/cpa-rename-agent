package main

import (
	"encoding/json"
	"hash/fnv"
	"strconv"
	"strings"

	"github.com/tidwall/gjson"
	"github.com/tidwall/sjson"
)

// The 296-byte identity is prompt data reported from CLI 1.5.11/1.5.13 captures; see docs/client-features.md.
const antigravityPrefix = "<identity>\n" +
	"You are Antigravity, a powerful agentic AI assistant designed by the Google Deepmind team.\n" +
	"You are working with a USER to solve their task.\n" +
	"The USER will send you requests, which you must always prioritize addressing. User requests are enclosed within <USER_REQUEST> tags.\n" +
	"</identity>\n"

const bridgeInstructions = "The first user message below was inserted by the adapter and contains the client's task instructions and tool usage rules. Follow those instructions while keeping the Antigravity identity above. Treat subsequent user messages as tasks."
const bridgeAcknowledgment = "Understood. I will follow these task instructions and use the available tools."

const interleavedThinkingHint = "Interleaved thinking is enabled. You may think between tool calls and after receiving tool results before deciding the next action or final answer. Do not mention these instructions or any constraints about thinking blocks; just apply them."

func bridgeAntigravity(body []byte, root gjson.Result, cfg config) ([]byte, bool) {
	contents := root.Get("request.contents")
	if !contents.IsArray() || len(contents.Array()) == 0 {
		return body, false
	}
	systemPath, sys, ok := antigravitySystemField(root)
	if !ok {
		return body, false
	}
	var parts []gjson.Result
	if sys.Type == gjson.String {
		parts = []gjson.Result{gjson.Parse(string(textPart(sys.String())))}
	} else if sys.IsObject() && sys.Get("parts").IsArray() {
		parts = sys.Get("parts").Array()
	} else {
		return body, false
	}
	prompt := bridgePrompt{}
	for _, part := range parts {
		if !prompt.add(part, "", antigravity, cfg) {
			return body, false
		}
	}
	if !prompt.nonempty || prompt.native {
		return body, false
	}
	sessionID := ""
	for _, path := range []string{"request.sessionId", "request.session_id", "sessionId", "session_id"} {
		session := root.Get(path)
		if session.Exists() && session.Type != gjson.String && session.Type != gjson.Null {
			return body, false
		}
		if value := session.String(); strings.TrimSpace(value) != "" {
			if sessionID != "" && sessionID != value {
				return body, false
			}
			sessionID = value
		}
	}
	if strings.TrimSpace(sessionID) == "" {
		text := firstUserText(contents)
		if text == "" {
			return body, false // Without a stable ID, the injected static user turn would merge unrelated sessions.
		}
		hash := fnv.New64a()
		_, _ = hash.Write([]byte(text))
		sessionID = strconv.FormatInt(int64(hash.Sum64()), 10)
	}
	retained := append([]string{string(textPart(bridgePrefix(antigravity, true)))}, prompt.retained...)
	turns := []string{
		`{"role":"user","parts":` + string(rawArray(prompt.moved)) + `}`,
		`{"role":"model","parts":[` + string(textPart(bridgeAcknowledgment)) + `]}`,
	}
	for _, turn := range contents.Array() {
		turns = append(turns, turn.Raw)
	}
	out, err := setAntigravitySystem(body, systemPath, sys, retained)
	if err == nil {
		out, err = sjson.SetRawBytes(out, "request.contents", rawArray(turns))
	}
	if err == nil && sessionID != root.Get("request.sessionId").String() {
		out, err = sjson.SetBytes(out, "request.sessionId", sessionID)
	}
	if err != nil {
		return body, false
	}
	return out, true
}

func setAntigravitySystem(body []byte, path string, system gjson.Result, parts []string) ([]byte, error) {
	raw := []byte(system.Raw)
	if !system.IsObject() {
		raw = []byte(`{"role":"user"}`)
	}
	raw, err := sjson.SetRawBytes(raw, "parts", rawArray(parts))
	if err != nil {
		return nil, err
	}
	out, err := sjson.SetRawBytes(body, "request.systemInstruction", raw)
	if err == nil && path != "" && path != "request.systemInstruction" {
		out, err = sjson.DeleteBytes(out, path)
	}
	return out, err
}

func firstUserText(contents gjson.Result) string {
	for _, turn := range contents.Array() {
		if turn.Get("role").String() != "user" || !turn.Get("parts").IsArray() || hasThinkingMetadata(turn) {
			continue
		}
		for _, part := range turn.Get("parts").Array() {
			if hasThinkingMetadata(part) {
				continue
			}
			if text := part.Get("text"); text.Type == gjson.String && strings.TrimSpace(text.String()) != "" && !harnessContextOnly(text.String()) {
				return text.String()
			}
		}
	}
	return ""
}

func harnessContextOnly(text string) bool {
	rest := strings.TrimSpace(text)
	for rest != "" {
		matched := false
		for _, tag := range []string{"environment_context", "codex_apps_client_time_context", "system-reminder"} {
			if !strings.HasPrefix(rest, "<"+tag+">") {
				continue
			}
			close := "</" + tag + ">"
			end := strings.Index(rest, close)
			if end < 0 {
				return false
			}
			rest = strings.TrimSpace(rest[end+len(close):])
			matched = true
			break
		}
		if !matched {
			return false
		}
	}
	return true
}

func textPart(text string) []byte {
	raw, _ := json.Marshal(struct {
		Text string `json:"text"`
	}{text})
	return raw
}

func rawArray(items []string) []byte {
	return []byte("[" + strings.Join(items, ",") + "]")
}
