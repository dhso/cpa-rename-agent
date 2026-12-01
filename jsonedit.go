package main

import (
	"bytes"
	"sort"

	"github.com/tidwall/gjson"
)

type textEdit struct {
	value       gjson.Result
	replacement []byte
}

// Replacements are encoded JSON strings; source offsets always refer to the untouched input.
func applyTextEdits(body []byte, edits []textEdit) ([]byte, bool) {
	if len(edits) == 0 {
		return body, false
	}
	sort.Slice(edits, func(i, j int) bool { return edits[i].value.Index < edits[j].value.Index })
	size, cursor := len(body), 0
	for _, edit := range edits {
		start, length := edit.value.Index, len(edit.value.Raw)
		if edit.value.Type != gjson.String || length < 2 || start <= 0 || start < cursor || start > len(body) || length > len(body)-start ||
			!bytes.Equal(body[start:start+length], []byte(edit.value.Raw)) {
			return body, false
		}
		growth := len(edit.replacement) - length
		if growth > 0 && size > int(^uint(0)>>1)-growth {
			return body, false
		}
		size += growth
		cursor = start + length
	}
	out := make([]byte, 0, size)
	cursor = 0
	for _, edit := range edits {
		out = append(out, body[cursor:edit.value.Index]...)
		out = append(out, edit.replacement...)
		cursor = edit.value.Index + len(edit.value.Raw)
	}
	return append(out, body[cursor:]...), true
}
