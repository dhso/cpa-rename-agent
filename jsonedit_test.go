package main

import (
	"bytes"
	"testing"

	"github.com/tidwall/gjson"
)

func TestTextEditsRejectInvalidOrOverlappingSources(t *testing.T) {
	body := []byte(`{ "a": "first", "b": "second" }`)
	a, b := gjson.GetBytes(body, "a"), gjson.GetBytes(body, "b")
	for _, tc := range []struct {
		name string
		bad  gjson.Result
	}{
		{"unknown index", gjson.Result{Type: gjson.String, Raw: a.Raw}},
		{"negative index", gjson.Result{Type: gjson.String, Raw: a.Raw, Index: -1}},
		{"past end", gjson.Result{Type: gjson.String, Raw: a.Raw, Index: len(body) + 1}},
		{"oversized source", gjson.Result{Type: gjson.String, Raw: string(body), Index: b.Index}},
		{"empty source", gjson.Result{Type: gjson.String, Index: b.Index}},
		{"mismatched bytes", gjson.Result{Type: gjson.String, Raw: `"other!"`, Index: b.Index}},
		{"non-string source", gjson.Result{Type: gjson.Number, Raw: b.Raw, Index: b.Index}},
		{"duplicate source", a},
	} {
		t.Run(tc.name, func(t *testing.T) {
			original := bytes.Clone(body)
			edits := []textEdit{{a, []byte(`"new a"`)}, {tc.bad, []byte(`"new b"`)}}
			if out, changed := applyTextEdits(body, edits); changed || !bytes.Equal(out, original) || !bytes.Equal(body, original) {
				t.Fatal("an invalid edit must atomically pass through the original body")
			}
		})
	}
	if out, changed := applyTextEdits(body, nil); changed || !bytes.Equal(out, body) {
		t.Fatal("an empty edit plan must pass through unchanged")
	}
}
