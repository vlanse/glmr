package yamlpatch

import (
	"errors"
	"strings"
	"testing"

	"go.yaml.in/yaml/v4"
)

// the types of the tests mimic a typical configuration: a struct with optional
// sections, lists of structs, a map field and an inline map.
type section struct {
	URL   string `yaml:"url"`
	Empty string `yaml:"empty"`
}

type entry struct {
	Name   string            `yaml:"name"`
	ID     int               `yaml:"id"`
	Path   string            `yaml:"path"`
	Labels map[string]string `yaml:"labels"`
	Attrs  map[string]any    `yaml:",inline"`
}

type config struct {
	Title   string             `yaml:"title"`
	Count   int                `yaml:"count"`
	Ratio   float64            `yaml:"ratio"`
	Enabled bool               `yaml:"enabled"`
	Section section            `yaml:"section"`
	List    []string           `yaml:"list"`
	Entries []entry            `yaml:"entries"`
	Mapping map[string]section `yaml:"mapping"`
}

// sample is a document as a user could have written it by hand.
const sample = `# the document comment
title: "keep my quotes" # trailing comment
count: 7
enabled: false

# an optional section
section:
  url: "https://old.example.com"

list: [a, b] # flow style

unknown_field: must survive

entries:
  - name: first
    id: 1
    path: ~/old
    labels:
      keep: me
      drop: me
    custom: 42 # typed as number
  # the second entry
  - name: second
    id: 2

mapping:
  x:
    url: "https://x"

unknown_tail: ~
`

func TestPatchKeepsDocumentIntact(t *testing.T) {
	if got := patch(t, sample, decode(t, sample)); got != sample {
		t.Fatalf("an unchanged diff must not change the document\n--- got ---\n%s\n--- want ---\n%s", got, sample)
	}

	// a pointer to the diff works the same
	cfg := decode(t, sample)
	if got := patch(t, sample, &cfg); got != sample {
		t.Fatalf("an unchanged diff must not change the document\n--- got ---\n%s", got)
	}
}

func TestPatchChangesScalars(t *testing.T) {
	cfg := decode(t, sample)
	cfg.Title = "plain now"
	cfg.Count = 8
	cfg.Enabled = true
	cfg.Section.URL = "https://new.example.com"

	// the changed values take the style of the diff and keep their comments
	want := strings.NewReplacer(
		`title: "keep my quotes" # trailing comment`, `title: plain now # trailing comment`,
		`count: 7`, `count: 8`,
		`enabled: false`, `enabled: true`,
		`url: "https://old.example.com"`, `url: https://new.example.com`,
	).Replace(sample)

	if got := patch(t, sample, cfg); got != want {
		t.Fatalf("--- got ---\n%s\n--- want ---\n%s", got, want)
	}
}

func TestPatchZeroValues(t *testing.T) {
	// a zero value never creates a key
	if got := patch(t, "title: x\n", config{Title: "x"}); got != "title: x\n" {
		t.Fatalf("zero values must not be written into the document\n%s", got)
	}

	// an existing key is updated, a container is emptied in place
	cfg := decode(t, sample)
	cfg.Title = ""
	cfg.Count = 0
	cfg.Section.URL = ""
	cfg.List = nil
	cfg.Entries = nil
	cfg.Mapping = nil

	want := strings.NewReplacer(
		`title: "keep my quotes" # trailing comment`, `title: "" # trailing comment`,
		`count: 7`, `count: 0`,
		`url: "https://old.example.com"`, `url: ""`,
		`list: [a, b] # flow style`, `list: [] # flow style`,
		"entries:\n  - name: first\n    id: 1\n    path: ~/old\n    labels:\n      keep: me\n      drop: me\n    custom: 42 # typed as number\n  # the second entry\n  - name: second\n    id: 2\n", "entries: []\n",
		"mapping:\n  x:\n    url: \"https://x\"\n", "mapping: {}\n",
	).Replace(sample)

	if got := patch(t, sample, cfg); got != want {
		t.Fatalf("--- got ---\n%s\n--- want ---\n%s", got, want)
	}
}

