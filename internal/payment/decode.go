// SPDX-License-Identifier: MIT

package payment

import (
	"fmt"
	"strconv"
	"strings"
	"unicode"

	"github.com/krichle/chiptales/internal/tlv"
)

// Context carries card-wide facts that some decoders need.
type Context struct {
	// AppCurrency is the numeric application currency (9F42), used for the
	// amounts X and Y of the CVM List.
	AppCurrency string
	// Exponent is the application currency exponent (9F44), or -1 when the
	// card does not state it.
	Exponent int
	// Redact hides personal data (name, IBAN, BIC, expiry) in decoded values.
	Redact bool
}

// NewContext returns a context with no card-specific information.
func NewContext() *Context { return &Context{Exponent: -1} }

// Learn picks up 9F42 and 9F44 from parsed TLV nodes.
func (c *Context) Learn(nodes []*tlv.Node) {
	if n := tlv.Find(nodes, 0x9F42); n != nil {
		c.AppCurrency = bcd(n.Value)
	}
	if n := tlv.Find(nodes, 0x9F44); n != nil {
		if e, err := strconv.Atoi(bcd(n.Value)); err == nil {
			c.Exponent = e
		}
	}
}

// Decoded is the readable form of one value.
type Decoded struct {
	Value    string // short readable value
	Meaning  string // what the value means, in one sentence
	Bits     []Bit  // for bit fields: every defined bit, set or not
	Items    []Item // structured parts (track fields, CVM rules, AFL entries…)
	Warnings []string
}

// Bit is one defined bit of a bit field.
type Bit struct {
	Byte, Bit int
	Set       bool
	Name      string
}

// Item is one structured part of a decoded value.
type Item struct {
	Label string
	Value string
	Note  string
}

type decoder func(v []byte, ctx *Context) Decoded

// decoders is the registry: adding a decoder means writing a function and
// adding one line here.
var decoders = map[tlv.Tag]decoder{
	0x42:   decodeDigits,
	0x4F:   decodeAID,
	0x84:   decodeAID,
	0x50:   decodeText,
	0x56:   decodeTrack1,
	0x57:   decodeTrack2,
	0x9F6B: decodeTrack2,
	0x5A:   decodePAN,
	0x5F20: decodePersonalText,
	0x9F0B: decodePersonalText,
	0x5F24: decodeExpiry,
	0x5F25: decodeDate,
	0x9A:   decodeDate,
	0x9F21: decodeTime,
	0x5F28: decodeCountry,
	0x9F1A: decodeCountry,
	0x5F2A: decodeCurrency,
	0x9F42: decodeCurrency,
	0x9F44: decodeExponent,
	0x5F2D: decodeLanguages,
	0x5F30: decodeServiceCode,
	0x5F34: decodeDigits,
	0x5F53: decodePersonalText,
	0x5F54: decodePersonalText,
	0x5F55: decodeCountryAlpha,
	0x5F56: decodeCountryAlpha,
	0x82:   bitsDecoder(aipBits, "Security and verification features the card supports."),
	0x9F07: bitsDecoder(aucBits, "Where and for what the issuer allows the card to be used."),
	0x95:   bitsDecoder(tvrBits, "Checks that failed or conditions that occurred during the transaction."),
	0x9F0D: iacDecoder("If the terminal cannot reach the bank and any marked condition occurs, the transaction is declined."),
	0x9F0E: iacDecoder("If any marked condition occurs, the transaction is declined offline without asking the bank."),
	0x9F0F: iacDecoder("If any marked condition occurs, the transaction is sent online to the bank for approval."),
	0x9F66: bitsDecoder(ttqBits, "Contactless terminal capabilities sent to the card."),
	0x9F6C: bitsDecoder(ctqBits, "Contactless preferences of the card."),
	0x9F33: bitsDecoder(termCapBits, "What the terminal can do."),
	0x8E:   decodeCVMList,
	0x94:   decodeAFL,
	0x8C:   decodeDOL,
	0x8D:   decodeDOL,
	0x9F38: decodeDOL,
	0x9F49: decodeDOL,
	0x9F4F: decodeLogFormat,
	0x9F4A: decodeTagList,
	0x9F17: decodePINTries,
	0x9F36: decodeCounter,
	0x9F13: decodeCounter,
	0x9F27: decodeCID,
	0x9C:   decodeTransactionType,
	0x9F02: decodeAmount,
	0x9F03: decodeAmount,
	0x9F5D: decodeAmount,
	0x9F4D: decodeLogEntry,
	0x87:   decodePriority,
	0x88:   decodeSFI,
	0x8F:   decodeHexNumber,
	0x9F08: decodeVersion,
	0x9F11: decodeDigits,
	0x9F12: decodeText,
	0x9F4E: decodeText,
	0x5F50: decodeText,
	0x9F1E: decodeText,
	0x8A:   decodeText,
	0x9F32: decodeExponentRSA,
	0x9F47: decodeExponentRSA,
	0x9F35: decodeTerminalType,
	0x9F34: decodeCVMResults,
	0x9F1F: decodeHidden,
	0x9F20: decodeHidden,
	0x90:   decodeKeyMaterial,
	0x92:   decodeKeyMaterial,
	0x93:   decodeKeyMaterial,
	0x9F46: decodeKeyMaterial,
	0x9F48: decodeKeyMaterial,
	0x9F4B: decodeKeyMaterial,
}

