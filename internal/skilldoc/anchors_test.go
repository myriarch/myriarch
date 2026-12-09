// Copyright The Myriarch Authors
// SPDX-License-Identifier: Apache-2.0

package skilldoc

import (
	"html"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"testing"
	"unicode"

	"github.com/stretchr/testify/require"
)

// The functions in this file mirror the heading anchors of scripts/check-docs.py (prepare, heading_slug_text, github_slug and
// collect_anchors), so that a link that the skill guard accepts is a link that make docs-check accepts, and the other way round.

var (
	fenceLine     = regexp.MustCompile("^(\\s*)(`{3,}|~{3,})(.*)$")
	atxHeading    = regexp.MustCompile(`^ {0,3}(#{1,6})(?:[ \t]+(.*?))?(?:[ \t]+#+)?[ \t]*$`)
	inlineLink    = regexp.MustCompile(`!?\[([^\]]*)\]\([^)]*\)`)
	referenceLink = regexp.MustCompile(`\[([^\]]*)\]\[[^\]]*\]`)
	htmlTag       = regexp.MustCompile(`<[^>]+>`)
	escapedPunct  = regexp.MustCompile("\\\\([!-/:-@\\[-`{-~])")
	placeholder   = regexp.MustCompile("\x00([0-9]+)\x00")
	htmlComment   = regexp.MustCompile(`(?s)<!--.*?-->`)
	htmlNameAttr  = regexp.MustCompile(`(?i)<a\s[^>]*?\b(?:id|name)\s*=\s*(?:"([^"]+)"|'([^']+)')`)
)

// blank replaces every character but the newlines with a space.
func blank(s string) string {
	return strings.Map(func(r rune) rune {
		if r == '\n' {
			return r
		}
		return ' '
	}, s)
}

// blankFrontMatter empties the front matter (check-docs.py: blank_front_matter).
func blankFrontMatter(lines []string) {
	if len(lines) == 0 || lines[0] != "---" {
		return
	}
	for i := 1; i < len(lines); i++ {
		if lines[i] == "---" || lines[i] == "..." {
			for j := 0; j <= i; j++ {
				lines[j] = ""
			}
			return
		}
	}
}

// blankFences empties fenced code blocks with their fence lines; an unclosed fence runs to the end (check-docs.py: blank_fences).
func blankFences(lines []string) {
	var open string
	for i, line := range lines {
		m := fenceLine.FindStringSubmatch(line)
		if open == "" {
			if m != nil && !(m[2][0] == '`' && strings.Contains(m[3], "`")) {
				open = m[2]
				lines[i] = ""
			}
			continue
		}
		if m != nil && m[2][0] == open[0] && len(m[2]) >= len(open) && strings.TrimSpace(m[3]) == "" {
			open = ""
		}
		lines[i] = ""
	}
}

// replaceCodeSpans calls f for every code span (CODE_SPAN_RE of check-docs.py: a run of backticks that is not escaped and not part
// of a longer run, closed by a run of the same length) and replaces it with the result. The text of a span cannot be empty.
func replaceCodeSpans(s string, f func(span, content string) string) string {
	var out strings.Builder
	run := func(i int) int { // length of the run of backticks that starts at i
		j := i
		for j < len(s) && s[j] == '`' {
			j++
		}
		return j - i
	}
	for i := 0; i < len(s); {
		if s[i] != '`' {
			out.WriteByte(s[i])
			i++
			continue
		}
		n := run(i)
		opener := i == 0 || s[i-1] != '\\'
		end := -1
		for j := i + n; opener && j < len(s); {
			if s[j] != '`' {
				j++
				continue
			}
			m := run(j)
			if m == n && j > i+n {
				end = j
				break
			}
			j += m
		}
		if end < 0 {
			out.WriteString(s[i : i+n])
			i += n
			continue
		}
		out.WriteString(f(s[i:end+n], s[i+n:end]))
		i = end + n
	}
	return out.String()
}

func isAlnum(b byte) bool {
	return b >= '0' && b <= '9' || b >= 'a' && b <= 'z' || b >= 'A' && b <= 'Z'
}

// stripUnderscoreEmphasis removes _emphasis_ (check-docs.py: (?<![A-Za-z0-9])_+([^_].*?)_+(?![A-Za-z0-9])).
func stripUnderscoreEmphasis(s string) string {
	var out strings.Builder
	for i := 0; i < len(s); {
		if s[i] != '_' || i > 0 && isAlnum(s[i-1]) {
			out.WriteByte(s[i])
			i++
			continue
		}
		j := i
		for j < len(s) && s[j] == '_' {
			j++
		}
		matched := false
		if j < len(s) && s[j] != '\n' {
			for k := j + 1; k < len(s) && !matched; k++ {
				if s[k] == '\n' {
					break
				}
				if s[k] != '_' {
					continue
				}
				e := k
				for e < len(s) && s[e] == '_' {
					e++
				}
				for t := e; t > k; t-- { // the run of underscores backtracks one by one
					if t == len(s) || !isAlnum(s[t]) {
						out.WriteString(s[j:k])
						i, matched = t, true
						break
					}
				}
			}
		}
		if !matched {
			out.WriteString(s[i:j])
			i = j
		}
	}
	return out.String()
}

// headingSlugText is the plain text of a heading as GitHub renders it (check-docs.py: heading_slug_text).
func headingSlugText(raw string) string {
	var codes []string
	s := replaceCodeSpans(raw, func(_, content string) string {
		codes = append(codes, content)
		return "\x00" + strconv.Itoa(len(codes)-1) + "\x00"
	})
	s = inlineLink.ReplaceAllString(s, "$1")
	s = referenceLink.ReplaceAllString(s, "$1")
	s = htmlTag.ReplaceAllString(s, "")
	s = html.UnescapeString(s)
	s = strings.ReplaceAll(s, "*", "")
	s = stripUnderscoreEmphasis(s)
	s = escapedPunct.ReplaceAllString(s, "$1")
	s = placeholder.ReplaceAllStringFunc(s, func(m string) string {
		n, _ := strconv.Atoi(strings.Trim(m, "\x00"))
		return codes[n]
	})
	return strings.TrimSpace(s)
}

