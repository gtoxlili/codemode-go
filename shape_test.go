package codemode

import (
	"encoding/json"
	"strings"
	"testing"
	"time"
	"unicode/utf8"
)

type hit struct {
	Path    string `json:"path"`
	Line    int    `json:"line"`
	Snippet string `json:"snippet"`
}

type searchResult struct {
	Query     string `json:"query"`
	Hits      []hit  `json:"hits"`
	Total     int    `json:"total"`
	Truncated bool   `json:"truncated"`
	Next      string `json:"next,omitempty"`
	Internal  string `json:"-"`
	unexposed string
}

type withTime struct {
	CreatedAt time.Time `json:"created_at"`
	Name      string    `json:"name"`
}

type opaque struct {
	Payload json.RawMessage `json:"payload"`
	Blob    []byte          `json:"blob"`
}

type node struct {
	Name     string  `json:"name"`
	Children []*node `json:"children"`
}

type embedded struct {
	hit
	Score float64 `json:"score"`
}

func TestReturnShape(t *testing.T) {
	for _, tc := range []struct {
		name string
		got  string
		want string
	}{
		{"struct", ReturnShape[searchResult](), "{query, hits: [{path, line: num, snippet}], total: num, truncated: bool, next?}"},
		{"scalar", ReturnShape[string](), "str"},
		{"slice", ReturnShape[[]hit](), "[{path, line: num, snippet}]"},
		{"time", ReturnShape[withTime](), "{created_at: timestamp, name}"},
		{"embedded inlines", ReturnShape[embedded](), "{path, line: num, snippet, score: num}"},
		{"opaque fields dropped", ReturnShape[opaque](), ""},
		{"any", ReturnShape[any](), ""},
		{"raw message", ReturnShape[json.RawMessage](), ""},
		{"map of structs", ReturnShape[map[string]hit](), "{key: {path, line: num, snippet}}"},
	} {
		if tc.got != tc.want {
			t.Errorf("%s: got %q, want %q", tc.name, tc.got, tc.want)
		}
	}
}

func TestReturnShapeStopsAtSelfReference(t *testing.T) {
	// The type is marked seen before its own fields render, so the nested list
	// collapses to "there is more of this here" instead of unrolling.
	if got := ReturnShape[node](); got != "{name, children: [{…}]}" {
		t.Fatalf("got %q", got)
	}
}

// The cap is a promise to the tool description the hint is JSON-encoded into:
// at most 240 characters all in, and always valid UTF-8. Bytes are the wrong
// unit — a CJK field name is three bytes per character, and a byte-indexed cut
// can land inside one of them.
func TestReturnShapeIsBounded(t *testing.T) {
	// Every field is a nested list so the rendered shape runs well past the cap
	// and the cut lands inside brackets — a flat list of strings stays under
	// 240 and would never exercise the truncation.
	type wide struct {
		A, B, C, D, E, F, G, H, I, J, K, L, M, N, O, P, Q, R, S, T []hit
		AA, BB, CC, DD, EE, FF, GG, HH, II, JJ, KK, LL, MM         []hit
	}
	type cjk struct {
		One   []wide `json:"阿尔法字段名称很长很长很长很长"`
		Two   []wide `json:"贝塔字段名称很长很长很长很长很长"`
		Three []wide `json:"伽马字段名称很长很长很长很长很长"`
		Four  []wide `json:"德尔塔字段名称很长很长很长很长"`
	}
	for name, got := range map[string]string{"ascii": ReturnShape[wide](), "cjk": ReturnShape[cjk]()} {
		if n := utf8.RuneCountInString(got); n > maxShapeLen {
			t.Errorf("%s: shape hint is capped at %d characters, got %d: %q", name, maxShapeLen, n, got)
		}
		if !utf8.ValidString(got) {
			t.Errorf("%s: truncation cut a multi-byte character in half: %q", name, got)
		}
		if !strings.Contains(got, "…") {
			t.Errorf("%s: a truncated hint must say so: %q", name, got)
		}
		if !strings.HasSuffix(got, "}") {
			t.Errorf("%s: truncation should close its brackets, got %q", name, got)
		}
		var depth int
		for _, r := range got {
			switch r {
			case '{', '[':
				depth++
			case '}', ']':
				depth--
			}
		}
		if depth != 0 {
			t.Errorf("%s: brackets are unbalanced by %d in %q", name, depth, got)
		}
	}
}
