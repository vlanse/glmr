package yamlpatch

import (
	"testing"
)

// a document written by hand comes back byte for byte, blank lines included
func TestYAMLRoundTrip(t *testing.T) {
	tests := []struct {
		name string
		src  string
	}{
		{
			"blank lines between sections, with and without comments",
			"gitlab:\n  url: x\n\n  # comment\n  token: y\n\n# section\njira:\n  url: z\n",
		},
		{
			"blank lines around a comment",
			"a: 1\n\n# c\n\nb: 2\n",
		},
		{
			"several blank lines and a comment block with a blank line inside",
			"a: 1\n\n\n# c\n\n# d\n\n\nb: 2\n",
		},
		{
			"document head comment",
			"# head\n\na: 1\n",
		},
		{
			"blank line right after the parent key",
			"a:\n\n  b: 1\n",
		},
		{
			"blank line between a foot comment and the next key",
			"a: 1\n# foot of a\n\nb: 2\n",
		},
		{
			"blank line between a foot comment and the next head comment",
			"a: 1\n# foot of a\n\n# head of b\nb: 2\n",
		},
		{
			"blank lines between sequence items and inside them",
			"l:\n  - name: a\n\n    id: 1\n\n  # kept item\n  - name: b\n    id: 2\n\n  - 3\n",
		},
		{
			"blank line after the key of a sequence",
			"l:\n\n  - p: 1\n",
		},
		{
			"block scalar with an empty line",
			"cmd: |-\n  one\n\n  two\n",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			doc, err := Parse([]byte(tt.src))
			if err != nil {
				t.Fatalf("parse: %v", err)
			}

			got, err := Encode(doc)
			if err != nil {
				t.Fatalf("encode: %v", err)
			}
			if string(got) != tt.src {
				t.Fatalf("the document must come back unchanged\n--- got ---\n%s\n--- want ---\n%s", got, tt.src)
			}
		})
	}
}

func TestEncodeUsesTwoSpaceIndent(t *testing.T) {
	doc, err := Parse([]byte("a:\n    b: 1\n    c:\n        - 1\n"))
	if err != nil {
		t.Fatalf("parse: %v", err)
	}

	got, err := Encode(doc)
	if err != nil {
		t.Fatalf("encode: %v", err)
	}
	if want := "a:\n  b: 1\n  c:\n    - 1\n"; string(got) != want {
		t.Fatalf("got\n%s\nwant\n%s", got, want)
	}
}
