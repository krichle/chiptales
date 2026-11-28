// SPDX-License-Identifier: MIT

package render

import (
	"fmt"
	"strings"

	"github.com/charmbracelet/lipgloss"
	"github.com/charmbracelet/lipgloss/table"

	"github.com/krichle/chiptales/internal/atr"
	"github.com/krichle/chiptales/internal/card"
	"github.com/krichle/chiptales/internal/payment"
	"github.com/krichle/chiptales/internal/redact"
	"github.com/krichle/chiptales/internal/tlv"
)

// Context returns the decoding context for an application.
func (r *Renderer) Context(app *card.App) *payment.Context {
	ctx := payment.NewContext()
	ctx.Learn(app.AllNodes())
	ctx.Redact = r.M.Mode() == redact.Redact
	return ctx
}

// AppTitle names an application, e.g. "A0000000031010 · Visa Credit/Debit".
func AppTitle(app *card.App, dot string) string {
	if app.Directory {
		return "Directory " + string(app.AID)
	}
	aid := tlv.Hex(app.AID)
	if a, ok := payment.LookupAID(aid); ok {
		return aid + " " + dot + " " + a.Product
	}
	return aid
}

// Show writes the whole card: every data object with its decoding.
func (r *Renderer) Show(c *card.Card) {
	r.Banner()
	r.cardSource(c)
	if c.ATR != nil {
		r.Section("Answer To Reset (ATR)")
		r.atrShort(c.ATR)
		r.blank()
	}
	for _, app := range c.Apps {
		ctx := r.Context(app)
		r.Section("Application " + AppTitle(app, r.T.G.Dot))
		if len(app.FCI) > 0 {
			r.Sub("Select response (FCI)")
			r.Nodes(app.FCI, ctx, "")
			r.blank()
		}
		if len(app.GPO) > 0 {
			r.Sub("Processing options (GET PROCESSING OPTIONS)")
			r.Nodes(app.GPO, ctx, "")
			r.blank()
		}
		if len(app.GetData) > 0 {
			r.Sub("GET DATA")
			r.Nodes(app.GetData, ctx, "")
			r.blank()
		}
		for _, rec := range app.Records {
			r.Sub(fmt.Sprintf("Record %d of file SFI %d", rec.Number, rec.SFI))
			if rec.Raw != nil {
				r.Warn("Record is not valid TLV; raw bytes:")
				for _, l := range hexWrap(tlv.Hex(rec.Raw), r.T.Width-4) {
					r.line("   " + r.st(r.T.Hex, l))
				}
			}
			r.Nodes(rec.Data, ctx, "")
			r.blank()
		}
		if app.Log != nil {
			r.Sub("Transaction log")
			r.line("   " + r.st(r.T.Value, fmt.Sprintf("%d records", len(app.Log.Records))) + "  " +
				r.T.Desc.Render("shown as a table by: "+r.logCommand()))
			if len(app.Log.Format) > 0 {
				r.Nodes([]*tlv.Node{{Tag: 0x9F4F, Value: app.Log.Format}}, ctx, "")
			}
			r.blank()
		}
	}
	if len(c.Extra) > 0 {
		r.Section("Other card data")
		r.Nodes(c.Extra, payment.NewContext(), "")
		r.blank()
	}
	r.unrecognized(c)
	r.warnings(c)
}

func (r *Renderer) cardSource(c *card.Card) {
	src := c.Source
	if c.SourceVersion != "" {
		src += " (Cardpeek " + c.SourceVersion + ")"
	}
	rows := []KV{{Label: "Source", Value: src}}
	// The banner already states the privacy mode; repeat it only as a warning.
	if r.M.Mode() == redact.Unmask {
		rows = append(rows, KV{Label: "Privacy", Value: "card number NOT masked (--unmask)", Warn: true})
	}
	r.KVs(rows, " ")
	r.blank()
}

func (r *Renderer) atrShort(raw []byte) {
	a, err := atr.Parse(raw)
	rows := []KV{{Label: "ATR", Value: tlv.Hex(raw)}}
	if err == nil {
		var protos []string
		for _, p := range a.Protocols {
			protos = append(protos, fmt.Sprintf("T=%d", p))
		}
		rows = append(rows, KV{Label: "Protocols", Value: strings.Join(protos, ", "), Note: a.Convention})
		if a.Known != nil {
			rows = append(rows, KV{Label: "Known card", Value: a.Known.Name})
		}
	}
	r.KVs(rows, " ")
	r.line(" " + r.T.Desc.Render("full analysis: chiptales atr \""+tlv.Hex(raw)+"\""))
}

