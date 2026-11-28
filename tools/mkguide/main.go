// SPDX-License-Identifier: MIT

// Command mkguide turns a Markdown user guide into a PDF that follows the
// document rules of docs/brand.md. It converts the Markdown subset the guides
// use to Typst, fills the template guide.typ and runs "typst compile" with
// the fonts from assets/fonts only, so every computer renders the same PDF.
// Example output marked as "terminal" is generated from the real program on
// the synthetic test card and written back into the Markdown first.
//
//	go run ./tools/mkguide
//	go run ./tools/mkguide -in docs-cs/navod.md -out docs-cs/chiptales-navod.pdf -lang cs
//	go run ./tools/mkguide -check     (CI: are the examples in the Markdown current?)
//
// Typst (https://typst.app) must be installed; -typst points to it when it
// is not on the PATH.
package main

import (
	_ "embed"
	"flag"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"

	"github.com/krichle/chiptales/internal/about"
)

//go:embed guide.typ
var template string

// labels are the fixed texts of the cover, contents and back cover.
type labels struct {
	userGuide, version, contents, tagline, describes, describesDev, licences string
}

var languages = map[string]labels{
	"en": {
		userGuide:    "User guide",
		version:      "Version %s",
		contents:     "Contents",
		tagline:      "What your card has been trying to tell you.",
		describes:    "This guide describes chiptales %s.",
		describesDev: "This guide describes the development version of chiptales.",
		licences:     "Code: MIT License · Documentation: CC BY 4.0 · Name and logo: all rights reserved",
	},
	"cs": {
		userGuide:    "Uživatelská příručka",
		version:      "Verze %s",
		contents:     "Obsah",
		tagline:      "Co vám vaše karta celou dobu chtěla říct.",
		describes:    "Tento návod popisuje chiptales %s.",
		describesDev: "Tento návod popisuje vývojovou verzi chiptales.",
		licences:     "Kód: MIT · Dokumentace: CC BY 4.0 · Název a logo: všechna práva vyhrazena",
	},
}

func main() {
	in := flag.String("in", filepath.Join("docs", "user-guide.md"), "Markdown source")
	out := flag.String("out", filepath.Join("docs", "chiptales-user-guide.pdf"), "PDF to write")
	lang := flag.String("lang", "en", "document language (en or cs)")
	typst := flag.String("typst", "typst", "path to the typst program")
	check := flag.Bool("check", false, "only check that the examples in the Markdown are up to date")
	keep := flag.String("keep", "", "also write the Typst sources into this folder")
	flag.Parse()
	if err := run(*in, *out, *lang, *typst, *keep, *check); err != nil {
		fmt.Fprintln(os.Stderr, "mkguide:", err)
		os.Exit(1)
	}
}

func run(in, out, lang, typst, keep string, check bool) error {
	l, ok := languages[lang]
	if !ok {
		return fmt.Errorf("unknown language %q", lang)
	}
	src, err := os.ReadFile(in)
	if err != nil {
		return err
	}
	r, err := newRunner()
	if err != nil {
		return err
	}
	defer r.close()
	md := strings.ReplaceAll(string(src), "\r\n", "\n")
	updated, examples, err := updateExamples(md, r)
	if err != nil {
		return err
	}
	if updated != md {
		if check {
			return fmt.Errorf("the examples in %s are out of date; run go run ./tools/mkguide", in)
		}
		if err := os.WriteFile(in, []byte(updated), 0o644); err != nil {
			return err
		}
		fmt.Println("updated the examples in", in)
	}
	if check {
		return nil
	}

	doc, err := typstDocument(parse(updated), examples, lang, l, about.Version())
	if err != nil {
		return err
	}
	dir, err := os.MkdirTemp("", "chiptales-guide")
	if err != nil {
		return err
	}
	defer os.RemoveAll(dir)
	files := map[string]string{"main.typ": doc, "guide.typ": template}
	for _, v := range []string{"light", "dark"} {
		svg, err := os.ReadFile(filepath.Join("assets", "brand", "chiptales-lockup-"+v+".svg"))
		if err != nil {
			return err
		}
		files["lockup-"+v+".svg"] = string(svg)
	}
	for name, data := range files {
		if err := os.WriteFile(filepath.Join(dir, name), []byte(data), 0o644); err != nil {
			return err
		}
		if keep != "" {
			if err := os.MkdirAll(keep, 0o755); err != nil {
				return err
			}
			if err := os.WriteFile(filepath.Join(keep, name), []byte(data), 0o644); err != nil {
				return err
			}
		}
	}
	fonts, err := filepath.Abs(filepath.Join("assets", "fonts"))
	if err != nil {
		return err
	}
	absOut, err := filepath.Abs(out)
	if err != nil {
		return err
	}
	c := exec.Command(typst, "compile", "--root", dir, "--font-path", fonts, "--ignore-system-fonts",
		filepath.Join(dir, "main.typ"), absOut)
	if msg, err := c.CombinedOutput(); err != nil {
		return fmt.Errorf("%s: %v\n%s", typst, err, msg)
	}
	fmt.Println("wrote", out)
	return nil
}