func TestPatchFloats(t *testing.T) {
	// go-yaml writes a zero float as 0, so it does not create a key like any other zero value
	if got := patch(t, "title: x\n", config{Title: "x", Ratio: 0}); got != "title: x\n" {
		t.Fatalf("a zero float must not be written into the document\n%s", got)
	}

	if got, want := patch(t, "title: x\n", config{Title: "x", Ratio: 0.5}), "title: x\nratio: 0.5\n"; got != want {
		t.Fatalf("--- got ---\n%s\n--- want ---\n%s", got, want)
	}

	// an existing float is replaced, with a zero one as well
	if got, want := patch(t, "ratio: 1.5\n", config{Ratio: 0}), "ratio: 0\n"; got != want {
		t.Fatalf("--- got ---\n%s\n--- want ---\n%s", got, want)
	}
}

func TestPatchCreatesOnlyWhatIsSet(t *testing.T) {
	cfg := config{
		Title:   "x",
		Section: section{URL: "https://s"},
		List:    []string{"a"},
		Entries: []entry{{Name: "e"}},
	}

	// the fields unknown to the type survive, the new parts have no zero values
	want := `title: x
unknown_field: keep
section:
  url: https://s
list:
  - a
entries:
  - name: e
`
	if got := patch(t, "title: x\nunknown_field: keep\n", cfg); got != want {
		t.Fatalf("--- got ---\n%s\n--- want ---\n%s", got, want)
	}
}

func TestPatchSyncsMaps(t *testing.T) {
	cfg := decode(t, sample)
	first := &cfg.Entries[0]
	first.Labels = map[string]string{"keep": "you", "add": "new"}
	first.Attrs = map[string]any{"custom": "42", "extra": "x"}
	cfg.Mapping = map[string]section{"x": {URL: "https://changed"}, "b": {URL: "https://b"}}

	// a map value that holds the same text is left as is, so its type survives
	want := strings.NewReplacer(
		"    labels:\n      keep: me\n      drop: me\n    custom: 42 # typed as number\n",
		"    labels:\n      keep: you\n      add: new\n    custom: 42 # typed as number\n    extra: x\n",
		"mapping:\n  x:\n    url: \"https://x\"\n",
		"mapping:\n  x:\n    url: https://changed\n  b:\n    url: https://b\n",
	).Replace(sample)

	if got := patch(t, sample, cfg); got != want {
		t.Fatalf("--- got ---\n%s\n--- want ---\n%s", got, want)
	}

	// keys that are gone from the diff are removed
	cfg = decode(t, sample)
	cfg.Entries[0].Labels = map[string]string{"keep": "me"}
	cfg.Entries[0].Attrs = nil

	want = strings.NewReplacer(
		"    labels:\n      keep: me\n      drop: me\n    custom: 42 # typed as number\n",
		"    labels:\n      keep: me\n",
	).Replace(sample)
	if got := patch(t, sample, cfg); got != want {
		t.Fatalf("--- got ---\n%s\n--- want ---\n%s", got, want)
	}
}

func TestPatchLists(t *testing.T) {
	cfg := decode(t, sample)
	cfg.List = []string{"b", "c"}

	// the sequence node is kept together with its style and its comment
	want := strings.Replace(sample, "list: [a, b] # flow style", "list: [b, c] # flow style", 1)
	if got := patch(t, sample, cfg); got != want {
		t.Fatalf("--- got ---\n%s\n--- want ---\n%s", got, want)
	}

	// the items are matched by their first field: their comments follow them,
	// a new item is added without zero values
	cfg = decode(t, sample)
	cfg.Entries = []entry{
		{Name: "second", ID: 2},
		{Name: "renamed", ID: 1, Path: "~/old", Labels: map[string]string{"keep": "me", "drop": "me"}, Attrs: map[string]any{"custom": "42"}},
		{Name: "third", ID: 3},
	}

	want = strings.NewReplacer(
		"entries:\n  - name: first\n    id: 1\n    path: ~/old\n    labels:\n      keep: me\n      drop: me\n    custom: 42 # typed as number\n  # the second entry\n  - name: second\n    id: 2\n",
		"entries:\n  # the second entry\n  - name: second\n    id: 2\n  - name: renamed\n    id: 1\n    path: ~/old\n    labels:\n      keep: me\n      drop: me\n    custom: 42 # typed as number\n  - name: third\n    id: 3\n",
	).Replace(sample)
	if got := patch(t, sample, cfg); got != want {
		t.Fatalf("--- got ---\n%s\n--- want ---\n%s", got, want)
	}

	// an item with a changed identity finds no match and is paired with the
	// leftover one in order: its node is reused
	cfg = decode(t, sample)
	cfg.Entries = []entry{{Name: "first", ID: 10}}

	want = strings.NewReplacer(
		"entries:\n  - name: first\n    id: 1\n    path: ~/old\n    labels:\n      keep: me\n      drop: me\n    custom: 42 # typed as number\n  # the second entry\n  - name: second\n    id: 2\n",
		"entries:\n  - name: first\n    id: 10\n    path: \"\"\n    labels: {}\n",
	).Replace(sample)
	if got := patch(t, sample, cfg); got != want {
		t.Fatalf("--- got ---\n%s\n--- want ---\n%s", got, want)
	}

	// a new item takes the order of the keys of its neighbors, not the one of the type
	cfg = config{Entries: []entry{{Name: "first", ID: 1}, {Name: "new", ID: 9, Path: "~/new"}}}
	want = "entries:\n  - id: 1\n    name: first\n  - id: 9\n    name: new\n    path: ~/new\n"
	if got := patch(t, "entries:\n  - id: 1\n    name: first\n", cfg); got != want {
		t.Fatalf("--- got ---\n%s\n--- want ---\n%s", got, want)
	}
}

