// SPDX-License-Identifier: MIT

package browse

import (
	"bytes"
	"fmt"
	"strings"

	"github.com/krichle/chiptales/internal/card"
	"github.com/krichle/chiptales/internal/payment"
	"github.com/krichle/chiptales/internal/redact"
	"github.com/krichle/chiptales/internal/tlv"
	"github.com/krichle/chiptales/internal/ui/render"
	"github.com/krichle/chiptales/internal/ui/style"
)

// item is one line of the tree.
type item struct {
	title    string
	children []*item
	expanded bool
	// detail renders the right-hand pane for the given width.
	detail func(width int) string
	depth  int
}

// row is a visible item with its tree position.
type row struct {
	it     *item
	prefix string
}

func (it *item) visible(g style.Glyphs, prefix string, last bool, top bool, out *[]row) {
	p := prefix
	if !top {
		if last {
			p += g.Last
		} else {
			p += g.Branch
		}
	}
	*out = append(*out, row{it: it, prefix: p})
	if !it.expanded {
		return
	}
	next := prefix
	if !top {
		if last {
			next += g.Space
		} else {
			next += g.Pipe
		}
	}
	for i, ch := range it.children {
		ch.visible(g, next, i == len(it.children)-1, false, out)
	}
}

// walk visits every item, expanded or not.
func (it *item) walk(fn func(*item, []*item)) {
	var rec func(*item, []*item)
	rec = func(x *item, path []*item) {
		fn(x, path)
		for _, ch := range x.children {
			rec(ch, append(append([]*item(nil), path...), x))
		}
	}
	rec(it, nil)
}

// builder creates the tree from the card model.
type builder struct {
	theme *style.Theme
	m     *redact.Masker
	raw   bool
}

func (b *builder) renderer(width int) (*render.Renderer, *bytes.Buffer) {
	var buf bytes.Buffer
	t := style.New(&buf, style.Options{NoColor: !b.theme.Color, ASCII: b.theme.ASCII, Width: width})
	if b.theme.Color {
		// The buffer is not a terminal; keep the colours of the real output.
		t = b.theme.WithWidth(width)
	}
	return render.New(&buf, t, b.m, b.raw), &buf
}

func (b *builder) text(lines ...string) func(int) string {
	return func(width int) string {
		r, _ := b.renderer(width)
		for _, l := range lines {
			r.Note(l)
		}
		return r.String()
	}
}

func (b *builder) build(c *card.Card) *item {
	root := &item{title: "Card", expanded: true, detail: b.text(
		"Source: "+c.Source+" "+c.SourceVersion,
		fmt.Sprintf("%d applications", len(c.Apps)),
		"",
		"Arrows move, Enter or Space folds a branch, / searches, n/N jump between matches, q quits.",
	)}
	if c.ATR != nil {
		raw := c.ATR
		root.children = append(root.children, &item{
			title: "ATR " + tlv.Hex(raw),
			detail: func(width int) string {
				r, _ := b.renderer(width)
				if a, err := atrParse(raw); err == nil {
					r.ATR(a)
				}
				return r.String()
			},
		})
	}
	for _, app := range c.Apps {
		root.children = append(root.children, b.app(app))
	}
	if len(c.Extra) > 0 {
		ex := &item{title: "Other card data", detail: b.text("Card-level data outside any application.")}
		ex.children = b.nodes(c.Extra, payment.NewContext())
		root.children = append(root.children, ex)
	}
	if len(c.Unrecognized) > 0 {
		un := &item{title: fmt.Sprintf("Unrecognised input (%d)", len(c.Unrecognized)), detail: b.text("Parts of the input that have no place in the card model.")}
		for _, u := range c.Unrecognized {
			u := u
			un.children = append(un.children, &item{
				title: strings.TrimSpace(u.Class + " " + u.Label),
				detail: b.text("Path: "+u.Path, "Class: "+u.Class, "Label: "+u.Label, "ID: "+u.ID,
					"Value: "+firstNonEmpty(tlv.Hex(u.Value), u.Text)),
			})
		}
		root.children = append(root.children, un)
	}
	return root
}

func firstNonEmpty(s ...string) string {
	for _, x := range s {
		if x != "" {
			return x
		}
	}
	return ""
}

func (b *builder) app(app *card.App) *item {
	ctx := payment.NewContext()
	ctx.Learn(app.AllNodes())
	ctx.Redact = b.m.Mode() == redact.Redact
	title := "Application " + render.AppTitle(app, b.theme.G.Dot)
	a := &item{title: title, expanded: !app.Directory, detail: b.text(title)}
	add := func(name, desc string, nodes []*tlv.Node) {
		if len(nodes) == 0 {
			return
		}
		sec := &item{title: name, expanded: true, detail: b.text(desc)}
		sec.children = b.nodes(nodes, ctx)
		a.children = append(a.children, sec)
	}
	add("Select response (FCI)", "Answer of the card to SELECT.", app.FCI)
	add("Processing options (GPO)", "Answer to GET PROCESSING OPTIONS.", app.GPO)
	add("GET DATA", "Values read one by one with GET DATA.", app.GetData)
	for _, rec := range app.Records {
		title := fmt.Sprintf("Record %d of file SFI %d", rec.Number, rec.SFI)
		sec := &item{title: title, detail: b.text(title, "Read with READ RECORD.")}
		sec.children = b.nodes(rec.Data, ctx)
		if rec.Raw != nil {
			sec.children = append(sec.children, &item{title: "raw (not TLV)", detail: b.text(tlv.Hex(rec.Raw))})
		}
		a.children = append(a.children, sec)
	}
	if app.Log != nil {
		lg := &item{title: fmt.Sprintf("Transaction log (%d records)", len(app.Log.Records))}
		c := &card.Card{Apps: []*card.App{app}}
		lg.detail = func(width int) string {
			r, _ := b.renderer(width)
			r.Log(c)
			return r.String()
		}
		a.children = append(a.children, lg)
	}
	return a
}

func (b *builder) nodes(nodes []*tlv.Node, ctx *payment.Context) []*item {
	var out []*item
	for _, n := range nodes {
		n := n
		title := n.Tag.String() + "  " + payment.TagName(n.Tag)
		if n.Children == nil {
			d := payment.Decode(n.Tag, n.Value, ctx)
			v := d.Value
			if v == "" {
				v = tlv.Hex(n.Value)
			}
			if len(v) > 40 {
				v = v[:37] + "..."
			}
			title += "  " + v
		}
		it := &item{
			title: b.m.Apply(title),
			detail: func(width int) string {
				r, _ := b.renderer(width)
				r.Nodes([]*tlv.Node{n}, ctx, "")
				return r.String()
			},
		}
		if n.Children != nil {
			it.expanded = true
			it.children = b.nodes(n.Children, ctx)
		}
		out = append(out, it)
	}
	return out
}