// typstDocument builds main.typ. The text before the first chapter is the
// front matter: the title, a paragraph for the cover and notes for the
// contents page.
func typstDocument(blocks []block, examples []example, lang string, l labels, version string) (string, error) {
	var title string
	var front []string
	i := 0
	for ; i < len(blocks) && blocks[i].kind != "h2"; i++ {
		switch blocks[i].kind {
		case "h1":
			title = blocks[i].text
		case "p":
			front = append(front, inline(blocks[i].text))
		default:
			return "", fmt.Errorf("only a title and paragraphs may come before the first chapter")
		}
	}
	if len(front) == 0 {
		return "", fmt.Errorf("the guide needs a paragraph before the first chapter for the cover")
	}
	describes := fmt.Sprintf(l.describes, version)
	if version == "dev" {
		describes = l.describesDev
	}
	notes := append([]string{inline(describes)}, front[1:]...)

	var b strings.Builder
	b.WriteString("#import \"guide.typ\": *\n")
	fmt.Fprintf(&b, "#show: guide.with(\n  lang: %s,\n  title: %s,\n", tstr(lang), tstr(title))
	fmt.Fprintf(&b, "  labels: (userguide: %s, version: %s, contents: %s, url: %s, copyright: %s, licences: %s),\n",
		tstr(l.userGuide), tstr(fmt.Sprintf(l.version, version)), tstr(l.contents),
		tstr(strings.TrimPrefix(about.URL, "https://")), tstr("© "+about.Year+" "+about.Author),
		tstr(l.licences))
	fmt.Fprintf(&b, "  tagline: %s,\n  description: [%s],\n  notes: [%s],\n)\n\n",
		tstr(l.tagline), front[0], strings.Join(notes, "\n\n"))

	next := 0
	prev := ""
	for ; i < len(blocks); i++ {
		bl := blocks[i]
		switch bl.kind {
		case "h1":
			return "", fmt.Errorf("only one title (#) is allowed")
		case "h2":
			b.WriteString("= " + inline(chapRe.ReplaceAllString(bl.text, "")) + "\n\n")
		case "h3":
			b.WriteString("== " + inline(bl.text) + "\n\n")
		case "h4":
			b.WriteString("=== " + inline(bl.text) + "\n\n")
		case "p":
			if c, ok := italicOnly(bl.text); ok && prev == "code" {
				b.WriteString("#caption[" + inline(c) + "]\n\n")
			} else {
				b.WriteString(inline(bl.text) + "\n\n")
			}
		case "list", "olist":
			marker := "- "
			if bl.kind == "olist" {
				marker = "+ "
			}
			for _, it := range bl.items {
				b.WriteString(marker + inline(it) + "\n")
			}
			b.WriteString("\n")
		case "quote":
			b.WriteString("#note[" + inline(bl.text) + "]\n\n")
		case "table":
			b.WriteString(typstTable(bl.rows) + "\n\n")
		case "code":
			if strings.HasPrefix(bl.info, "terminal") {
				if next >= len(examples) {
					return "", fmt.Errorf("terminal block without generated output")
				}
				b.WriteString(typstExample(examples[next]) + "\n\n")
				next++
			} else {
				b.WriteString(typstCode(bl.lines) + "\n\n")
			}
		}
		prev = bl.kind
	}
	return b.String(), nil
}

func typstTable(rows [][]string) string {
	n := len(rows[0])
	cols := strings.Repeat("auto, ", n-1) + "1fr"
	cell := func(s string) string { return "[" + inline(s) + "]" }
	var head, body []string
	for _, c := range rows[0] {
		head = append(head, cell(c))
	}
	for _, r := range rows[1:] {
		var cs []string
		for k := 0; k < n; k++ {
			v := ""
			if k < len(r) {
				v = r[k]
			}
			cs = append(cs, cell(v))
		}
		body = append(body, "("+strings.Join(cs, ", ")+",)")
	}
	return fmt.Sprintf("#guidetable((%s), (%s,), (%s,))", cols, strings.Join(head, ", "), strings.Join(body, ", "))
}

// typstSegments writes one line of an example as a Typst array.
func typstSegments(segs []segment) string {
	var parts []string
	for _, s := range segs {
		if s.logo {
			parts = append(parts, `(img: "lockup")`)
			continue
		}
		t := strings.ReplaceAll(s.text, " ", " ") // keep the columns
		parts = append(parts, fmt.Sprintf("(t: %s, c: %s, b: %t)", tstr(t), tstr(s.colour), s.bold))
	}
	if len(parts) == 0 {
		return "()"
	}
	return "(" + strings.Join(parts, ", ") + ",)"
}

// exampleSize fits the given number of columns into the text width
// (170 mm minus the 6 mm insets, with some room for glyphs from the fallback
// font; IBM Plex Mono advances 0.6 em).
func exampleSize(columns int) string {
	size := 152.0 / 25.4 * 72 / (0.6 * float64(columns))
	return fmt.Sprintf("%.2fpt", min(size, 8.6))
}

func typstExample(ex example) string {
	lines := []string{typstSegments(promptLine(ex.command)), "()"}
	for _, l := range ex.lines {
		lines = append(lines, typstSegments(l))
	}
	return fmt.Sprintf("#example(size: %s, (\n  %s,\n))", exampleSize(ex.columns), strings.Join(lines, ",\n  "))
}

// promptLine shows a command as typed in PowerShell, like the sample layout.
func promptLine(command string) []segment {
	return []segment{{text: "PS> ", colour: "grey"}, {text: command, colour: "ink"}}
}

// typstCode sets a plain code block: commands get the prompt, lines of the
// interactive mode keep theirs.
func typstCode(lines []string) string {
	var out []string
	cols := defaultColumns
	for _, l := range lines {
		cols = max(cols, len([]rune(l))+4)
		switch {
		case strings.TrimSpace(l) == "":
			out = append(out, "()")
		case strings.HasPrefix(l, "chiptales> "):
			out = append(out, typstSegments([]segment{{text: "chiptales> ", colour: "grey"}, {text: strings.TrimPrefix(l, "chiptales> "), colour: "ink"}}))
		default:
			out = append(out, typstSegments(promptLine(l)))
		}
	}
	return fmt.Sprintf("#example(size: %s, (\n  %s,\n))", exampleSize(cols), strings.Join(out, ",\n  "))
}
