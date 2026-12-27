package fences

import (
	"fmt"

	"gopkg.in/yaml.v3"
)

// omap is a YAML/JSON object that keeps key order (paths, properties...).
type omap struct {
	keys []string
	vals map[string]any
}

func (m *omap) get(k string) any {
	if m == nil {
		return nil
	}
	return m.vals[k]
}

func (m *omap) obj(k string) *omap  { o, _ := m.get(k).(*omap); return o }
func (m *omap) list(k string) []any { l, _ := m.get(k).([]any); return l }

func (m *omap) str(k string) string {
	switch v := m.get(k).(type) {
	case nil:
		return ""
	case string:
		return v
	default:
		return fmt.Sprint(v)
	}
}

// Caps alias expansion ("billion laughs"): a node costs 1, and 1 more for every 100 bytes of text.
const maxYAMLNodes = 200_000

// parseOrdered parses YAML or JSON into *omap / []any / scalars.
func parseOrdered(src string) (*omap, error) {
	var doc yaml.Node
	if err := yaml.Unmarshal([]byte(src), &doc); err != nil {
		return nil, err
	}
	if len(doc.Content) == 0 {
		return nil, fmt.Errorf("empty document")
	}
	budget := maxYAMLNodes
	v, err := convert(doc.Content[0], &budget, 0)
	if err != nil {
		return nil, err
	}
	m, ok := v.(*omap)
	if !ok {
		return nil, fmt.Errorf("expected an object at the top level")
	}
	return m, nil
}

func convert(n *yaml.Node, budget *int, depth int) (any, error) {
	if *budget -= 1 + len(n.Value)/100; *budget < 0 || depth > 100 {
		return nil, fmt.Errorf("document is too large or too deeply nested")
	}
	switch n.Kind {
	case yaml.AliasNode:
		return convert(n.Alias, budget, depth+1)
	case yaml.MappingNode:
		m := &omap{vals: map[string]any{}}
		for i := 0; i+1 < len(n.Content); i += 2 {
			k := n.Content[i].Value
			v, err := convert(n.Content[i+1], budget, depth+1)
			if err != nil {
				return nil, err
			}
			if _, dup := m.vals[k]; !dup {
				m.keys = append(m.keys, k)
			}
			m.vals[k] = v
		}
		return m, nil
	case yaml.SequenceNode:
		l := make([]any, 0, len(n.Content))
		for _, c := range n.Content {
			v, err := convert(c, budget, depth+1)
			if err != nil {
				return nil, err
			}
			l = append(l, v)
		}
		return l, nil
	}
	if tag := n.ShortTag(); tag == "!!float" || tag == "!!timestamp" {
		return n.Value, nil // as written: version 1.10 is not 1.1
	}
	var v any
	if err := n.Decode(&v); err != nil {
		return nil, fmt.Errorf("line %d: %w", n.Line, err)
	}
	return v, nil
}
