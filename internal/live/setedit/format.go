package setedit

import (
	"bytes"
	"regexp"
	"strings"

	"gopkg.in/yaml.v3"
)

// encode writes the document as YAML, keeping the formatting of orig, the file as
// it was: yaml.v3 drops blank lines and the alignment of end-of-line
// comments, so every line that didn't change is put back exactly as it was
// written, with the blank lines before it. New list items (a scene, a
// grade, a motion) get a blank line before them when the file already
// spaces its items that way, or is new.
func encode(doc *yaml.Node, orig []byte) ([]byte, error) {
	var buf bytes.Buffer
	enc := yaml.NewEncoder(&buf)
	enc.SetIndent(2)
	if err := enc.Encode(doc); err != nil {
		return nil, err
	}
	if err := enc.Close(); err != nil {
		return nil, err
	}
	return restore(orig, buf.Bytes()), nil
}

// commentGap is the run of spaces before an end-of-line comment.
var commentGap = regexp.MustCompile(`(\S)[ \t]{2,}#(\s|$)`)

// norm is a line as yaml.v3 would write it: one space before an
// end-of-line comment, nothing at the end.
func norm(line string) string {
	return strings.TrimRight(commentGap.ReplaceAllString(line, "$1 #$2"), " \t")
}

// item reports whether line starts an item of a list one level in (a
// scene, a grade or a motion).
func item(line string) bool { return strings.HasPrefix(line, "  - ") }

func restore(orig, out []byte) []byte {
	// yaml.v3 puts blank lines of its own around comments, not always where
	// they were: they're dropped, and the original's put back.
	var newLines []string
	for _, l := range strings.Split(strings.TrimRight(string(out), "\n"), "\n") {
		if strings.TrimSpace(l) != "" {
			newLines = append(newLines, l)
		}
	}
	if len(bytes.TrimSpace(orig)) == 0 {
		return []byte(spaceItems(newLines))
	}

	// The original's lines, without blanks, each with how many blank lines
	// came before it. Whether list items are spaced is decided by the items
	// after the first of each list (comments above an item count as part of
	// it); a file with no such items is taken as spaced, as the examples are.
	var (
		old          []string
		keys         []string
		blanks       []int
		gap, compact int
	)
	pending := 0
	for _, l := range strings.Split(strings.TrimRight(string(orig), "\n"), "\n") {
		if strings.TrimSpace(l) == "" {
			pending++
			continue
		}
		if item(l) {
			start := len(old) // the item's first line, its comments included
			for start > 0 && strings.HasPrefix(old[start-1], "  #") {
				start--
			}
			before := pending
			if start < len(old) {
				before = blanks[start]
			}
			if start > 0 && !strings.HasSuffix(old[start-1], ":") {
				if before > 0 {
					gap++
				} else {
					compact++
				}
			}
		}
		old, keys, blanks = append(old, l), append(keys, norm(l)), append(blanks, pending)
		pending = 0
	}
	spaced := gap > 0 || compact == 0

	cur := make([]string, len(newLines))
	for i, l := range newLines {
		cur[i] = norm(l)
	}
	match := lcs(keys, cur)
	var b strings.Builder
	for i, l := range newLines {
		if j := match[i]; j >= 0 {
			if blanks[j] > 0 && i > 0 {
				b.WriteString("\n")
			}
			b.WriteString(old[j])
		} else {
			if spaced && item(l) && i > 0 {
				prev := strings.TrimSpace(newLines[i-1])
				if !strings.HasPrefix(prev, "#") && !strings.HasSuffix(prev, ":") {
					b.WriteString("\n")
				}
			}
			b.WriteString(l)
		}
		b.WriteString("\n")
	}
	return []byte(collapseBlanks(b.String()))
}

// spaceItems is a new file's lines, with a blank line after the header
// comment, before each list (scenes, grades, motions) and between its
// items.
func spaceItems(lines []string) string {
	isList := func(l string) bool {
		return l == "scenes:" || l == "grades:" || l == "motions:"
	}
	var b strings.Builder
	for i, l := range lines {
		if i > 0 {
			prev := lines[i-1]
			afterHeader := strings.HasPrefix(prev, "#") && !strings.HasPrefix(l, "#")
			if afterHeader || isList(l) || (item(l) && !isList(prev)) {
				b.WriteString("\n")
			}
		}
		b.WriteString(l)
		b.WriteString("\n")
	}
	return collapseBlanks(b.String())
}

// collapseBlanks leaves at most one blank line in a row.
func collapseBlanks(s string) string {
	for strings.Contains(s, "\n\n\n") {
		s = strings.ReplaceAll(s, "\n\n\n", "\n\n")
	}
	return s
}

// lcs matches the new lines to the old ones they are unchanged from: for
// each new line, the index of its old line, or -1. A longest common
// subsequence, so a line moves with its neighbors.
func lcs(old, cur []string) []int {
	n, m := len(old), len(cur)
	// dp[i][j] is the LCS length of old[i:] and cur[j:].
	dp := make([][]int32, n+1)
	for i := range dp {
		dp[i] = make([]int32, m+1)
	}
	for i := n - 1; i >= 0; i-- {
		for j := m - 1; j >= 0; j-- {
			if old[i] == cur[j] {
				dp[i][j] = dp[i+1][j+1] + 1
			} else {
				dp[i][j] = max(dp[i+1][j], dp[i][j+1])
			}
		}
	}
	match := make([]int, m)
	for j := range match {
		match[j] = -1
	}
	for i, j := 0, 0; i < n && j < m; {
		switch {
		case old[i] == cur[j]:
			match[j] = i
			i++
			j++
		case dp[i+1][j] >= dp[i][j+1]:
			i++
		default:
			j++
		}
	}
	return match
}
