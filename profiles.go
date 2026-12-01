package main

import (
	"strings"
	"unicode/utf8"
)

type client string

const (
	codex       client = "codex"
	antigravity client = "antigravity"
	claudeCode  client = "claude-code"
	openCode    client = "opencode"
)

var identities = map[client]string{
	codex:       "You are Codex, OpenAI's coding agent.",
	antigravity: "You are Antigravity, a powerful agentic AI assistant designed by the Google Deepmind team.",
	claudeCode:  "You are Claude Code, Anthropic's official CLI for Claude.",
}

type identityMatch struct {
	client     client
	start, end int
}

func targetForFormat(format string) client {
	switch strings.ToLower(strings.TrimSpace(format)) {
	case "codex":
		return codex
	case "antigravity":
		return antigravity
	case "claude":
		return claudeCode
	default:
		return ""
	}
}

func matchIdentity(text string) (identityMatch, bool) {
	return matchDeclaration(text, true)
}

func identityText(text string) (int, string, bool) {
	start := len(text) - len(strings.TrimLeft(text, " \t\r\n"))
	candidate := text[start:]
	if strings.HasPrefix(candidate, "<identity>") {
		close := strings.Index(candidate, "</identity>")
		if close < 0 {
			return 0, "", false
		}
		inner := candidate[len("<identity>"):close]
		trimmed := strings.TrimLeft(inner, " \t\r\n")
		start += len("<identity>") + len(inner) - len(trimmed)
		candidate = trimmed
	}
	return start, candidate, true
}

func identityNameStart(text string) (int, string, string) {
	name := strings.TrimLeft(text, " \t")
	start := len(text) - len(name)
	for _, mark := range []string{"***", "**", "__"} {
		if strings.HasPrefix(name, mark) {
			trimmed := strings.TrimLeft(name[len(mark):], " \t")
			return start + len(name) - len(trimmed), trimmed, mark
		}
	}
	return start, name, ""
}

func matchDeclaration(text string, includeNames bool) (identityMatch, bool) {
	start, candidate, ok := identityText(text)
	if !ok {
		return identityMatch{}, false
	}
	end := declarationEnd(candidate)
	declaration := strings.TrimRight(candidate[:end], ".!?。！？ \t")
	name := ""
	if len(declaration) >= len("You are ") && strings.EqualFold(declaration[:len("You are ")], "You are ") {
		var emphasis string
		_, name, emphasis = identityNameStart(declaration[len("You are "):])
		if emphasis != "" {
			if !strings.HasSuffix(name, emphasis) {
				name = ""
			} else {
				name = strings.TrimRight(name[:len(name)-len(emphasis)], " \t")
			}
		}
	}
	for _, profile := range clientProfiles {
		for _, alias := range profile.names {
			if includeNames && strings.EqualFold(name, alias) {
				return identityMatch{profile.id, start, start + end}, true
			}
		}
		for _, known := range profile.declarations {
			if strings.EqualFold(declaration, known) {
				return identityMatch{profile.id, start, start + end}, true
			}
		}
		for _, pattern := range profile.patterns {
			if pattern.MatchString(declaration) {
				return identityMatch{profile.id, start, start + end}, true
			}
		}
	}
	return identityMatch{}, false
}

func declarationEnd(text string) int {
	for i, char := range text {
		switch char {
		case '\r', '\n':
			return i
		case '。', '！', '？':
			return i + utf8.RuneLen(char)
		case '.', '!', '?':
			// Decimal model versions such as GPT-5.2 do not end the declaration.
			if i+1 == len(text) || strings.ContainsRune(" \t\r\n", rune(text[i+1])) {
				return i + 1
			}
		}
	}
	return len(text)
}

func replaceIdentity(text string, match identityMatch, target client) string {
	if match.client == target {
		return text
	}
	return text[:match.start] + identities[target] + text[match.end:]
}
