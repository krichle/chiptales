// SPDX-License-Identifier: MIT

package main

import (
	"os"
	"strings"
	"testing"
)

// The examples are generated from files relative to the repository root.
func TestMain(m *testing.M) {
	if err := os.Chdir("../.."); err != nil {
		panic(err)
	}
	os.Exit(m.Run())
}

func TestInline(t *testing.T) {
	tests := map[string]string{
		"plain text":                "plain text",
		"read-only, 2/3 #1":         `read\-only, 2\/3 \#1`,
		"use `--raw` now":           `use #raw("--raw"); now`,
		"**Bold** and *it*":         `#strong[Bold]; and #emph[it];`,
		"**`5F28`** is":             `#strong[#raw("5F28");]; is`,
		"see [docs](roadmap.md)":    "see docs",
		"[site](https://x.org/a)":   `#link("https://x.org/a")[site];`,
		"1. not a list":             `1\. not a list`,
		`quote "x" and \ and <a@b>`: `quote "x" and \\ and \<a\@b\>`,
		"NO_COLOR stays":            `NO\_COLOR stays`,
		"`a\"b`":                    `#raw("a\"b");`,
		"(_word_)":                  `(#emph[word];)`,
	}
	for in, want := range tests {
		if got := inline(in); got != want {
			t.Errorf("inline(%q) = %q, want %q", in, got, want)
		}
	}
}

func TestParse(t *testing.T) {
	md := "# Title\n\nIntro line one\nline two.\n\n## 1. Chapter\n\n- one\n  more\n- two\n\n1. first\n2. second\n\n" +
		"> **Note.** quoted\n> text\n\n| A | B |\n|---|---|\n| x \\| y | z |\n\n```terminal lines=1-2\nchiptales sw 6A82\n```\n\n*Caption.*\n"
	got := parse(md)
	var kinds []string
	for _, b := range got {
		kinds = append(kinds, b.kind)
	}
	if strings.Join(kinds, " ") != "h1 p h2 list olist quote table code p" {
		t.Fatalf("kinds = %v", kinds)
	}
	if got[1].text != "Intro line one line two." || got[3].items[0] != "one more" || got[4].items[1] != "second" {
		t.Errorf("paragraph or list joined wrongly: %+v", got[1:5])
	}
	if got[5].text != "**Note.** quoted text" || got[6].rows[1][0] != "x | y" || len(got[6].rows) != 2 {
		t.Errorf("quote or table wrong: %+v %+v", got[5], got[6])
	}
	if got[7].info != "terminal lines=1-2" || got[7].lines[0] != "chiptales sw 6A82" {
		t.Errorf("code block wrong: %+v", got[7])
	}
	if c, ok := italicOnly(got[8].text); !ok || c != "Caption." {
		t.Errorf("caption not recognised: %q", got[8].text)
	}
}

func TestParseANSI(t *testing.T) {
	line := " \x1b[1mValue\x1b[0m  \x1b[38;2;138;134;127mnote\x1b[0m \x1b[38;2;79;122;40m✓\x1b[0m \x1b[38;2;217;164;43m! warn\x1b[0m \x1b[1;38;2;1;2;3mx\x1b[0m"
	want := []segment{
		{text: " ", colour: "ink"},
		{text: "Value", colour: "ink", bold: true},
		{text: "  ", colour: "ink"},
		{text: "note", colour: "grey"},
		{text: " ", colour: "ink"},
		{text: "✓", colour: "green"},
		{text: " ", colour: "ink"},
		{text: "! warn", colour: "gold"},
		{text: " ", colour: "ink"},
		{text: "x", colour: "ink", bold: true},
	}
	got := parseANSI(line)
	if len(got) != len(want) {
		t.Fatalf("got %d segments %+v", len(got), got)
	}
	for i := range want {
		if got[i] != want[i] {
			t.Errorf("segment %d = %+v, want %+v", i, got[i], want[i])
		}
	}
}

