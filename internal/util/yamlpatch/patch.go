package yamlpatch

import (
	"errors"
	"fmt"
	"reflect"
	"slices"
	"strings"

	"go.yaml.in/yaml/v4"
)

var ErrNotPatched = errors.New("yaml document could not be patched")

func Patch(doc *yaml.Node, diff any) error {
	if doc == nil || diff == nil {
		return fmt.Errorf("%w: there is no document or no diff", ErrNotPatched)
	}

	d, err := encode(diff)
	if err != nil {
		return fmt.Errorf("%w: the diff can't be encoded: %w", ErrNotPatched, err)
	}

	t := reflect.TypeOf(diff)
	for t.Kind() == reflect.Pointer {
		t = t.Elem()
	}
	probe := reflect.New(t).Interface()

	// the document as the type of the diff sees it: it tells the keys the type knows
	if err = doc.Decode(probe); err != nil {
		return fmt.Errorf("%w: the document can't be decoded into the type of the diff: %w", ErrNotPatched, err)
	}
	r, err := encode(probe)
	if err != nil {
		return fmt.Errorf("%w: the document can't be encoded back: %w", ErrNotPatched, err)
	}

	dst, dRoot, rRoot := documentRoot(doc), documentRoot(d), documentRoot(r)
	if dst == nil || dRoot == nil || rRoot == nil || dst.Kind != dRoot.Kind || dst.Kind != rRoot.Kind {
		return fmt.Errorf("%w: the root of the document is %s, %s expected", ErrNotPatched, describe(dst), describe(dRoot))
	}

	merge(dst, dRoot, rRoot)

	probe = reflect.New(t).Interface()
	if err = doc.Decode(probe); err != nil {
		return fmt.Errorf("%w: the patched document can't be decoded into the type of the diff: %w", ErrNotPatched, err)
	}
	check, err := encode(probe)
	if err != nil {
		return fmt.Errorf("%w: the patched document can't be encoded back: %w", ErrNotPatched, err)
	}
	if !sameTree(documentRoot(check), dRoot) {
		return fmt.Errorf("%w: the patched document does not match the diff", ErrNotPatched)
	}

	return nil
}

// merge puts the node of the diff into the node of the document; r is the same place
// of the document as the type sees it, it tells which keys the type knows.
func merge(dst, d, r *yaml.Node) {
	if dst.Kind != d.Kind {
		switch {
		case !isZero(d):
			replace(dst, d)
		case dst.Kind == yaml.MappingNode:
			mergeMapping(dst, &yaml.Node{Kind: yaml.MappingNode}, r) // emptied
		case dst.Kind == yaml.SequenceNode:
			mergeSequence(dst, &yaml.Node{Kind: yaml.SequenceNode}, r) // emptied
		}
		// a zero value that is not there yet is not created, and there is nothing
		// to clear in a scalar of another kind
		return
	}

	switch d.Kind {
	case yaml.MappingNode:
		mergeMapping(dst, d, r)
	case yaml.SequenceNode:
		mergeSequence(dst, d, r)
	default:
		if scalarText(dst) != scalarText(d) {
			replace(dst, d)
		}
	}
}

func mergeMapping(dst, d, r *yaml.Node) {
	for i := 0; i+1 < len(d.Content); i += 2 {
		key, value := d.Content[i], d.Content[i+1]
		if j := mappingIndex(dst, key.Value); j >= 0 {
			merge(dst.Content[j+1], value, shapeValue(r, key.Value))
		} else if !isZero(value) {
			dst.Content = append(dst.Content, key, pruned(value))
		}
	}

	// the keys the type knows (they are in r) but the diff does not have are gone
	for i := len(dst.Content) - 2; i >= 0; i -= 2 {
		if key := dst.Content[i].Value; mappingIndex(d, key) < 0 && mappingIndex(r, key) >= 0 {
			dst.Content = slices.Delete(dst.Content, i, i+2)
		}
	}
}