// HasDecoder reports whether a dedicated decoder exists for the tag.
func HasDecoder(t tlv.Tag) bool {
	_, ok := decoders[t]
	return ok
}

// Decode explains a primitive value. Tags without a dedicated decoder fall
// back to the format from the dictionary; unknown tags yield an empty Value
// so the caller shows hex.
func Decode(t tlv.Tag, v []byte, ctx *Context) Decoded {
	if ctx == nil {
		ctx = NewContext()
	}
	if d, ok := decoders[t]; ok {
		return d(v, ctx)
	}
	if ti, ok := db.tags[t]; ok {
		switch ti.Format {
		case "a", "an", "ans":
			return decodeText(v, ctx)
		case "n", "cn":
			return decodeDigits(v, ctx)
		}
	}
	return Decoded{}
}

// ---- helpers --------------------------------------------------------------

// bcd returns the hex digits of b, which for BCD-coded numbers are the digits.
func bcd(b []byte) string { return tlv.Hex(b) }

// cnDigits returns compressed-numeric digits with the F padding removed.
func cnDigits(b []byte) string { return strings.TrimRight(tlv.Hex(b), "F") }

func printable(b []byte) string {
	var sb strings.Builder
	for _, c := range b {
		r := rune(c)
		if c < 0x20 || c == 0x7F || (c >= 0x80 && c < 0xA0) {
			sb.WriteRune('.')
			continue
		}
		if !unicode.IsPrint(r) && c < 0x80 {
			sb.WriteRune('.')
			continue
		}
		// Bytes 0xA0-0xFF are read as ISO 8859-1, the common default on cards.
		sb.WriteRune(r)
	}
	return sb.String()
}

func groupDigits(s string, n int) string {
	var parts []string
	for len(s) > n {
		parts = append(parts, s[:n])
		s = s[n:]
	}
	parts = append(parts, s)
	return strings.Join(parts, " ")
}

// FormatDate turns YYMMDD digits into YYYY-MM-DD. Years are taken as 20YY,
// which is right for every card that can still be read today.
func FormatDate(d string) (string, bool) {
	if len(d) != 6 {
		return d, false
	}
	m, err1 := strconv.Atoi(d[2:4])
	day, err2 := strconv.Atoi(d[4:6])
	if err1 != nil || err2 != nil || m < 1 || m > 12 || day < 1 || day > 31 {
		return d, false
	}
	return "20" + d[0:2] + "-" + d[2:4] + "-" + d[4:6], true
}

// FormatAmount turns BCD amount digits into a decimal string, using the
// exponent when known (>= 0) and otherwise the currency's minor units.
func FormatAmount(digits string, currency string, exponent int) string {
	digits = strings.TrimLeft(digits, "0")
	exp := exponent
	if exp < 0 {
		exp = 2
		if c, ok := LookupCurrency(currency); ok && c.MinorUnits >= 0 {
			exp = c.MinorUnits
		}
	}
	for len(digits) <= exp {
		digits = "0" + digits
	}
	whole, frac := digits[:len(digits)-exp], digits[len(digits)-exp:]
	whole = thousands(whole)
	if exp == 0 {
		return whole
	}
	return whole + "." + frac
}

