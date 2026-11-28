// SPDX-License-Identifier: MIT

package payment

import (
	"strings"
	"testing"

	"github.com/krichle/chiptales/internal/tlv"
)

func hx(t *testing.T, s string) []byte {
	t.Helper()
	b, err := tlv.DecodeHex(s)
	if err != nil {
		t.Fatal(err)
	}
	return b
}

func TestDictionaryLoaded(t *testing.T) {
	// Every tag the specification requires must be in the dictionary.
	required := strings.Fields(`42 4F 50 56 57 5A 5F20 5F24 5F25 5F28 5F2A 5F2D 5F30 5F34 5F50 5F53 5F54
		5F55 5F56 61 6F 70 77 80 82 84 87 88 8A 8C 8D 8E 8F 90 91 92 93 94 95 9A 9C 9F02 9F03 9F07
		9F08 9F0A 9F0B 9F0D 9F0E 9F0F 9F10 9F11 9F12 9F13 9F17 9F1A 9F1E 9F1F 9F20 9F21 9F26 9F27
		9F32 9F33 9F34 9F35 9F36 9F37 9F38 9F40 9F42 9F44 9F45 9F46 9F47 9F48 9F49 9F4A 9F4B 9F4C
		9F4D 9F4E 9F4F 9F5D 9F66 9F68 9F69 9F6B 9F6C 9F6E 9F7C A5 BF0C`)
	for _, s := range required {
		tag, err := tlv.ParseTag(s)
		if err != nil {
			t.Fatal(err)
		}
		ti, ok := LookupTag(tag)
		if !ok {
			t.Errorf("tag %s missing from dictionary", s)
			continue
		}
		if ti.Name == "" || ti.Description == "" || len(ti.Where) == 0 {
			t.Errorf("tag %s has incomplete entry %+v", s, ti)
		}
	}
	if TagName(0x9F99) != "Unknown tag" {
		t.Error("unknown tag should be reported as such")
	}
}

func TestSearchTags(t *testing.T) {
	got := SearchTags("currency")
	if len(got) < 3 {
		t.Fatalf("search for currency found %d tags", len(got))
	}
	if len(SearchTags("")) != len(Tags()) {
		t.Error("empty search should list all tags")
	}
	if len(SimilarTags(0x9F99)) == 0 {
		t.Error("expected suggestions for 9F99")
	}
}

func TestCodeTables(t *testing.T) {
	tests := []struct {
		name string
		got  string
		want string
	}{
		{"country 203", mustCountry(t, "203").Name, "Czechia"},
		{"country 0040", mustCountry(t, "0040").Alpha2, "AT"},
		{"country 40", mustCountry(t, "40").Alpha2, "AT"},
		{"currency 203", mustCurrency(t, "0203").Code, "CZK"},
		{"currency 978", mustCurrency(t, "978").Code, "EUR"},
		{"language cs", mustLanguage(t, "cs"), "Czech"},
		{"language EN", mustLanguage(t, "EN"), "English"},
	}
	for _, tt := range tests {
		if tt.got != tt.want {
			t.Errorf("%s = %q, want %q", tt.name, tt.got, tt.want)
		}
	}
	if c, _ := LookupCurrency("392"); c.MinorUnits != 0 {
		t.Errorf("JPY minor units = %d", c.MinorUnits)
	}
	src := DataSources()
	for _, k := range []string{"countries", "currencies", "languages"} {
		if src[k].Retrieved == "" || src[k].URL == "" {
			t.Errorf("source for %s is not documented: %+v", k, src[k])
		}
	}
}

func mustCountry(t *testing.T, n string) Country {
	c, ok := LookupCountry(n)
	if !ok {
		t.Fatalf("country %s not found", n)
	}
	return c
}

func mustCurrency(t *testing.T, n string) Currency {
	c, ok := LookupCurrency(n)
	if !ok {
		t.Fatalf("currency %s not found", n)
	}
	return c
}

func mustLanguage(t *testing.T, n string) string {
	l, ok := LookupLanguage(n)
	if !ok {
		t.Fatalf("language %s not found", n)
	}
	return l.Name
}

