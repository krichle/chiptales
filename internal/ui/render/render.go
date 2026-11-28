// SPDX-License-Identifier: MIT

// Package render turns the card model and decoded values into terminal
// output. Every string passes through the redaction Masker before it is
// written, so no command can print an unmasked card number by accident.
package render

import (
	"fmt"
	"io"
	"strings"

	"github.com/charmbracelet/lipgloss"

	"github.com/krichle/chiptales/internal/payment"
	"github.com/krichle/chiptales/internal/redact"
	"github.com/krichle/chiptales/internal/tlv"
	"github.com/krichle/chiptales/internal/ui/logo"
	"github.com/krichle/chiptales/internal/ui/style"
)

// Renderer collects output and writes it in one go on Flush.
type Renderer struct {
	T   *style.Theme
	M   *redact.Masker
	Raw bool

	// Logo selects how the big logo is drawn.
	Logo logo.Options
	// Command and Source fill the one-line banner of ordinary commands;
	// CardData adds the privacy state to it.
	Command, Source string
	CardData        bool

	w   io.Writer
	buf strings.Builder
}

// New returns a renderer writing to w.
func New(w io.Writer, t *style.Theme, m *redact.Masker, raw bool) *Renderer {
	if m == nil {
		m = redact.New(redact.Default)
	}
	return &Renderer{T: t, M: m, Raw: raw, w: w}
}

// Flush writes the collected output. The masker runs once more over the
// whole text as a safety net.
func (r *Renderer) Flush() error {
	_, err := io.WriteString(r.w, r.M.Apply(r.buf.String()))
	r.buf.Reset()
	return err
}

// String returns the collected output without writing it (for tests and TUI).
func (r *Renderer) String() string { return r.M.Apply(r.buf.String()) }

func (r *Renderer) line(s string)                        { r.buf.WriteString(s + "\n") }
func (r *Renderer) blank()                               { r.buf.WriteString("\n") }
func (r *Renderer) mask(s string) string                 { return r.M.Apply(s) }
func (r *Renderer) st(s lipgloss.Style, v string) string { return s.Render(r.mask(v)) }

// BigLogo writes the large logo (version, help, no arguments).
func (r *Renderer) BigLogo() {
	r.buf.WriteString(logo.Big(r.T, r.Logo))
	r.blank()
}

// PrivacyLabel names the redaction mode for banners.
func PrivacyLabel(m redact.Mode) string {
	switch m {
	case redact.Redact:
		return "redacted"
	case redact.Unmask:
		return "PAN NOT masked"
	}
	return "PAN masked"
}

// Banner writes the one-line header of ordinary commands.
func (r *Renderer) Banner() {
	privacy := ""
	if r.CardData {
		privacy = PrivacyLabel(r.M.Mode())
	}
	r.buf.WriteString(logo.Banner(r.T, r.Logo, r.Command, r.mask(r.Source), privacy))
	r.blank()
}

// Section writes a full-width section title.
func (r *Renderer) Section(title string) {
	r.line(r.T.Section(r.mask(title)))
}

// Sub writes a smaller heading.
func (r *Renderer) Sub(title string) {
	r.line(r.T.Accent.Render(r.mask(title)))
}

// Warn writes a warning line.
func (r *Renderer) Warn(msg string) {
	r.line(r.T.Warn.Render("! " + r.mask(msg)))
}

// Note writes a dimmed note.
func (r *Renderer) Note(msg string) {
	for _, l := range style.Wrap(r.mask(msg), r.T.Width-2) {
		r.line(r.T.Desc.Render(l))
	}
}

// NoteLine writes a dimmed note on one line, without wrapping, for messages
// that must appear exactly as written.
func (r *Renderer) NoteLine(msg string) {
	r.line(r.T.Desc.Render(r.mask(msg)))
}

// Plain writes text line by line, keeping its spacing.
func (r *Renderer) Plain(text string) {
	for _, l := range strings.Split(strings.TrimRight(text, "\n"), "\n") {
		r.line(r.mask(l))
	}
}

// hexWrap formats hex in chunks that fit the available width.
func hexWrap(h string, width int) []string {
	if width < 16 {
		width = 16
	}
	width -= width % 2
	var out []string
	for len(h) > width {
		out = append(out, h[:width])
		h = h[width:]
	}
	return append(out, h)
}

// Nodes writes a TLV tree. ctx supplies card-wide facts for decoding.
func (r *Renderer) Nodes(nodes []*tlv.Node, ctx *payment.Context, prefix string) {
	for i, n := range nodes {
		r.node(n, prefix, i == len(nodes)-1, ctx)
	}
}