func mergeSequence(dst, d, r *yaml.Node) {
	// matched[i] is the item of the document that the i-th item of the diff is merged into
	matched := make([]int, len(d.Content))
	used := make([]bool, len(dst.Content))
	for i := range matched {
		matched[i] = -1
	}

	// by identity first, so that comments follow their items
	for i, item := range d.Content {
		if key := identityKey(item); key != "" || item.Kind == yaml.ScalarNode {
			id := identityOf(item, key)
			matched[i] = takeItem(dst, used, func(n *yaml.Node) bool {
				return id != "" && identityOf(n, key) == id
			})
		}
	}

	// the rest is paired in order: a renamed item keeps its node and its comments
	for i := range d.Content {
		if matched[i] < 0 {
			matched[i] = takeItem(dst, used, func(*yaml.Node) bool { return true })
		}
	}

	content := make([]*yaml.Node, 0, len(d.Content))
	for i, item := range d.Content {
		if j := matched[i]; j >= 0 {
			merge(dst.Content[j], item, sequenceItem(r, j))
			content = append(content, dst.Content[j])
		} else {
			content = append(content, orderedLike(pruned(item), neighbor(dst)))
		}
	}

	// a blank line before the item that became the first one would dangle
	// right under the parent key
	if len(content) > 0 && len(dst.Content) > 0 && content[0] != dst.Content[0] {
		content[0].HeadComment = strings.TrimLeft(content[0].HeadComment, "\n")
	}

	dst.Content = content
}

// replace swaps the node for the one of the diff, keeping the comments of the document.
func replace(dst, d *yaml.Node) {
	head, line, foot := dst.HeadComment, dst.LineComment, dst.FootComment

	*dst = *pruned(d)

	dst.HeadComment, dst.LineComment, dst.FootComment = head, line, foot
}

// pruned returns the part of the diff that is added to the document:
// zero values are not written into it, they are the default anyway.
func pruned(n *yaml.Node) *yaml.Node {
	res := &yaml.Node{Kind: n.Kind, Tag: n.Tag, Value: n.Value, Style: n.Style}
	switch n.Kind {
	case yaml.MappingNode:
		for i := 0; i+1 < len(n.Content); i += 2 {
			if !isZero(n.Content[i+1]) {
				res.Content = append(res.Content, n.Content[i], pruned(n.Content[i+1]))
			}
		}
	case yaml.SequenceNode:
		for _, item := range n.Content {
			res.Content = append(res.Content, pruned(item))
		}
	default:
		return n
	}
	return res
}

// orderedLike returns the mapping with its keys going in the order of the sample one:
// a new item of a list then looks like the items that are already there.
func orderedLike(n, sample *yaml.Node) *yaml.Node {
	if n.Kind != yaml.MappingNode || sample == nil {
		return n
	}

	res := &yaml.Node{Kind: n.Kind, Tag: n.Tag, Value: n.Value, Style: n.Style}
	for i := 0; i+1 < len(sample.Content); i += 2 {
		if j := mappingIndex(n, sample.Content[i].Value); j >= 0 {
			res.Content = append(res.Content, n.Content[j], n.Content[j+1])
		}
	}
	for i := 0; i+1 < len(n.Content); i += 2 {
		if mappingIndex(res, n.Content[i].Value) < 0 {
			res.Content = append(res.Content, n.Content[i], n.Content[i+1])
		}
	}
	return res
}

// neighbor returns the first item of the sequence that is a mapping.
func neighbor(seq *yaml.Node) *yaml.Node {
	for _, item := range seq.Content {
		if item.Kind == yaml.MappingNode {
			return item
		}
	}
	return nil
}

// isZero tells whether the node is a zero value: an empty string, a zero number, false,
// null, an empty sequence or a mapping of zero values.
func isZero(n *yaml.Node) bool {
	switch n.Kind {
	case yaml.MappingNode:
		for i := 0; i+1 < len(n.Content); i += 2 {
			if !isZero(n.Content[i+1]) {
				return false
			}
		}
		return true
	case yaml.SequenceNode:
		return len(n.Content) == 0
	}

	var v any
	if err := n.Decode(&v); err != nil {
		return false
	}

	return v == false || v == nil || v == "" || v == 0
}

// identityKey returns the name of the field that identifies the items of a list:
// the first field of the item of the diff.
func identityKey(item *yaml.Node) string {
	if item.Kind == yaml.MappingNode && len(item.Content) >= 2 && item.Content[1].Kind == yaml.ScalarNode {
		return item.Content[0].Value
	}
	return ""
}