func thousands(s string) string {
	if len(s) <= 3 {
		return s
	}
	var out []string
	for len(s) > 3 {
		out = append([]string{s[len(s)-3:]}, out...)
		s = s[:len(s)-3]
	}
	return strings.Join(append([]string{s}, out...), ",")
}

// CurrencyLabel returns "CZK" or the numeric code when unknown.
func CurrencyLabel(numeric string) string {
	if c, ok := LookupCurrency(numeric); ok {
		return c.Code
	}
	return numeric
}

// CountryLabel returns the country name or the numeric code when unknown.
func CountryLabel(numeric string) string {
	if c, ok := LookupCountry(numeric); ok {
		return c.Name
	}
	return numeric
}

// Luhn reports whether a digit string passes the Luhn check.
func Luhn(digits string) bool {
	if len(digits) < 2 {
		return false
	}
	sum := 0
	double := false
	for i := len(digits) - 1; i >= 0; i-- {
		c := digits[i]
		if c < '0' || c > '9' {
			return false
		}
		d := int(c - '0')
		if double {
			d *= 2
			if d > 9 {
				d -= 9
			}
		}
		sum += d
		double = !double
	}
	return sum%10 == 0
}

const redacted = "[redacted]"

func plural(n int, word string) string {
	if n == 1 {
		return "1 " + word
	}
	return fmt.Sprintf("%d %ss", n, word)
}

func bitsFrom(defs []bitDef, v []byte) []Bit {
	out := make([]Bit, 0, len(defs))
	for _, d := range defs {
		set := false
		if d.Byte-1 < len(v) {
			set = v[d.Byte-1]&(1<<(d.Bit-1)) != 0
		}
		out = append(out, Bit{Byte: d.Byte, Bit: d.Bit, Set: set, Name: d.Name})
	}
	return out
}

func countSet(bits []Bit) int {
	n := 0
	for _, b := range bits {
		if b.Set {
			n++
		}
	}
	return n
}

// ---- decoders -------------------------------------------------------------

func decodeText(v []byte, _ *Context) Decoded {
	return Decoded{Value: strings.TrimRight(printable(v), " ")}
}

func decodeDigits(v []byte, _ *Context) Decoded {
	return Decoded{Value: cnDigits(v)}
}

func decodePersonalText(v []byte, ctx *Context) Decoded {
	if ctx.Redact {
		return Decoded{Value: redacted, Meaning: "Hidden by --redact."}
	}
	return decodeText(v, ctx)
}

func decodeHidden(v []byte, _ *Context) Decoded {
	return Decoded{
		Value:   fmt.Sprintf("[hidden, %d bytes]", len(v)),
		Meaning: "Issuer discretionary data is always hidden by chiptales.",
	}
}

func decodeAID(v []byte, _ *Context) Decoded {
	aid := tlv.Hex(v)
	if string(v) == "1PAY.SYS.DDF01" {
		return Decoded{Value: "1PAY.SYS.DDF01", Meaning: "Payment System Environment: directory of contact payment applications."}
	}
	if string(v) == "2PAY.SYS.DDF01" {
		return Decoded{Value: "2PAY.SYS.DDF01", Meaning: "Proximity Payment System Environment: directory of contactless payment applications."}
	}
	if app, ok := LookupAID(aid); ok {
		return Decoded{Value: aid, Meaning: app.Product}
	}
	return Decoded{Value: aid, Meaning: "Application not in the built-in list."}
}

func decodePAN(v []byte, _ *Context) Decoded {
	pan := cnDigits(v)
	d := Decoded{Value: groupDigits(pan, 4)}
	if Luhn(pan) {
		d.Meaning = "Card number; the check digit is valid."
	} else {
		d.Meaning = "Card number."
		d.Warnings = append(d.Warnings, "The check digit (Luhn) does not match.")
	}
	return d
}

func decodeDate(v []byte, _ *Context) Decoded {
	s, ok := FormatDate(bcd(v))
	if !ok {
		return Decoded{Value: s, Warnings: []string{"Not a valid YYMMDD date."}}
	}
	return Decoded{Value: s}
}

func decodeExpiry(v []byte, ctx *Context) Decoded {
	if ctx.Redact {
		return Decoded{Value: redacted, Meaning: "Hidden by --redact."}
	}
	return decodeDate(v, ctx)
}