func TestLookupAID(t *testing.T) {
	tests := []struct {
		aid, product, brand string
		ok                  bool
	}{
		{"A0000000031010", "Visa Credit/Debit", "Visa", true},
		{"A0000000032010", "Visa Electron", "Visa", true},
		{"A000000003101001", "Visa Credit/Debit", "Visa", true}, // extended AID
		{"A0000000049999", "Mastercard (unknown product)", "Mastercard", true},
		{"A0000002471001", "ICAO eMRTD (electronic passport)", "ICAO", true},
		{"D2760000850101", "", "", false},
	}
	for _, tt := range tests {
		app, ok := LookupAID(tt.aid)
		if ok != tt.ok || app.Product != tt.product || app.Brand != tt.brand {
			t.Errorf("LookupAID(%s) = %+v, %v", tt.aid, app, ok)
		}
	}
}

func TestCardKind(t *testing.T) {
	tests := []struct {
		aid, label, pref, want string
	}{
		{"A0000000032010", "", "", "debit"},
		{"A0000000031010", "VISA CREDIT", "", "credit"},
		{"A0000000041010", "Debit Mastercard", "", "debit"},
		{"A0000000041010", "MASTERCARD", "", ""},
		{"A0000000031010", "VISA", "Visa Prepaid", "prepaid"},
	}
	for _, tt := range tests {
		got, reason := CardKind(tt.aid, tt.label, tt.pref)
		if got != tt.want || reason == "" {
			t.Errorf("CardKind(%s,%q,%q) = %q (%s), want %q", tt.aid, tt.label, tt.pref, got, reason, tt.want)
		}
	}
}

func TestFormatAmount(t *testing.T) {
	tests := []struct {
		digits, cur string
		exp         int
		want        string
	}{
		{"000000034900", "203", -1, "349.00"},
		{"000000120000", "203", -1, "1,200.00"},
		{"000000001250", "978", -1, "12.50"},
		{"000000001250", "392", -1, "1,250"},
		{"000000000005", "203", -1, "0.05"},
		{"000000001250", "203", 0, "1,250"},
		{"000000000000", "203", -1, "0.00"},
	}
	for _, tt := range tests {
		if got := FormatAmount(tt.digits, tt.cur, tt.exp); got != tt.want {
			t.Errorf("FormatAmount(%s,%s,%d) = %s, want %s", tt.digits, tt.cur, tt.exp, got, tt.want)
		}
	}
}

func TestLuhn(t *testing.T) {
	tests := map[string]bool{
		"4111111111111111": true,
		"5555555555554444": true,
		"4111111111111112": false,
		"":                 false,
		"41a1":             false,
	}
	for in, want := range tests {
		if Luhn(in) != want {
			t.Errorf("Luhn(%q) != %v", in, want)
		}
	}
}

