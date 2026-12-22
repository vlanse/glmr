package yamlpatch

import (
	"bytes"
	"strings"

	"go.yaml.in/yaml/v4"
)

var outputOptions = []yaml.Option{
	yaml.WithIndent(2),
	yaml.WithCompactSeqIndent(false),
	yaml.WithLineWidth(-1),
	yaml.WithQuotePreference(yaml.QuoteLegacy),
}

func Parse(data []byte) (*yaml.Node, error) {
	var doc yaml.Node
	if err := yaml.Load(data, &doc); err != nil {
		return nil, err
	}

	keepBlankLines(&doc, strings.Split(string(data), "\n"))
	return &doc, nil
}

func Encode(doc *yaml.Node) ([]byte, error) {
	data, err := yaml.Dump(doc, outputOptions...)
	if err != nil {
		return nil, err
	}

	return trimBlankLines(data), nil
}

func keepBlankLines(doc *yaml.Node, lines []string) {
	markBlankLines(doc, lines, false, false)
}

func markBlankLines(n *yaml.Node, lines []string, inFlow, firstMarked bool) {
	inFlow = inFlow || n.Style&yaml.FlowStyle != 0
	if inFlow {
		return // blank lines are not expected inside flow collections
	}

	switch n.Kind {
	case yaml.DocumentNode:
		for _, child := range n.Content {
			markBlankLines(child, lines, inFlow, false)
		}
	case yaml.SequenceNode:
		for i, item := range n.Content {
			if !(firstMarked && i == 0) {
				markBlankLinesBefore(item, lines)
			}
			markBlankLines(item, lines, inFlow, true)
		}
	case yaml.MappingNode:
		for i := 0; i+1 < len(n.Content); i += 2 {
			if !(firstMarked && i == 0) {
				markBlankLinesBefore(n.Content[i], lines)
			}
			markBlankLines(n.Content[i+1], lines, inFlow, false)
		}
	}
}

// markBlankLinesBefore prefixes the head comment of the node with the blank lines that
// precede the node in the source: go-yaml emits every leading "\n" of a head comment
// as a blank line.
func markBlankLinesBefore(n *yaml.Node, lines []string) {
	if n.Line < 2 {
		return // nothing above the node
	}

	// blank lines between the head comment and the node
	k := n.Line - 2
	below := 0
	for k >= 0 && isBlank(lines[k]) {
		below++
		k--
	}

	// the head comment block: its lines are not indented in the node, unlike in the source
	var head []string
	if trimmed := strings.TrimRight(n.HeadComment, "\n"); trimmed != "" {
		head = strings.Split(trimmed, "\n")
	}
	for j := len(head) - 1; j >= 0 && k >= 0; j, k = j-1, k-1 {
		if strings.TrimSpace(lines[k]) != strings.TrimSpace(head[j]) {
			break
		}
	}

	if head == nil && k >= 0 && isComment(lines[k]) {
		return // kept by go-yaml: a foot comment of the previous node precedes
	}

	// blank lines above the head comment; the ones following a comment line
	// are kept by go-yaml itself
	above := 0
	for k >= 0 && isBlank(lines[k]) {
		above++
		k--
	}
	if k >= 0 && isComment(lines[k]) {
		above = 0
	}

	if head == nil {
		n.HeadComment = strings.Repeat("\n", below)
		return
	}

	n.HeadComment = strings.Repeat("\n", above) + strings.Join(head, "\n")
	if below > 0 {
		// a single line break only terminates the last comment line
		n.HeadComment += strings.Repeat("\n", below+1)
	}
}

func trimBlankLines(data []byte) []byte {
	lines := bytes.Split(data, []byte("\n"))
	for i, line := range lines {
		if len(line) > 0 && len(bytes.TrimSpace(line)) == 0 {
			lines[i] = nil
		}
	}
	return bytes.Join(lines, []byte("\n"))
}

func isBlank(line string) bool {
	return strings.TrimSpace(line) == ""
}

func isComment(line string) bool {
	return strings.HasPrefix(strings.TrimSpace(line), "#")
}