func (r *Renderer) unrecognized(c *card.Card) {
	if len(c.Unrecognized) == 0 {
		return
	}
	r.Section("Unrecognised input")
	r.Note("These parts of the input have no place in the card model. They are listed so nothing is dropped silently.")
	for _, u := range c.Unrecognized {
		desc := strings.TrimSpace(strings.Join([]string{u.Class, u.Label, u.ID}, " "))
		r.line(" " + r.T.G.Dot + " " + r.st(r.T.Name, desc) + "  " + r.T.Dim.Render("in "+r.mask(u.Path)))
		switch {
		case u.Value != nil:
			for _, l := range hexWrap(tlv.Hex(u.Value), r.T.Width-8) {
				r.line("     " + r.st(r.T.Hex, l))
			}
		case u.Text != "":
			r.line("     " + r.st(r.T.Desc, u.Text))
		}
	}
	r.blank()
}

func (r *Renderer) warnings(c *card.Card) {
	for _, w := range c.Warnings {
		r.Warn(w)
	}
}

// find returns the first value of tag in the application.
func find(app *card.App, t tlv.Tag) []byte {
	if n := app.Find(t); n != nil {
		return n.Value
	}
	return nil
}

func decoded(app *card.App, t tlv.Tag, ctx *payment.Context) (payment.Decoded, bool) {
	v := find(app, t)
	if v == nil {
		return payment.Decoded{}, false
	}
	return payment.Decode(t, v, ctx), true
}

// Summary writes the most important facts of each payment application.
func (r *Renderer) Summary(c *card.Card) {
	r.Banner()
	apps := c.PaymentApps()
	if len(apps) == 0 {
		r.Warn("No payment application found in the input.")
		r.warnings(c)
		return
	}
	for _, app := range apps {
		r.summaryApp(app, c.Limited)
	}
	r.warnings(c)
}

// notRead is shown for an item that a limited read may have missed.
var notRead = KV{Value: "not read", Note: "limited mode; --gpo reads all records"}

