// SPDX-License-Identifier: MIT

package main

import (
	"fmt"
	"regexp"
	"strings"
	"unicode/utf8"
)

// block is one block of the Markdown subset the guides use.
type block struct {
	kind  string     // h1 h2 h3 h4 p list olist quote code table
	text  string     // headings, paragraphs and quotes
	items []string   // list items
	info  string     // info string of fenced code
	lines []string   // fenced code
	rows  [][]string // table rows; rows[0] is the header
}

var (
	listRe  = regexp.MustCompile(`^(- |\d+\. )`)
	cellSep = regexp.MustCompile(`^:?-+:?$`)
	linkRe  = regexp.MustCompile(`^\[([^\]]+)\]\(([^)\s]+)\)`)
	chapRe  = regexp.MustCompile(`^\d+\.\s+`)
	enumRe  = regexp.MustCompile(`^(\d+)\.`)
)

// parse splits Markdown into blocks: headings, paragraphs, lists (one level,
// with indented continuation lines), quotes, fenced code and tables.
func parse(md string) []block {
	lines := strings.Split(strings.ReplaceAll(md, "\r\n", "\n"), "\n")
	var out []block
	for i := 0; i < len(lines); {
		l := lines[i]
		switch {
		case strings.TrimSpace(l) == "":
			i++
		case strings.HasPrefix(l, "```"):
			j := i + 1
			for j < len(lines) && !strings.HasPrefix(lines[j], "```") {
				j++
			}
			out = append(out, block{kind: "code", info: strings.TrimSpace(l[3:]), lines: lines[i+1 : min(j, len(lines))]})
			i = j + 1
		case strings.HasPrefix(l, "#"):
			n := len(l) - len(strings.TrimLeft(l, "#"))
			out = append(out, block{kind: fmt.Sprintf("h%d", n), text: strings.TrimSpace(l[n:])})
			i++
		case strings.HasPrefix(l, "|"):
			var rows [][]string
			for ; i < len(lines) && strings.HasPrefix(lines[i], "|"); i++ {
				cells := splitRow(lines[i])
				if len(rows) == 1 && isSeparator(cells) {
					continue
				}
				rows = append(rows, cells)
			}
			out = append(out, block{kind: "table", rows: rows})
		case strings.HasPrefix(l, ">"):
			var parts []string
			for ; i < len(lines) && strings.HasPrefix(lines[i], ">"); i++ {
				parts = append(parts, strings.TrimSpace(strings.TrimPrefix(lines[i], ">")))
			}
			out = append(out, block{kind: "quote", text: strings.Join(parts, " ")})
		case listRe.MatchString(l):
			b := block{kind: "list"}
			if l[0] != '-' {
				b.kind = "olist"
			}
			for i < len(lines) {
				cur := lines[i]
				if m := listRe.FindString(cur); m != "" {
					b.items = append(b.items, strings.TrimSpace(cur[len(m):]))
				} else if strings.HasPrefix(cur, " ") && strings.TrimSpace(cur) != "" && len(b.items) > 0 {
					b.items[len(b.items)-1] += " " + strings.TrimSpace(cur)
				} else {
					break
				}
				i++
			}
			out = append(out, b)
		default:
			var parts []string
			for ; i < len(lines); i++ {
				cur := lines[i]
				if strings.TrimSpace(cur) == "" || strings.HasPrefix(cur, "```") || strings.HasPrefix(cur, "#") ||
					strings.HasPrefix(cur, "|") || strings.HasPrefix(cur, ">") || listRe.MatchString(cur) {
					break
				}
				parts = append(parts, strings.TrimSpace(cur))
			}
			out = append(out, block{kind: "p", text: strings.Join(parts, " ")})
		}
	}
	return out
}

func splitRow(l string) []string {
	l = strings.TrimSpace(l)
	l = strings.TrimSuffix(strings.TrimPrefix(l, "|"), "|")
	var cells []string
	var cur strings.Builder
	for i := 0; i < len(l); i++ {
		switch {
		case l[i] == '\\' && i+1 < len(l) && l[i+1] == '|':
			cur.WriteByte('|')
			i++
		case l[i] == '|':
			cells = append(cells, strings.TrimSpace(cur.String()))
			cur.Reset()
		default:
			cur.WriteByte(l[i])
		}
	}
	return append(cells, strings.TrimSpace(cur.String()))
}

func isSeparator(cells []string) bool {
	for _, c := range cells {
		if !cellSep.MatchString(c) {
			return false
		}
	}
	return true
}

// tstr is a Typst string literal.
func tstr(s string) string {
	s = strings.ReplaceAll(s, `\`, `\\`)
	return `"` + strings.ReplaceAll(s, `"`, `\"`) + `"`
}

// markupSpecial are the characters with a meaning in Typst markup; they are
// escaped in plain text. Quotes stay, so Typst sets typographic quotes.
const markupSpecial = "\\#*_`$<>@[]~/-=+"

// inline converts Markdown inline syntax (code, strong, emphasis, links) to
// Typst markup. Embedded expressions end with ";" so that the text after
// them cannot continue the expression.
func inline(s string) string {
	var b strings.Builder
	for i := 0; i < len(s); {
		switch {
		case s[i] == '`':
			if j := strings.IndexByte(s[i+1:], '`'); j >= 0 {
				b.WriteString("#raw(" + tstr(s[i+1:i+1+j]) + ");")
				i += j + 2
				continue
			}
		case strings.HasPrefix(s[i:], "**"):
			if j := strings.Index(s[i+2:], "**"); j > 0 {
				b.WriteString("#strong[" + inline(s[i+2:i+2+j]) + "];")
				i += j + 4
				continue
			}
		case s[i] == '*' || (s[i] == '_' && (i == 0 || s[i-1] == ' ' || s[i-1] == '(')):
			if j := strings.IndexByte(s[i+1:], s[i]); j > 0 && s[i+1] != ' ' {
				b.WriteString("#emph[" + inline(s[i+1:i+1+j]) + "];")
				i += j + 2
				continue
			}
		case s[i] == '[':
			if m := linkRe.FindStringSubmatch(s[i:]); m != nil {
				text := inline(m[1])
				if strings.HasPrefix(m[2], "http://") || strings.HasPrefix(m[2], "https://") {
					b.WriteString("#link(" + tstr(m[2]) + ")[" + text + "];")
				} else {
					b.WriteString(text) // links between Markdown files mean nothing in print
				}
				i += len(m[0])
				continue
			}
		}
		r, n := utf8.DecodeRuneInString(s[i:])
		if strings.ContainsRune(markupSpecial, r) {
			b.WriteByte('\\')
		}
		b.WriteRune(r)
		i += n
	}
	out := b.String()
	// "1. " at the start would become a numbered list.
	if m := enumRe.FindStringSubmatch(out); m != nil {
		out = m[1] + `\.` + out[len(m[0]):]
	}
	return out
}

// italicOnly returns the inside of a paragraph that is entirely emphasised.
func italicOnly(s string) (string, bool) {
	for _, d := range []string{"*", "_"} {
		if len(s) > 2 && strings.HasPrefix(s, d) && strings.HasSuffix(s, d) && !strings.HasPrefix(s, d+d) &&
			!strings.Contains(s[1:len(s)-1], d) {
			return s[1 : len(s)-1], true
		}
	}
	return "", false
}
