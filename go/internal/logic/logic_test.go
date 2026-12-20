package logic

import "testing"

func TestMatchesKeyword(t *testing.T) {
	cases := []struct {
		name     string
		text     string
		keywords []string
		want     bool
	}{
		{name: "matches case-insensitively", text: "todo: write docs", keywords: []string{"TODO", "FIXME"}, want: true},
		{name: "matches second keyword", text: "needs FIXME soon", keywords: []string{"TODO", "FIXME"}, want: true},
		{name: "no match", text: "hello world", keywords: []string{"TODO", "FIXME"}, want: false},
		{name: "empty text", text: "", keywords: []string{"TODO"}, want: false},
		{name: "empty keywords", text: "TODO", keywords: nil, want: false},
		{name: "ignores blank keywords", text: "hello", keywords: []string{"   "}, want: false},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := MatchesKeyword(tc.text, tc.keywords); got != tc.want {
				t.Fatalf("MatchesKeyword(%q, %v) = %v, want %v", tc.text, tc.keywords, got, tc.want)
			}
		})
	}
}

func TestTransformText(t *testing.T) {
	got, err := TransformText("trim", "  hello unic \n")
	if err != nil || got != "hello unic" {
		t.Fatalf("trim: got (%q, %v), want (%q, nil)", got, err, "hello unic")
	}

	got, err = TransformText("upper", "hello unic")
	if err != nil || got != "HELLO UNIC" {
		t.Fatalf("upper: got (%q, %v), want (%q, nil)", got, err, "HELLO UNIC")
	}

	if _, err := TransformText("unknown", "hello"); err != ErrUnknownAction {
		t.Fatalf("unknown action: got err %v, want %v", err, ErrUnknownAction)
	}
}
