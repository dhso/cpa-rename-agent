package main

import (
	"fmt"
	"regexp"
	"strings"
	"unicode"
	"unicode/utf8"
)

type keywordMatcher struct {
	csv   string
	names []string
	name  *regexp.Regexp
}

var defaultKeywords = func() *keywordMatcher {
	matcher, err := compileKeywords("")
	if err != nil {
		panic(err)
	}
	return matcher
}()

func compileKeywords(csv string) (*keywordMatcher, error) {
	var names []string
	for _, profile := range clientProfiles {
		names = append(names, profile.names...)
	}
	names = append(names, strings.Split(csv, ",")...)
	matcher := &keywordMatcher{}
	var patterns []string
	for _, value := range names {
		name := strings.TrimSpace(value)
		if name == "" || matcher.contains(name) {
			continue
		}
		if strings.IndexFunc(name, unicode.IsControl) >= 0 {
			return nil, fmt.Errorf("identity_keywords: names cannot contain control characters")
		}
		matcher.names = append(matcher.names, name)
		patterns = append(patterns, regexp.QuoteMeta(name))
	}
	matcher.csv = strings.Join(matcher.names, ", ")
	if len(patterns) > 0 {
		var err error
		matcher.name, err = regexp.Compile("(?i)^(?:" + strings.Join(patterns, "|") + ")")
		if err != nil {
			return nil, fmt.Errorf("identity_keywords: %w", err)
		}
		matcher.name.Longest()
	}
	return matcher, nil
}

func (matcher *keywordMatcher) contains(name string) bool {
	for _, value := range matcher.names {
		if strings.EqualFold(value, name) {
			return true
		}
	}
	return false
}

func (matcher *keywordMatcher) match(text string) (int, int, bool) {
	start, candidate, ok := identityText(text)
	if !ok || matcher.name == nil || len(candidate) < len("You are ") || !strings.EqualFold(candidate[:len("You are ")], "You are ") {
		return 0, 0, false
	}
	start += len("You are ")
	offset, candidate, emphasis := identityNameStart(candidate[len("You are "):])
	start += offset
	span := matcher.name.FindStringIndex(candidate)
	if span == nil {
		return 0, 0, false
	}
	end := span[1]
	rest := candidate[end:]
	if emphasis != "" {
		rest = strings.TrimLeft(rest, " \t")
		if !strings.HasPrefix(rest, emphasis) {
			return 0, 0, false
		}
		rest = rest[len(emphasis):]
	}
	rest = strings.TrimLeft(rest, " \t")
	char, _ := utf8.DecodeRuneInString(rest)
	boundary := rest == "" || strings.ContainsRune(",，;；:：。！？\r\n", char)
	if strings.ContainsRune(".!?", char) {
		boundary = len(rest) == 1 || strings.ContainsRune(" \t\r\n", rune(rest[1]))
	}
	return start, start + end, boundary
}

func targetName(target client) string {
	for _, profile := range clientProfiles {
		if profile.id == target {
			return profile.names[0]
		}
	}
	return ""
}

func nativeIdentity(text string, target client) bool {
	if match, ok := matchIdentity(text); ok && match.client == target {
		return true
	}
	start, end, ok := defaultKeywords.match(text)
	if ok {
		for _, profile := range clientProfiles {
			if profile.id == target {
				for _, name := range profile.names {
					if strings.EqualFold(text[start:end], name) {
						return true
					}
				}
			}
		}
	}
	return false
}

func normalizeIdentity(text string, target client, cfg config) string {
	if nativeIdentity(text, target) {
		return text
	}
	matcher := cfg.keywords
	if matcher == nil {
		matcher = defaultKeywords
	}
	if start, end, ok := matcher.match(text); ok {
		if known, ok := matchIdentity(text); ok {
			return replaceIdentity(text, known, target)
		}
		return text[:start] + targetName(target) + text[end:]
	}
	if known, ok := matchDeclaration(text, false); ok {
		return replaceIdentity(text, known, target)
	}
	return text
}
