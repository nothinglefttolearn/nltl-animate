package setedit

import (
	"slices"
	"strconv"

	"gopkg.in/yaml.v3"
)

// The editor changes the YAML as a node tree, never re-marshalling Go
// structs, so comments, key order and anything it doesn't know about stay
// as they were written.

// mapGet is the value node under key in mapping m, or nil.
func mapGet(m *yaml.Node, key string) *yaml.Node {
	if m == nil || m.Kind != yaml.MappingNode {
		return nil
	}
	for i := 0; i+1 < len(m.Content); i += 2 {
		if m.Content[i].Value == key {
			return m.Content[i+1]
		}
	}
	return nil
}

// mapHas reports whether mapping m has key.
func mapHas(m *yaml.Node, key string) bool { return mapGet(m, key) != nil }

// mapSet puts v under key in mapping m. An existing value keeps its place
// and its comments (only its contents change); a new key goes before the
// first existing key that comes after it in order, or at the end.
func mapSet(m *yaml.Node, key string, v *yaml.Node, order []string) {
	for i := 0; i+1 < len(m.Content); i += 2 {
		if m.Content[i].Value == key {
			old := m.Content[i+1]
			v.HeadComment, v.LineComment, v.FootComment = old.HeadComment, old.LineComment, old.FootComment
			m.Content[i+1] = v
			return
		}
	}
	k := &yaml.Node{Kind: yaml.ScalarNode, Tag: "!!str", Value: key}
	at := len(m.Content)
	if pos := slices.Index(order, key); pos >= 0 {
		for i := 0; i+1 < len(m.Content); i += 2 {
			if p := slices.Index(order, m.Content[i].Value); p > pos {
				at = i
				break
			}
		}
	}
	if at == 0 && len(m.Content) > 0 {
		// A comment above the first key is usually about the whole file: it
		// stays at the top.
		k.HeadComment, m.Content[0].HeadComment = m.Content[0].HeadComment, ""
	}
	m.Content = slices.Insert(m.Content, at, k, v)
}

// mapDel removes key from mapping m. Comments above the key go with it,
// unless it is the first key, whose head comment often describes the
// whole mapping: that moves to the next key.
func mapDel(m *yaml.Node, key string) {
	for i := 0; i+1 < len(m.Content); i += 2 {
		if m.Content[i].Value != key {
			continue
		}
		if i == 0 && len(m.Content) > 2 && m.Content[0].HeadComment != "" && m.Content[2].HeadComment == "" {
			m.Content[2].HeadComment = m.Content[0].HeadComment
		}
		m.Content = slices.Delete(m.Content, i, i+2)
		return
	}
}

// mapping is a new, empty mapping.
func mapping() *yaml.Node { return &yaml.Node{Kind: yaml.MappingNode, Tag: "!!map"} }

func str(s string) *yaml.Node {
	n := &yaml.Node{}
	n.SetString(s)
	return n
}

func num(v float64) *yaml.Node {
	return &yaml.Node{Kind: yaml.ScalarNode, Tag: numTag(v), Value: strconv.FormatFloat(v, 'f', -1, 64)}
}

func numTag(v float64) string {
	if v == float64(int64(v)) {
		return "!!int"
	}
	return "!!float"
}

func integer(v int) *yaml.Node {
	return &yaml.Node{Kind: yaml.ScalarNode, Tag: "!!int", Value: strconv.Itoa(v)}
}

func boolean(v bool) *yaml.Node {
	return &yaml.Node{Kind: yaml.ScalarNode, Tag: "!!bool", Value: strconv.FormatBool(v)}
}

// flowList is a list of strings written on one line, [a, b], as the
// examples write a scene's images.
func flowList(items []string) *yaml.Node {
	n := &yaml.Node{Kind: yaml.SequenceNode, Tag: "!!seq", Style: yaml.FlowStyle}
	for _, s := range items {
		n.Content = append(n.Content, str(s))
	}
	return n
}

// flowNums is a list of numbers on one line, like bpm_range: [125, 145].
func flowNums(items ...float64) *yaml.Node {
	n := &yaml.Node{Kind: yaml.SequenceNode, Tag: "!!seq", Style: yaml.FlowStyle}
	for _, v := range items {
		n.Content = append(n.Content, num(v))
	}
	return n
}

// clone is a deep copy of n.
func clone(n *yaml.Node) *yaml.Node {
	if n == nil {
		return nil
	}
	c := *n
	c.Content = make([]*yaml.Node, len(n.Content))
	for i, k := range n.Content {
		c.Content[i] = clone(k)
	}
	if n.Alias != nil {
		c.Alias = clone(n.Alias)
	}
	return &c
}

// field is one key of a mapping the editor writes: its value as the form
// had it before and after, its default, and how to write it.
type field[T comparable] struct {
	key       string
	before    T
	after     T
	def       T
	always    bool // written even when it is the default
	node      func(T) *yaml.Node
	isDefault func(T) bool // when set, used instead of == def
}

// apply writes one field into m: left alone when the form didn't change it
// (so a key written by hand stays, even at its default), else removed when
// it is back at its default, else set.
func (f field[T]) apply(m *yaml.Node, order []string) {
	if f.before == f.after && (mapHas(m, f.key) || !f.always) {
		return
	}
	atDefault := f.after == f.def
	if f.isDefault != nil {
		atDefault = f.isDefault(f.after)
	}
	if atDefault && !f.always {
		mapDel(m, f.key)
		return
	}
	mapSet(m, f.key, f.node(f.after), order)
}