func decodeTime(v []byte, _ *Context) Decoded {
	s := bcd(v)
	if len(s) == 6 {
		return Decoded{Value: s[0:2] + ":" + s[2:4] + ":" + s[4:6]}
	}
	return Decoded{Value: s}
}

func decodeCountry(v []byte, _ *Context) Decoded {
	code := bcd(v)
	if c, ok := LookupCountry(code); ok {
		return Decoded{Value: strings.TrimLeft(code, "0"), Meaning: c.Name + " (" + c.Alpha2 + ")"}
	}
	return Decoded{Value: code, Warnings: []string{"Unknown country code."}}
}

func decodeCountryAlpha(v []byte, _ *Context) Decoded {
	code := strings.TrimSpace(printable(v))
	if c, ok := LookupCountryAlpha(code); ok {
		return Decoded{Value: code, Meaning: c.Name}
	}
	return Decoded{Value: code}
}

func decodeCurrency(v []byte, _ *Context) Decoded {
	code := bcd(v)
	if c, ok := LookupCurrency(code); ok {
		m := c.Name + " (" + c.Code + ")"
		if c.MinorUnits >= 0 {
			m += fmt.Sprintf(", %d decimal places", c.MinorUnits)
		}
		return Decoded{Value: strings.TrimLeft(code, "0"), Meaning: m}
	}
	return Decoded{Value: code, Warnings: []string{"Unknown currency code."}}
}

func decodeExponent(v []byte, _ *Context) Decoded {
	e := strings.TrimLeft(bcd(v), "0")
	if e == "" {
		e = "0"
	}
	return Decoded{Value: e, Meaning: "Amounts in the application currency have " + e + " decimal places."}
}

func decodeLanguages(v []byte, _ *Context) Decoded {
	s := strings.ToLower(printable(v))
	var codes, names []string
	for i := 0; i+1 < len(s); i += 2 {
		code := s[i : i+2]
		codes = append(codes, code)
		if l, ok := LookupLanguage(code); ok {
			names = append(names, l.Name)
		} else {
			names = append(names, code+" (unknown)")
		}
	}
	return Decoded{Value: strings.Join(codes, " "), Meaning: "Preferred languages: " + strings.Join(names, ", ") + "."}
}

// ServiceCode explains a three-digit service code.
func ServiceCode(sc string) []Item {
	if len(sc) != 3 {
		return nil
	}
	look := func(m map[byte]string, c byte) string {
		if s, ok := m[c]; ok {
			return s
		}
		return "reserved value"
	}
	return []Item{
		{Label: "Digit 1 = " + sc[0:1], Value: look(serviceCode1, sc[0]), Note: "where the card can be used"},
		{Label: "Digit 2 = " + sc[1:2], Value: look(serviceCode2, sc[1]), Note: "how transactions are authorised"},
		{Label: "Digit 3 = " + sc[2:3], Value: look(serviceCode3, sc[2]), Note: "allowed services and PIN"},
	}
}

func decodeServiceCode(v []byte, _ *Context) Decoded {
	sc := strings.TrimLeft(bcd(v), "0")
	for len(sc) < 3 {
		sc = "0" + sc
	}
	return Decoded{Value: sc, Items: ServiceCode(sc)}
}

// Track2 holds the parts of track 2 equivalent data.
type Track2 struct {
	PAN         string
	Expiry      string // YYMM
	ServiceCode string
	DiscLen     int // number of discretionary digits (never exposed)
}

// ParseTrack2 splits track 2 equivalent data at the D separator.
func ParseTrack2(v []byte) (Track2, bool) {
	s := cnDigits(v)
	i := strings.IndexByte(s, 'D')
	if i < 0 || len(s) < i+8 {
		return Track2{}, false
	}
	rest := s[i+1:]
	return Track2{PAN: s[:i], Expiry: rest[:4], ServiceCode: rest[4:7], DiscLen: len(rest) - 7}, true
}

func expiryYYMM(yymm string) string {
	if len(yymm) != 4 {
		return yymm
	}
	return "20" + yymm[:2] + "-" + yymm[2:]
}