func (r *Renderer) summaryApp(app *card.App, limited bool) {
	ctx := r.Context(app)
	aid := tlv.Hex(app.AID)
	label := strings.TrimSpace(string(find(app, 0x50)))
	pref := strings.TrimSpace(string(find(app, 0x9F12)))

	var rows []KV
	brand, product := "unknown", ""
	if a, ok := payment.LookupAID(aid); ok {
		brand, product = a.Brand, a.Product
	}
	rows = append(rows, KV{Label: "Brand", Value: brand, Note: product})

	kind, reason := payment.CardKind(aid, label, pref)
	if kind == "" {
		rows = append(rows, KV{Label: "Type", Value: "unknown", Note: "credit or debit is " + reason})
	} else {
		rows = append(rows, KV{Label: "Type", Value: strings.ToUpper(kind[:1]) + kind[1:], Note: reason})
	}

	t2v := find(app, 0x57)
	if t2v == nil {
		t2v = find(app, 0x9F6B)
	}
	t2, hasT2 := payment.Track2{}, false
	if t2v != nil {
		t2, hasT2 = payment.ParseTrack2(t2v)
	}

	switch {
	case find(app, 0x5A) != nil:
		d, _ := decoded(app, 0x5A, ctx)
		rows = append(rows, KV{Label: "Card number", Value: d.Value, Note: r.panNote()})
	case hasT2:
		rows = append(rows, KV{Label: "Card number", Value: payment.Decode(0x5A, mustHex(t2.PAN+padF(t2.PAN)), ctx).Value, Note: "from track 2; " + r.panNote()})
	case limited:
		rows = append(rows, KV{Label: "Card number", Value: notRead.Value, Note: notRead.Note})
	default:
		rows = append(rows, KV{Label: "Card number", Value: "not found"})
	}
	rows = append(rows, KV{Label: "Security code", Value: "not stored on the chip", Note: "the CVV/CVC is only printed on the card"})

	switch d, ok := decoded(app, 0x5F24, ctx); {
	case ok:
		rows = append(rows, KV{Label: "Expires", Value: d.Value})
	case hasT2:
		exp := "20" + t2.Expiry[:2] + "-" + t2.Expiry[2:]
		if ctx.Redact {
			exp = "[redacted]"
		}
		rows = append(rows, KV{Label: "Expires", Value: exp, Note: "from track 2"})
	case limited:
		rows = append(rows, KV{Label: "Expires", Value: notRead.Value, Note: notRead.Note})
	}
	if d, ok := decoded(app, 0x5F25, ctx); ok {
		rows = append(rows, KV{Label: "Valid from", Value: d.Value})
	}

	switch {
	case find(app, 0x5F20) != nil:
		d, _ := decoded(app, 0x5F20, ctx)
		rows = append(rows, KV{Label: "Cardholder", Value: d.Value})
	case find(app, 0x9F0B) != nil:
		d, _ := decoded(app, 0x9F0B, ctx)
		rows = append(rows, KV{Label: "Cardholder", Value: d.Value})
	default:
		if t1 := find(app, 0x56); t1 != nil {
			if t, ok := payment.ParseTrack1(t1); ok {
				name := t.Name
				if ctx.Redact {
					name = "[redacted]"
				}
				rows = append(rows, KV{Label: "Cardholder", Value: name, Note: "from track 1"})
			}
		} else if limited {
			rows = append(rows, KV{Label: "Cardholder", Value: notRead.Value, Note: notRead.Note})
		} else {
			rows = append(rows, KV{Label: "Cardholder", Value: "not stored on the chip", Note: "many cards leave the name out"})
		}
	}

	appName := label
	if pref != "" {
		appName = pref
	}
	rows = append(rows, KV{Label: "Application", Value: strings.TrimSpace(appName + " " + r.T.G.Dot + " " + aid)})
	if d, ok := decoded(app, 0x5F28, ctx); ok {
		rows = append(rows, KV{Label: "Issuer country", Value: d.Meaning})
	}
	if d, ok := decoded(app, 0x9F42, ctx); ok {
		rows = append(rows, KV{Label: "Currency", Value: d.Meaning})
	}
	if d, ok := decoded(app, 0x5F2D, ctx); ok {
		rows = append(rows, KV{Label: "Languages", Value: strings.TrimSuffix(strings.TrimPrefix(d.Meaning, "Preferred languages: "), ".")})
	}
	if d, ok := decoded(app, 0x9F17, ctx); ok {
		rows = append(rows, KV{Label: "PIN tries", Value: d.Value, Warn: len(d.Warnings) > 0})
	}
	if d, ok := decoded(app, 0x9F36, ctx); ok {
		note := "transaction counter"
		if lo, ok := decoded(app, 0x9F13, ctx); ok {
			note = "last online at " + lo.Value
		}
		rows = append(rows, KV{Label: "Transactions", Value: d.Value, Note: note})
	}
	sc := ""
	if v := find(app, 0x5F30); v != nil {
		sc = payment.Decode(0x5F30, v, ctx).Value
	} else if hasT2 {
		sc = t2.ServiceCode
	}
	if sc != "" {
		var parts []string
		for _, it := range payment.ServiceCode(sc) {
			parts = append(parts, it.Value)
		}
		rows = append(rows, KV{Label: "Service code", Value: sc, Note: strings.Join(parts, "; ")})
	}

	r.Section("Card summary " + r.T.G.Dot + " " + AppTitle(app, r.T.G.Dot))
	r.KVs(rows, " ")
	r.blank()

	if v := find(app, 0x9F07); v != nil {
		r.Sub("Allowed use (AUC 9F07)")
		r.bits(payment.Decode(0x9F07, v, ctx).Bits, " ")
		r.blank()
	}
	if v := find(app, 0x8E); v != nil {
		d := payment.Decode(0x8E, v, ctx)
		r.Sub("Cardholder verification (CVM List 8E)")
		var rules []KV
		for _, it := range d.Items {
			rules = append(rules, KV{Label: it.Label, Value: it.Value, Note: it.Note})
		}
		r.KVs(rules, " ")
		r.blank()
	}
	if v := find(app, 0x82); v != nil {
		r.Sub("Security features (AIP 82)")
		r.bits(payment.Decode(0x82, v, ctx).Bits, " ")
		r.blank()
	}
	if app.Log != nil {
		r.line(" " + r.T.Name.Render("Transaction log") + "  " + r.st(r.T.Value, fmt.Sprintf("%d records", len(app.Log.Records))) +
			"  " + r.T.Desc.Render("see: "+r.logCommand()))
		r.blank()
	}
}

func (r *Renderer) panNote() string {
	switch r.M.Mode() {
	case redact.Unmask:
		return "shown in full (--unmask)"
	default:
		return "masked; --unmask shows it in full"
	}
}