func TestShape(t *testing.T) {
	raw := " #  \x1b[1mchiptales\x1b[0m\x1b[38;2;138;134;127m · sw\x1b[0m\nrule\n\na\nb\nc\nd\n"
	all := shape(raw, options{})
	if len(all) != 7 || !all[0][0].logo || plain(all[0][1:]) != " · sw" {
		t.Fatalf("banner not replaced by the logo: %+v", all[0])
	}
	cut := shape(raw, options{lines: [][2]int{{1, 2}, {5, 5}}})
	var texts []string
	for _, l := range cut {
		texts = append(texts, plain(l))
	}
	if strings.Join(texts, "|") != " · sw|rule|"+ellipsis+"|b|"+ellipsis {
		t.Errorf("selected lines = %q", texts)
	}
	if md := markdownLines(cut[:1]); md[0] != " ■  chiptales · sw" {
		t.Errorf("Markdown banner = %q", md[0])
	}
}

func TestParseOptions(t *testing.T) {
	o, err := parseOptions("terminal lines=1-3,7-9 columns=110")
	if err != nil || o.columns != 110 || len(o.lines) != 2 || o.lines[1] != [2]int{7, 9} {
		t.Errorf("parseOptions = %+v, %v", o, err)
	}
	for _, bad := range []string{"terminal lines=3-1", "terminal lines=x", "terminal columns=10", "terminal colour=1"} {
		if _, err := parseOptions(bad); err == nil {
			t.Errorf("%q should fail", bad)
		}
	}
}

func TestUpdateExamples(t *testing.T) {
	r, err := newRunner()
	if err != nil {
		t.Fatal(err)
	}
	defer r.close()
	md := "Text\n\n```terminal\nchiptales sw 63C2\nstale output\n```\n\nMore.\n"
	got, examples, err := updateExamples(md, r)
	if err != nil {
		t.Fatal(err)
	}
	if len(examples) != 1 || examples[0].command != "chiptales sw 63C2" {
		t.Fatalf("examples = %+v", examples)
	}
	if strings.Contains(got, "stale output") || !strings.Contains(got, "■  chiptales · sw") ||
		!strings.Contains(got, "63C2  matches 63CX") || !strings.HasSuffix(got, "```\n\nMore.\n") {
		t.Errorf("updated Markdown:\n%s", got)
	}
	// Running again changes nothing.
	again, _, err := updateExamples(got, r)
	if err != nil || again != got {
		t.Errorf("second run changed the Markdown (err %v)", err)
	}
	if _, _, err := updateExamples("```terminal\ngit status\n```\n", r); err == nil {
		t.Error("only chiptales commands may run")
	}
}

func TestTypstDocument(t *testing.T) {
	md := "# Guide\n\nCover text.\n\nNote text.\n\n## 1. First\n\n### Section\n\nBody.\n\n```\nchiptales version\n```\n\n*Caption.*\n\n" +
		"> **Careful.** text\n\n| A | B |\n|---|---|\n| 1 | 2 |\n"
	doc, err := typstDocument(parse(md), nil, "en", languages["en"], "v1.2.3")
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{
		`title: "Guide"`, "description: [Cover text.]",
		"notes: [This guide describes chiptales v1.2.3.\n\nNote text.]", `version: "Version v1.2.3"`,
		"\n= First\n", "\n== Section\n", `(t: "PS>`, "#caption[Caption.]",
		"#note[#strong[Careful.]; text]", "#guidetable((auto, 1fr), ([A], [B],), (([1], [2],),))",
	} {
		if !strings.Contains(doc, want) {
			t.Errorf("document lacks %q:\n%s", want, doc)
		}
	}
	if _, err := typstDocument(parse("# Only a title\n\n## 1. X\n"), nil, "en", languages["en"], "v1.2.3"); err == nil {
		t.Error("a guide without a cover paragraph must fail")
	}
}