func decodeTrack2(v []byte, ctx *Context) Decoded {
	t, ok := ParseTrack2(v)
	if !ok {
		return Decoded{Value: fmt.Sprintf("[hidden, %d bytes]", len(v)), Warnings: []string{"Track 2 data has no field separator; shown as hidden."}}
	}
	exp := expiryYYMM(t.Expiry)
	if ctx.Redact {
		exp = redacted
	}
	items := []Item{
		{Label: "PAN", Value: groupDigits(t.PAN, 4)},
		{Label: "Expiry", Value: exp},
		{Label: "Service code", Value: t.ServiceCode},
	}
	items = append(items, ServiceCode(t.ServiceCode)...)
	items = append(items, Item{Label: "Discretionary data", Value: fmt.Sprintf("[hidden, %d digits]", t.DiscLen), Note: "always hidden"})
	return Decoded{Value: groupDigits(t.PAN, 4) + "  exp " + exp + "  svc " + t.ServiceCode, Items: items}
}

// Track1 holds the parts of track 1 data.
type Track1 struct {
	PAN, Name, Expiry, ServiceCode string
	DiscLen                        int
}

// ParseTrack1 splits "B<PAN>^<NAME>^<YYMM><SVC><discretionary>".
func ParseTrack1(v []byte) (Track1, bool) {
	s := string(v)
	parts := strings.SplitN(s, "^", 3)
	if len(parts) != 3 || len(parts[2]) < 7 {
		return Track1{}, false
	}
	return Track1{
		PAN:         strings.TrimPrefix(parts[0], "B"),
		Name:        strings.TrimSpace(parts[1]),
		Expiry:      parts[2][:4],
		ServiceCode: parts[2][4:7],
		DiscLen:     len(parts[2]) - 7,
	}, true
}

func decodeTrack1(v []byte, ctx *Context) Decoded {
	t, ok := ParseTrack1(v)
	if !ok {
		return Decoded{Value: fmt.Sprintf("[hidden, %d bytes]", len(v)), Warnings: []string{"Track 1 data has an unexpected layout; shown as hidden."}}
	}
	name, exp := t.Name, expiryYYMM(t.Expiry)
	if ctx.Redact {
		name, exp = redacted, redacted
	}
	items := []Item{
		{Label: "PAN", Value: groupDigits(t.PAN, 4)},
		{Label: "Name", Value: name},
		{Label: "Expiry", Value: exp},
		{Label: "Service code", Value: t.ServiceCode},
		{Label: "Discretionary data", Value: fmt.Sprintf("[hidden, %d characters]", t.DiscLen), Note: "always hidden"},
	}
	return Decoded{Value: groupDigits(t.PAN, 4) + "  " + name, Items: items}
}

func bitsDecoder(defs []bitDef, meaning string) decoder {
	return func(v []byte, _ *Context) Decoded {
		bits := bitsFrom(defs, v)
		return Decoded{Value: tlv.Hex(v), Meaning: fmt.Sprintf("%s %d of %d listed features set.", meaning, countSet(bits), len(bits)), Bits: bits}
	}
}

func iacDecoder(meaning string) decoder {
	return func(v []byte, _ *Context) Decoded {
		bits := bitsFrom(tvrBits, v)
		return Decoded{Value: tlv.Hex(v), Meaning: meaning, Bits: bits}
	}
}

func decodeCVMList(v []byte, ctx *Context) Decoded {
	if len(v) < 8 || (len(v)-8)%2 != 0 {
		return Decoded{Value: tlv.Hex(v), Warnings: []string{"CVM List has an invalid length."}}
	}
	x := fmt.Sprintf("%d", uint32(v[0])<<24|uint32(v[1])<<16|uint32(v[2])<<8|uint32(v[3]))
	y := fmt.Sprintf("%d", uint32(v[4])<<24|uint32(v[5])<<16|uint32(v[6])<<8|uint32(v[7]))
	cur := CurrencyLabel(ctx.AppCurrency)
	items := []Item{
		{Label: "Amount X", Value: FormatAmount(x, ctx.AppCurrency, ctx.Exponent) + " " + cur},
		{Label: "Amount Y", Value: FormatAmount(y, ctx.AppCurrency, ctx.Exponent) + " " + cur},
	}
	rules := 0
	for i := 8; i+1 < len(v); i += 2 {
		rules++
		method := v[i] & 0x3F
		name, ok := cvmMethods[method]
		if !ok {
			switch {
			case method >= 0x20 && method <= 0x2F:
				name = fmt.Sprintf("Payment scheme specific method %02X", method)
			case method >= 0x30 && method <= 0x3E:
				name = fmt.Sprintf("Issuer specific method %02X", method)
			default:
				name = fmt.Sprintf("Reserved method %02X", method)
			}
		}
		cond, ok := cvmConditions[v[i+1]]
		if !ok {
			cond = fmt.Sprintf("condition %02X (reserved or scheme specific)", v[i+1])
		}
		onFail := "if it fails: verification fails"
		if v[i]&0x40 != 0 {
			onFail = "if it fails: try the next rule"
		}
		items = append(items, Item{Label: fmt.Sprintf("Rule %d", rules), Value: name, Note: cond + "; " + onFail})
	}
	return Decoded{Value: fmt.Sprintf("%d rules", rules), Meaning: "Rules are tried from top to bottom.", Items: items}
}