func (r *Renderer) node(n *tlv.Node, prefix string, last bool, ctx *payment.Context) {
	g := r.T.G
	branch, cont := g.Branch, g.Pipe
	if last {
		branch, cont = g.Last, g.Space
	}
	child := prefix + cont
	info, known := payment.LookupTag(n.Tag)
	name := info.Name
	if !known {
		name = "unknown tag"
	}
	size := fmt.Sprintf("%d B", n.Len())
	head := prefix + branch + r.T.Tag.Render(n.Tag.String()) + "  " + r.T.Name.Render(name) + "  " + r.T.Dim.Render(size)

	// Constructed object: show its children.
	if n.Children != nil {
		r.line(head)
		r.Nodes(n.Children, ctx, child)
		return
	}

	d := payment.Decode(n.Tag, n.Value, ctx)
	value := d.Value
	if value == "" {
		value = tlv.Hex(n.Value)
	}
	indent := child + "   "
	avail := r.T.Width - lipgloss.Width(indent)

	valuePart := r.st(r.T.Value, value)
	if d.Meaning != "" {
		valuePart += "  " + r.T.Meaning.Render(g.Arrow+" "+r.mask(d.Meaning))
	}
	if lipgloss.Width(head)+2+lipgloss.Width(valuePart) <= r.T.Width {
		r.line(head + "  " + valuePart)
	} else {
		r.line(head)
		r.line(indent + r.st(r.T.Value, value))
		if d.Meaning != "" {
			for _, l := range style.Wrap(g.Arrow+" "+r.mask(d.Meaning), avail) {
				r.line(indent + r.T.Meaning.Render(l))
			}
		}
	}

	for _, it := range d.Items {
		text := r.st(r.T.Name, it.Label+": ") + r.st(r.T.Value, it.Value)
		note := ""
		if it.Note != "" {
			note = r.st(r.T.Desc, "("+it.Note+")")
		}
		switch {
		case note == "":
			r.line(indent + text)
		case lipgloss.Width(text)+2+lipgloss.Width(note) <= avail:
			r.line(indent + text + "  " + note)
		default:
			// Too long for one line: the note goes below, indented.
			r.line(indent + text)
			r.line(indent + "  " + note)
		}
	}
	r.bits(d.Bits, indent)
	for _, w := range d.Warnings {
		r.line(indent + r.T.Warn.Render("! "+r.mask(w)))
	}
	if n.ChildErr != nil {
		r.line(indent + r.T.Warn.Render("! content is not valid TLV: "+n.ChildErr.Error()))
	}
	if r.Raw || !known || n.ChildErr != nil {
		for _, l := range hexWrap(tlv.Hex(n.Value), avail-5) {
			r.line(indent + r.T.Dim.Render("hex ") + r.st(r.T.Hex, l))
		}
	}
	if known {
		for _, l := range style.Wrap(info.Description, avail) {
			r.line(indent + r.T.Desc.Render(r.mask(l)))
		}
	}
}

// bits lists bit-field meanings. Small fields list every bit; large ones
// (TVR, IAC) list only the set bits to stay readable.
func (r *Renderer) bits(bits []payment.Bit, indent string) {
	if len(bits) == 0 {
		return
	}
	showAll := len(bits) <= 12 || r.Raw
	hidden := 0
	for _, b := range bits {
		pos := fmt.Sprintf("%d.%d", b.Byte, b.Bit)
		switch {
		case b.Set:
			r.line(indent + r.T.OK.Render(r.T.G.Yes) + " " + r.T.Dim.Render(pos) + "  " + r.T.Name.Render(b.Name))
		case showAll:
			r.line(indent + r.T.Bad.Render(r.T.G.No+" "+pos+"  "+b.Name))
		default:
			hidden++
		}
	}
	if hidden > 0 {
		r.line(indent + r.T.Dim.Render(fmt.Sprintf("%s %d other conditions not set (--raw lists them)", r.T.G.No, hidden)))
	}
}

// KV writes aligned label/value rows.
type KV struct {
	Label, Value, Note string
	Warn               bool
}

// Table writes rows of labels and values, aligned.
func (r *Renderer) KVs(rows []KV, indent string) {
	w := 0
	for _, kv := range rows {
		if l := lipgloss.Width(kv.Label); l > w {
			w = l
		}
	}
	for _, kv := range rows {
		label := r.T.Name.Render(kv.Label + strings.Repeat(" ", w-lipgloss.Width(kv.Label)))
		valStyle := r.T.Value
		if kv.Warn {
			valStyle = r.T.Warn
		}
		line := indent + label + "  " + r.st(valStyle, kv.Value)
		if kv.Note == "" {
			r.line(line)
			continue
		}
		note := r.mask(kv.Note)
		if lipgloss.Width(line)+2+lipgloss.Width(note) <= r.T.Width {
			r.line(line + "  " + r.T.Desc.Render(note))
			continue
		}
		// The note does not fit: wrap it below the value column.
		r.line(line)
		pad := indent + strings.Repeat(" ", w+2)
		for _, l := range style.Wrap(note, r.T.Width-lipgloss.Width(pad)) {
			r.line(pad + r.T.Desc.Render(l))
		}
	}
}