func TestDecodeSimple(t *testing.T) {
	ctx := &Context{AppCurrency: "0203", Exponent: -1}
	tests := []struct {
		tag     tlv.Tag
		hex     string
		value   string
		meaning string // substring, may be empty
	}{
		{0x5A, "4111111111111111", "4111 1111 1111 1111", "check digit is valid"},
		{0x5A, "4111111111111112", "4111 1111 1111 1112", ""},
		{0x5F24, "291231", "2029-12-31", ""},
		{0x9A, "261028", "2026-10-28", ""},
		{0x9F21, "140211", "14:02:11", ""},
		{0x5F28, "0203", "203", "Czechia"},
		{0x9F1A, "0040", "40", "Austria"},
		{0x5F2A, "0978", "978", "EUR"},
		{0x5F2D, "6373656E", "cs en", "Czech, English"},
		{0x5F30, "0201", "201", ""},
		{0x9F17, "03", "3 attempts left", ""},
		{0x9F36, "0042", "66", ""},
		{0x9F27, "80", "ARQC (online authorisation requested)", ""},
		{0x9F27, "40", "TC (approved offline)", ""},
		{0x9C, "01", "01", "Cash withdrawal"},
		{0x9F02, "000000034900", "349.00", "CZK"},
		{0x9F4D, "0B0A", "SFI 11, up to 10 records", ""},
		{0x87, "81", "1", "must confirm"},
		{0x50, "5649534120435245444954", "VISA CREDIT", ""},
		{0x4F, "A0000000031010", "A0000000031010", "Visa Credit/Debit"},
		{0x84, "315041592E5359532E4444463031", "1PAY.SYS.DDF01", "contact payment"},
		{0x9F35, "22", "22", "merchant"},
		{0x9F1F, "3031323334", "[hidden, 5 bytes]", "always hidden"},
		{0x9F20, "1234", "[hidden, 2 bytes]", "always hidden"},
		{0x5F34, "01", "01", ""},
	}
	for _, tt := range tests {
		d := Decode(tt.tag, hx(t, tt.hex), ctx)
		if d.Value != tt.value || !strings.Contains(d.Meaning, tt.meaning) {
			t.Errorf("Decode(%s, %s) = %q / %q, want %q / ~%q", tt.tag, tt.hex, d.Value, d.Meaning, tt.value, tt.meaning)
		}
	}
	if d := Decode(0x5A, hx(t, "4111111111111112"), ctx); len(d.Warnings) == 0 {
		t.Error("bad Luhn should warn")
	}
	if d := Decode(0x9F17, hx(t, "00"), ctx); len(d.Warnings) == 0 {
		t.Error("blocked PIN should warn")
	}
	if d := Decode(0x9F99, hx(t, "01"), ctx); d.Value != "" {
		t.Error("unknown tag should not be decoded")
	}
}

func TestDecodeRedact(t *testing.T) {
	ctx := &Context{Exponent: -1, Redact: true}
	for _, tag := range []tlv.Tag{0x5F20, 0x9F0B, 0x5F53, 0x5F54, 0x5F24} {
		d := Decode(tag, hx(t, "3239313233314141"), ctx)
		if d.Value != "[redacted]" {
			t.Errorf("tag %s with --redact = %q", tag, d.Value)
		}
	}
	d := Decode(0x57, hx(t, "4111111111111111D29122011234567890123F"), ctx)
	if strings.Contains(d.Value, "2029") || !strings.Contains(d.Value, "[redacted]") {
		t.Errorf("track 2 expiry not redacted: %q", d.Value)
	}
	ctx.Redact = false
	if d := Decode(0x5F20, hx(t, "444F452F4A4F484E2020"), ctx); d.Value != "DOE/JOHN" {
		t.Errorf("name = %q", d.Value)
	}
}

func TestBitFields(t *testing.T) {
	// AIP 1980: SDA, DDA, cardholder verification, CDA? no - 19 = 0001 1001.
	d := Decode(0x82, hx(t, "1980"), nil)
	set := map[string]bool{}
	for _, b := range d.Bits {
		if b.Set {
			set[b.Name] = true
		}
	}
	for _, want := range []string{
		"Terminal risk management must be performed",
		"Cardholder verification supported",
		"Combined DDA / application cryptogram (CDA) supported",
		"Contactless: EMV mode supported (kernel specific)",
	} {
		if !set[want] {
			t.Errorf("AIP 1980: %q not set (set: %v)", want, set)
		}
	}
	if set["Static data authentication (SDA) supported"] {
		t.Error("AIP 1980: SDA must not be set")
	}

	auc := Decode(0x9F07, hx(t, "FF00"), nil)
	n := 0
	for _, b := range auc.Bits {
		if b.Set {
			n++
			if b.Byte != 1 {
				t.Errorf("AUC FF00 set bit in byte %d", b.Byte)
			}
		}
	}
	if n != 8 {
		t.Errorf("AUC FF00 set bits = %d, want 8", n)
	}

	tvr := Decode(0x95, hx(t, "8000001000"), nil)
	var names []string
	for _, b := range tvr.Bits {
		if b.Set {
			names = append(names, b.Name)
		}
	}
	if len(names) != 2 || names[0] != "Offline data authentication was not performed" || names[1] != "Transaction randomly selected to go online" {
		t.Errorf("TVR bits = %v", names)
	}
	if !strings.Contains(Decode(0x9F0E, hx(t, "0000000000"), nil).Meaning, "declined offline") {
		t.Error("IAC denial meaning missing")
	}
}