// AFLEntry is one entry of the Application File Locator.
type AFLEntry struct {
	SFI, First, Last, ODA int
}

// ParseAFL decodes the Application File Locator.
func ParseAFL(v []byte) ([]AFLEntry, error) {
	if len(v)%4 != 0 {
		return nil, fmt.Errorf("AFL length %d is not a multiple of 4", len(v))
	}
	var out []AFLEntry
	for i := 0; i < len(v); i += 4 {
		out = append(out, AFLEntry{SFI: int(v[i] >> 3), First: int(v[i+1]), Last: int(v[i+2]), ODA: int(v[i+3])})
	}
	return out, nil
}

func decodeAFL(v []byte, _ *Context) Decoded {
	entries, err := ParseAFL(v)
	if err != nil {
		return Decoded{Value: tlv.Hex(v), Warnings: []string{err.Error()}}
	}
	var items []Item
	total := 0
	for _, e := range entries {
		n := e.Last - e.First + 1
		if n < 0 {
			n = 0
		}
		total += n
		rng := fmt.Sprintf("records %d-%d", e.First, e.Last)
		if e.First == e.Last {
			rng = fmt.Sprintf("record %d", e.First)
		}
		items = append(items, Item{Label: fmt.Sprintf("SFI %d", e.SFI), Value: rng, Note: fmt.Sprintf("%d used for offline authentication", e.ODA)})
	}
	return Decoded{Value: fmt.Sprintf("%d files, %d records", len(entries), total), Meaning: "Records the terminal reads after GET PROCESSING OPTIONS.", Items: items}
}

func decodeDOL(v []byte, _ *Context) Decoded {
	dol, err := tlv.ParseDOL(v)
	var items []Item
	total := 0
	for _, e := range dol {
		total += e.Length
		items = append(items, Item{Label: e.Tag.String(), Value: TagName(e.Tag), Note: plural(e.Length, "byte")})
	}
	d := Decoded{Value: fmt.Sprintf("%d objects, %d bytes", len(dol), total), Meaning: "Data the card asks the terminal to send.", Items: items}
	if err != nil {
		d.Warnings = append(d.Warnings, err.Error())
	}
	return d
}

func decodeLogFormat(v []byte, ctx *Context) Decoded {
	d := decodeDOL(v, ctx)
	d.Meaning = "Fields of each transaction log record, in this order."
	return d
}

func decodeTagList(v []byte, _ *Context) Decoded {
	var items []Item
	for i := 0; i < len(v); {
		t, n, err := tlv.ReadTag(v[i:])
		if err != nil {
			return Decoded{Value: tlv.Hex(v), Items: items, Warnings: []string{err.Error()}}
		}
		items = append(items, Item{Label: t.String(), Value: TagName(t)})
		i += n
	}
	return Decoded{Value: fmt.Sprintf("%d tags", len(items)), Items: items}
}

func decodePINTries(v []byte, _ *Context) Decoded {
	if len(v) != 1 {
		return Decoded{Value: tlv.Hex(v)}
	}
	n := int(v[0])
	d := Decoded{Value: fmt.Sprintf("%d attempts left", n)}
	if n == 0 {
		d.Warnings = append(d.Warnings, "Offline PIN is blocked.")
	}
	return d
}

func decodeCounter(v []byte, _ *Context) Decoded {
	n := 0
	for _, b := range v {
		n = n<<8 | int(b)
	}
	return Decoded{Value: strconv.Itoa(n)}
}