func padF(pan string) string {
	if len(pan)%2 == 1 {
		return "F"
	}
	return ""
}

func mustHex(s string) []byte {
	b, _ := tlv.DecodeHex(s)
	return b
}

// Log writes the transaction logs as tables.
func (r *Renderer) Log(c *card.Card) {
	r.Banner()
	found := false
	for _, app := range c.PaymentApps() {
		if app.Log == nil {
			continue
		}
		found = true
		ctx := r.Context(app)
		r.Section("Transaction log " + r.T.G.Dot + " " + AppTitle(app, r.T.G.Dot))
		entries, err := app.Log.Entries()
		if err != nil {
			r.Warn("Log format (9F4F) is invalid: " + err.Error())
			continue
		}
		if len(entries) == 0 {
			r.Note("The log is empty.")
			r.blank()
			continue
		}
		r.logTable(entries, ctx)
		r.blank()
	}
	if !found {
		apps := c.PaymentApps()
		r.Note("No transaction log found.")
		for _, app := range apps {
			reason := logMissingReason(app)
			if len(apps) > 1 {
				reason = AppTitle(app, r.T.G.Dot) + ": " + reason
			}
			r.Note(reason)
		}
	}
	r.warnings(c)
}

// logMissingReason tells, from the export alone, why an application has no
// log: the card keeps none, Cardpeek did not read it, or the records are in
// the export without being marked as a log.
func logMissingReason(app *card.App) string {
	n := app.Find(0x9F4D)
	if n == nil || len(n.Value) != 2 {
		return "The card does not announce one (tag 9F4D is missing from its answers), so it most likely keeps no log."
	}
	sfi, max := int(n.Value[0]), int(n.Value[1])
	count := 0
	for _, rec := range app.Records {
		if rec.SFI == sfi {
			count++
		}
	}
	if count > 0 {
		return fmt.Sprintf("The card announces a log in SFI %d with up to %d records (9F4D), and the export holds %d records of that file, "+
			"but Cardpeek did not mark them as a log, so chiptales cannot decode them; show lists them as records of SFI %d.",
			sfi, max, count, sfi)
	}
	return fmt.Sprintf("The card announces a log in SFI %d with up to %d records (9F4D), but the export contains none of its records: "+
		"Cardpeek did not read the log. Reading the card again may help.", sfi, max)
}

func (r *Renderer) logTable(entries []card.LogEntry, ctx *payment.Context) {
	headers := []string{"#", "Date", "Time", "Amount", "Currency", "Country", "Type", "ATC", "Merchant"}
	var rows [][]string
	for i, e := range entries {
		get := func(t tlv.Tag) string {
			if v, ok := e[t]; ok {
				return payment.Decode(t, v, ctx).Value
			}
			return ""
		}
		cur := ""
		amount := ""
		if v, ok := e[0x5F2A]; ok {
			cur = tlv.Hex(v)
		}
		if v, ok := e[0x9F02]; ok {
			exp := -1
			if strings.TrimLeft(cur, "0") == strings.TrimLeft(ctx.AppCurrency, "0") {
				exp = ctx.Exponent
			}
			amount = payment.FormatAmount(tlv.Hex(v), cur, exp)
		}
		country := ""
		if v, ok := e[0x9F1A]; ok {
			country = payment.CountryLabel(tlv.Hex(v))
		}
		typ := ""
		if v, ok := e[0x9C]; ok {
			typ = payment.TransactionType(tlv.Hex(v))
		}
		rows = append(rows, []string{
			fmt.Sprint(i + 1), get(0x9A), get(0x9F21), amount, payment.CurrencyLabel(cur),
			country, typ, get(0x9F36), strings.TrimSpace(get(0x9F4E)),
		})
	}
	// Drop columns the log format does not contain.
	keep := make([]bool, len(headers))
	for _, row := range rows {
		for j, v := range row {
			if v != "" {
				keep[j] = true
			}
		}
	}
	var hs []string
	var rs [][]string
	for j, h := range headers {
		if keep[j] {
			hs = append(hs, h)
		}
	}
	for _, row := range rows {
		var nr []string
		for j, v := range row {
			if keep[j] {
				nr = append(nr, r.mask(v))
			}
		}
		rs = append(rs, nr)
	}
	amountCol := -1
	for j, h := range hs {
		if h == "Amount" {
			amountCol = j
		}
	}
	if t := r.table(hs, rs, amountCol); lipgloss.Width(t) <= r.T.Width {
		r.line(t)
		return
	}
	r.logList(hs, rs)
}