func TestCVMList(t *testing.T) {
	ctx := &Context{AppCurrency: "0203", Exponent: -1}
	// X = 0, Y = 50000 (500.00), rules: 42 03 (online PIN if supported, next),
	// 1E 03 (signature if supported, fail), 1F 00 (no CVM, always).
	d := Decode(0x8E, hx(t, "0000000000000C35"+"4203"+"1E03"+"1F00"), ctx)
	if d.Value != "3 rules" || len(d.Items) != 5 {
		t.Fatalf("CVM = %+v", d)
	}
	if d.Items[1].Value != "31.25 CZK" {
		t.Errorf("amount Y = %q", d.Items[1].Value)
	}
	r1 := d.Items[2]
	if r1.Value != "Enciphered PIN checked online" || !strings.Contains(r1.Note, "if the terminal supports") || !strings.Contains(r1.Note, "try the next rule") {
		t.Errorf("rule 1 = %+v", r1)
	}
	if !strings.Contains(d.Items[3].Note, "verification fails") {
		t.Errorf("rule 2 = %+v", d.Items[3])
	}
	if bad := Decode(0x8E, hx(t, "00000000000000001F"), ctx); len(bad.Warnings) == 0 {
		t.Error("odd CVM list should warn")
	}
}

func TestAFL(t *testing.T) {
	d := Decode(0x94, hx(t, "08010100"+"10010301"+"18010200"), nil)
	if d.Value != "3 files, 6 records" || len(d.Items) != 3 {
		t.Fatalf("AFL = %+v", d)
	}
	if d.Items[1].Label != "SFI 2" || d.Items[1].Value != "records 1-3" || !strings.HasPrefix(d.Items[1].Note, "1 used") {
		t.Errorf("AFL item = %+v", d.Items[1])
	}
	if bad := Decode(0x94, hx(t, "080101"), nil); len(bad.Warnings) == 0 {
		t.Error("bad AFL should warn")
	}
}

func TestDOL(t *testing.T) {
	d := Decode(0x9F38, hx(t, "9F66049F02065F2A02"), nil)
	if d.Value != "3 objects, 12 bytes" || d.Items[0].Value != "Terminal Transaction Qualifiers (TTQ)" || d.Items[2].Note != "2 bytes" {
		t.Errorf("DOL = %+v", d)
	}
}

func TestTrack2(t *testing.T) {
	ctx := NewContext()
	d := Decode(0x57, hx(t, "4111111111111111D29122011234567890123F"), ctx)
	if !strings.HasPrefix(d.Value, "4111 1111 1111 1111  exp 2029-12  svc 201") {
		t.Errorf("track 2 value = %q", d.Value)
	}
	for _, it := range d.Items {
		if strings.Contains(it.Value, "1234567890123") {
			t.Fatalf("discretionary data leaked: %+v", it)
		}
	}
	last := d.Items[len(d.Items)-1]
	if last.Value != "[hidden, 13 digits]" {
		t.Errorf("discretionary item = %+v", last)
	}
	if bad := Decode(0x57, hx(t, "41111111"), ctx); !strings.HasPrefix(bad.Value, "[hidden") {
		t.Errorf("malformed track 2 must stay hidden, got %q", bad.Value)
	}
}

func TestTrack1(t *testing.T) {
	raw := []byte("B4111111111111111^DOE/JOHN^2912201000123456")
	d := Decode(0x56, raw, NewContext())
	if !strings.Contains(d.Value, "DOE/JOHN") {
		t.Errorf("track 1 = %q", d.Value)
	}
	for _, it := range d.Items {
		if strings.Contains(it.Value, "1000123456") {
			t.Fatalf("discretionary data leaked: %+v", it)
		}
	}
}

func TestServiceCode(t *testing.T) {
	items := ServiceCode("201")
	if len(items) != 3 || !strings.Contains(items[0].Value, "chip") || items[2].Value != "no restrictions" {
		t.Errorf("service code 201 = %+v", items)
	}
}