// CryptogramType explains the Cryptogram Information Data byte.
func CryptogramType(b byte) string {
	switch b >> 6 {
	case 0:
		return "AAC (declined)"
	case 1:
		return "TC (approved offline)"
	case 2:
		return "ARQC (online authorisation requested)"
	}
	return "reserved"
}

func decodeCID(v []byte, _ *Context) Decoded {
	if len(v) != 1 {
		return Decoded{Value: tlv.Hex(v)}
	}
	d := Decoded{Value: CryptogramType(v[0])}
	if v[0]&0x08 != 0 {
		d.Items = append(d.Items, Item{Label: "Advice", Value: "required"})
	}
	reasons := map[byte]string{1: "service not allowed", 2: "PIN try limit exceeded", 3: "issuer authentication failed"}
	if r, ok := reasons[v[0]&0x07]; ok {
		d.Items = append(d.Items, Item{Label: "Reason", Value: r})
	}
	return d
}

// TransactionType names a transaction type code.
func TransactionType(code string) string {
	if s, ok := transactionTypes[code]; ok {
		return s
	}
	return "Type " + code
}

func decodeTransactionType(v []byte, _ *Context) Decoded {
	code := bcd(v)
	return Decoded{Value: code, Meaning: TransactionType(code)}
}

func decodeAmount(v []byte, ctx *Context) Decoded {
	return Decoded{Value: FormatAmount(bcd(v), ctx.AppCurrency, ctx.Exponent), Meaning: "Amount in the card currency (" + CurrencyLabel(ctx.AppCurrency) + ") unless stated otherwise."}
}

func decodeLogEntry(v []byte, _ *Context) Decoded {
	if len(v) != 2 {
		return Decoded{Value: tlv.Hex(v)}
	}
	return Decoded{Value: fmt.Sprintf("SFI %d, up to %d records", v[0], v[1]), Meaning: "The card keeps a transaction log."}
}

func decodePriority(v []byte, _ *Context) Decoded {
	if len(v) != 1 {
		return Decoded{Value: tlv.Hex(v)}
	}
	p := int(v[0] & 0x0F)
	d := Decoded{Value: strconv.Itoa(p)}
	if p == 0 {
		d.Meaning = "No priority given."
	} else {
		d.Meaning = fmt.Sprintf("Priority %d (1 is highest).", p)
	}
	if v[0]&0x80 != 0 {
		d.Meaning += " Cardholder must confirm the selection."
	}
	return d
}

func decodeSFI(v []byte, _ *Context) Decoded {
	if len(v) != 1 {
		return Decoded{Value: tlv.Hex(v)}
	}
	return Decoded{Value: strconv.Itoa(int(v[0]))}
}

func decodeHexNumber(v []byte, _ *Context) Decoded {
	return Decoded{Value: tlv.Hex(v)}
}

func decodeVersion(v []byte, _ *Context) Decoded {
	return Decoded{Value: tlv.Hex(v)}
}

func decodeExponentRSA(v []byte, _ *Context) Decoded {
	n := 0
	for _, b := range v {
		n = n<<8 | int(b)
	}
	return Decoded{Value: strconv.Itoa(n)}
}

func decodeKeyMaterial(v []byte, _ *Context) Decoded {
	return Decoded{Value: fmt.Sprintf("%d bytes", len(v)), Meaning: "Cryptographic data for offline authentication."}
}

func decodeTerminalType(v []byte, _ *Context) Decoded {
	s := bcd(v)
	if len(s) != 2 {
		return Decoded{Value: s}
	}
	op, ok1 := terminalTypeOperator[s[0]]
	env, ok2 := terminalTypeEnv[s[1]]
	if !ok1 || !ok2 {
		return Decoded{Value: s}
	}
	return Decoded{Value: s, Meaning: "Operated by " + op + ", " + env + "."}
}

func decodeCVMResults(v []byte, _ *Context) Decoded {
	if len(v) != 3 {
		return Decoded{Value: tlv.Hex(v)}
	}
	method := cvmMethods[v[0]&0x3F]
	results := map[byte]string{0: "unknown", 1: "failed", 2: "successful"}
	return Decoded{Value: tlv.Hex(v), Items: []Item{
		{Label: "Method", Value: method},
		{Label: "Condition", Value: cvmConditions[v[1]]},
		{Label: "Result", Value: results[v[2]]},
	}}
}