// logList is the layout for narrow terminals: two lines per transaction
// instead of a table that would not fit.
func (r *Renderer) logList(headers []string, rows [][]string) {
	col := map[string]int{}
	for j, h := range headers {
		col[h] = j
	}
	get := func(row []string, h string) string {
		if j, ok := col[h]; ok {
			return row[j]
		}
		return ""
	}
	amountW := 0
	for _, row := range rows {
		if w := lipgloss.Width(get(row, "Amount")); w > amountW {
			amountW = w
		}
	}
	for _, row := range rows {
		amount := get(row, "Amount")
		amount = strings.Repeat(" ", amountW-lipgloss.Width(amount)) + amount
		first := fmt.Sprintf(" %2s  %s %s  ", get(row, "#"), get(row, "Date"), get(row, "Time"))
		line1 := r.T.Dim.Render(first) + r.st(r.T.Value, amount+" "+get(row, "Currency"))
		if c := get(row, "Country"); c != "" {
			line1 += "  " + r.st(r.T.Name, c)
		}
		if a := get(row, "ATC"); a != "" {
			line1 += "  " + r.T.Dim.Render("ATC "+a)
		}
		r.line(line1)
		var second []string
		for _, h := range []string{"Type", "Merchant"} {
			if v := get(row, h); v != "" {
				second = append(second, v)
			}
		}
		if len(second) > 0 {
			r.line("     " + r.st(r.T.Meaning, strings.Join(second, " "+r.T.G.Dot+" ")))
		}
	}
}

func (r *Renderer) table(headers []string, rows [][]string, rightCol int) string {
	// Like the tables in the documents (docs/brand.md): rules above, below
	// and under the header, no vertical lines.
	border := lipgloss.NormalBorder()
	if r.T.ASCII {
		border = lipgloss.ASCIIBorder()
	}
	t := table.New().
		Border(border).
		BorderLeft(false).BorderRight(false).BorderColumn(false).
		BorderStyle(r.T.Dim).
		Headers(headers...).
		Rows(rows...).
		StyleFunc(func(row, col int) lipgloss.Style {
			s := r.T.Renderer().NewStyle().Padding(0, 1)
			if row == table.HeaderRow {
				return s.Inherit(r.T.Title)
			}
			if col == rightCol {
				s = s.Align(lipgloss.Right).Inherit(r.T.Value)
			}
			return s
		})
	return t.Render()
}

// Tags writes the dictionary as a table.
func (r *Renderer) Tags(list []payment.TagInfo) {
	r.Banner()
	if len(list) == 0 {
		r.Note("No tag matches.")
		return
	}
	var rows [][]string
	for _, t := range list {
		rows = append(rows, []string{t.TagHex, t.Name, strings.Join(t.Where, ", ")})
	}
	r.line(r.table([]string{"Tag", "Name", "Found in"}, rows, -1))
	r.Note(fmt.Sprintf("%d tags. Details: chiptales tag <tag>", len(list)))
}

// Tag writes one dictionary entry.
func (r *Renderer) Tag(t payment.TagInfo) {
	r.Section("Tag " + t.TagHex)
	rows := []KV{
		{Label: "Name", Value: t.Name},
		{Label: "Format", Value: formatName(t.Format)},
		{Label: "Found in", Value: strings.Join(t.Where, ", ")},
		{Label: "Structure", Value: map[bool]string{true: "constructed (contains other tags)", false: "primitive (holds a value)"}[t.Tag.Constructed()]},
	}
	if payment.HasDecoder(t.Tag) {
		rows = append(rows, KV{Label: "Decoder", Value: "yes, chiptales explains its value"})
	}
	r.KVs(rows, " ")
	r.blank()
	r.Note(t.Description)
}

func formatName(f string) string {
	names := map[string]string{
		"a": "alphabetic", "an": "alphanumeric", "ans": "alphanumeric with special characters",
		"n": "numeric (BCD)", "cn": "compressed numeric", "b": "binary", "var": "variable",
		"template": "template", "dol": "data object list", "taglist": "list of tags",
	}
	if n, ok := names[f]; ok {
		return n
	}
	return f
}

// logCommand is the command that shows the log of the card on screen.
func (r *Renderer) logCommand() string {
	if r.Command == "read" {
		return "chiptales read --log"
	}
	return "chiptales log <file>"
}