// identityOf returns the value of the identity field of the item,
// or the value of the item itself when it is a scalar.
func identityOf(item *yaml.Node, key string) string {
	if item.Kind != yaml.MappingNode {
		if item.Kind == yaml.ScalarNode && key == "" {
			return item.Value
		}
		return ""
	}
	if i := mappingIndex(item, key); i >= 0 && item.Content[i+1].Kind == yaml.ScalarNode {
		return item.Content[i+1].Value
	}
	return ""
}

// scalarText is the text of a scalar no matter how it is tagged or styled; null counts
// as an empty one.
func scalarText(n *yaml.Node) string {
	if n.Tag == "!!null" {
		return ""
	}
	return n.Value
}

// sameTree tells whether the nodes hold the same data: the keys of mappings may go
// in any order, scalars are compared by text.
func sameTree(a, b *yaml.Node) bool {
	if a == nil || b == nil || a.Kind != b.Kind {
		return a == b
	}

	switch a.Kind {
	case yaml.MappingNode:
		if len(a.Content) != len(b.Content) {
			return false
		}
		for i := 0; i+1 < len(a.Content); i += 2 {
			j := mappingIndex(b, a.Content[i].Value)
			if j < 0 || !sameTree(a.Content[i+1], b.Content[j+1]) {
				return false
			}
		}
		return true
	case yaml.SequenceNode:
		if len(a.Content) != len(b.Content) {
			return false
		}
		for i := range a.Content {
			if !sameTree(a.Content[i], b.Content[i]) {
				return false
			}
		}
		return true
	}

	return scalarText(a) == scalarText(b)
}

// encode turns a Go value into a node tree, written the way the document is;
// panics of the YAML encoder (an inline map key conflicting with a struct field,
// for one) become errors.
func encode(v any) (n *yaml.Node, err error) {
	defer func() {
		if p := recover(); p != nil {
			err = fmt.Errorf("%v", p)
		}
	}()

	n = &yaml.Node{}
	err = n.Dump(v, outputOptions...)
	return n, err
}

// documentRoot returns the root node of the document, or the node itself
// when it is not a document.
func documentRoot(n *yaml.Node) *yaml.Node {
	if n != nil && n.Kind == yaml.DocumentNode {
		if len(n.Content) == 0 {
			return nil
		}
		return n.Content[0]
	}
	return n
}

func describe(n *yaml.Node) string {
	switch {
	case n == nil:
		return "empty"
	case n.Kind == yaml.MappingNode:
		return "a mapping"
	case n.Kind == yaml.SequenceNode:
		return "a sequence"
	}
	return "a scalar"
}

// mappingIndex returns the index of the key node in the mapping, or -1 when it's missing.
func mappingIndex(m *yaml.Node, key string) int {
	if m == nil || m.Kind != yaml.MappingNode {
		return -1
	}
	for i := 0; i+1 < len(m.Content); i += 2 {
		if n := m.Content[i]; n.Kind == yaml.ScalarNode && n.Value == key {
			return i
		}
	}
	return -1
}

// shapeValue returns the node of r that corresponds to the key, or an empty mapping
// when r does not know the key: nothing is deleted inside such a node then.
func shapeValue(r *yaml.Node, key string) *yaml.Node {
	if i := mappingIndex(r, key); i >= 0 {
		return r.Content[i+1]
	}
	return &yaml.Node{Kind: yaml.MappingNode}
}

// sequenceItem returns the item of r that corresponds to the i-th item of the sequence
// of the document, or an empty mapping when there is none.
func sequenceItem(r *yaml.Node, i int) *yaml.Node {
	if r != nil && r.Kind == yaml.SequenceNode && i < len(r.Content) {
		return r.Content[i]
	}
	return &yaml.Node{Kind: yaml.MappingNode}
}

// takeItem returns the index of the first not yet used item matching pred, or -1.
func takeItem(seq *yaml.Node, used []bool, pred func(*yaml.Node) bool) int {
	for i, item := range seq.Content {
		if !used[i] && pred(item) {
			used[i] = true
			return i
		}
	}
	return -1
}