// githubSlug is the heading ID of a heading text (check-docs.py: github_slug).
func githubSlug(text string) string {
	var s strings.Builder
	for _, r := range strings.ToLower(text) {
		switch {
		case r == ' ':
			s.WriteByte('-')
		case r == '-' || r == '_' || unicode.IsLetter(r) || unicode.IsNumber(r):
			s.WriteRune(r)
		}
	}
	return s.String()
}

// anchorsOf returns the heading IDs of a Markdown text, and the IDs of its <a id> and <a name> anchors (check-docs.py:
// collect_anchors): headings in code blocks, comments and front matter do not count, a repeated ID gets -1, -2, ...
func anchorsOf(text string) map[string]bool {
	lines := strings.Split(strings.NewReplacer("\r\n", "\n", "\r", "\n").Replace(text), "\n")
	blankFrontMatter(lines)
	blankFences(lines)
	headings := htmlComment.ReplaceAllStringFunc(strings.Join(lines, "\n"), blank)

	ids, used := map[string]bool{}, map[string]int{}
	for _, l := range strings.Split(headings, "\n") {
		m := atxHeading.FindStringSubmatch(l)
		if m == nil {
			continue
		}
		slug := githubSlug(headingSlugText(m[2]))
		if n, dup := used[slug]; dup {
			cand := slug + "-" + strconv.Itoa(n)
			for ids[cand] {
				n++
				cand = slug + "-" + strconv.Itoa(n)
			}
			used[slug] = n + 1
			slug = cand
		} else {
			used[slug] = 1
		}
		ids[slug] = true
	}
	// The <a> anchors are searched with the code spans of each paragraph blanked.
	var paragraph, links []string
	flush := func() {
		links = append(links, strings.Split(replaceCodeSpans(strings.Join(paragraph, "\n"), func(span, _ string) string { return blank(span) }), "\n")...)
		paragraph = nil
	}
	for _, l := range lines {
		if strings.TrimSpace(l) == "" {
			flush()
			links = append(links, l)
		} else {
			paragraph = append(paragraph, l)
		}
	}
	flush()
	for _, m := range htmlNameAttr.FindAllStringSubmatch(htmlComment.ReplaceAllStringFunc(strings.Join(links, "\n"), blank), -1) {
		ids[m[1]+m[2]] = true
	}
	return ids
}

// anchors returns the anchors of a page of the repository.
func anchors(t *testing.T, page string) map[string]bool {
	t.Helper()
	b, err := os.ReadFile(filepath.Join(root, page))
	require.NoError(t, err)
	return anchorsOf(string(b))
}

// TestAnchorRules: the table cases are headings and their IDs as scripts/check-docs.py computes them; a wrong ID is not found.
func TestAnchorRules(t *testing.T) {
	for _, c := range []struct{ name, doc, id string }{
		{"plain", "## Check first\n", "check-first"},
		{"code span keeps its text and its underscores", "## The `spec.update_x` block\n", "the-specupdate_x-block"},
		{"link text", "## See [the guide](x.md) now\n", "see-the-guide-now"},
		{"reference link", "## See [the guide][g] now\n\n[g]: x.md\n", "see-the-guide-now"},
		{"emphasis", "## A *bold* and _slanted_ word\n", "a-bold-and-slanted-word"},
		{"underscore inside a word stays", "## snake_case_name\n", "snake_case_name"},
		{"entity", "## Fish &amp; chips\n", "fish--chips"},
		{"html tag", "## A <b>tag</b>\n", "a-tag"},
		{"escaped punctuation", "## Why \\* matters\n", "why--matters"},
		{"closing hashes", "## Title ##\n", "title"},
		{"punctuation is dropped", "## What's new? (v0.4)\n", "whats-new-v04"},
		{"duplicate", "## Same\n\n## Same\n\n## Same\n", "same-2"},
		{"duplicate that collides", "## Same\n\n## Same-1\n\n## Same\n", "same-2"},
		{"html anchor", "<a id=\"custom\"></a>\n\n## X\n", "custom"},
		{"html anchor with single quotes", "<a name='other'></a>\n", "other"},
		{"heading after front matter", "---\ntitle: T\n---\n\n## After\n", "after"},
	} {
		t.Run(c.name, func(t *testing.T) {
			require.True(t, anchorsOf(c.doc)[c.id], "%q is not an anchor of %q: %v", c.id, c.doc, anchorsOf(c.doc))
		})
	}
	for _, c := range []struct{ name, doc, id string }{
		{"heading in a fence", "```\n## Hidden\n```\n", "hidden"},
		{"heading in front matter", "---\n# Hidden\n---\n", "hidden"},
		{"heading in a comment", "<!--\n## Hidden\n-->\n", "hidden"},
		{"anchor in a code span", "Text `<a id=\"hidden\">` here\n", "hidden"},
		{"seeded wrong ID", "## Check first\n", "check_first"},
		{"seeded raw markup", "## The *bold* word\n", "the-*bold*-word"},
		{"first duplicate has no suffix", "## Same\n\n## Same\n", "same-0"},
	} {
		t.Run("missing: "+c.name, func(t *testing.T) {
			require.False(t, anchorsOf(c.doc)[c.id], "%q is an anchor of %q", c.id, c.doc)
		})
	}
}