func TestPatchKeepsBlankLinesInPlace(t *testing.T) {
	const src = `entries:
  - name: a
    id: 1

  # second
  - name: b
    id: 2
`
	if got := patch(t, src, decode(t, src)); got != src {
		t.Fatalf("an unchanged diff must not change the document\n%s", got)
	}

	// the blank line before the second item separated the items: it must not follow
	// the item to the top, where it would dangle under the parent key
	cfg := decode(t, src)
	cfg.Entries = []entry{cfg.Entries[1], cfg.Entries[0]}

	want := `entries:
  # second
  - name: b
    id: 2
  - name: a
    id: 1
`
	if got := patch(t, src, cfg); got != want {
		t.Fatalf("--- got ---\n%s\n--- want ---\n%s", got, want)
	}
}

func TestPatchNulls(t *testing.T) {
	const src = "section: ~\nlist: ~\n"

	// a null reads as a zero value: there is nothing to change
	if got := patch(t, src, config{}); got != src {
		t.Fatalf("--- got ---\n%s", got)
	}

	cfg := config{Section: section{URL: "https://s"}, List: []string{"a"}}
	want := "section:\n  url: https://s\nlist:\n  - a\n"
	if got := patch(t, src, cfg); got != want {
		t.Fatalf("--- got ---\n%s\n--- want ---\n%s", got, want)
	}

	// a null scalar is left alone by an empty value
	const nullField = "section:\n  url: ~\n"
	if got := patch(t, nullField, config{Section: section{URL: ""}}); got != nullField {
		t.Fatalf("--- got ---\n%s", got)
	}
}

func TestPatchRejects(t *testing.T) {
	tests := []struct {
		name string
		src  string
		diff any
	}{
		{"root is not a mapping", "- just\n- a list\n", config{}},
		{"document of a wrong type", "count: abc\n", config{}},
		{
			// the yaml encoder refuses an inline map key that conflicts with a field
			"diff conflicting with itself",
			"title: x\n",
			config{Entries: []entry{{Attrs: map[string]any{"name": "conflict"}}}},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			doc, err := Parse([]byte(tt.src))
			if err != nil {
				t.Fatalf("parse: %v", err)
			}
			if err := Patch(doc, tt.diff); !errors.Is(err, ErrNotPatched) {
				t.Fatalf("want ErrNotPatched, got %v", err)
			}
		})
	}

	// an empty input is not a document for go-yaml
	if _, err := Parse([]byte("")); err == nil {
		t.Fatal("an empty document must not be parsed")
	}
}

// patch applies the diff to the document and returns the document as it would be saved.
func patch(t *testing.T, src string, diff any) string {
	t.Helper()

	doc, err := Parse([]byte(src))
	if err != nil {
		t.Fatalf("parse: %v", err)
	}
	if err := Patch(doc, diff); err != nil {
		t.Fatalf("Patch: %v", err)
	}

	data, err := Encode(doc)
	if err != nil {
		t.Fatalf("encode: %v", err)
	}
	return string(data)
}

func decode(t *testing.T, src string) config {
	t.Helper()

	var cfg config
	if err := yaml.Load([]byte(src), &cfg); err != nil {
		t.Fatalf("decode: %v", err)
	}
	return cfg
}
