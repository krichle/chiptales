// SPDX-License-Identifier: MIT

// Package payment knows the data objects of payment card applications: a
// dictionary of tags, lookup tables (countries, currencies, languages, AIDs)
// and decoders that turn raw values into readable explanations.
package payment

import (
	"embed"
	"encoding/json"
	"fmt"
	"sort"
	"strings"

	"github.com/krichle/chiptales/internal/tlv"
)

//go:embed data/*.json
var dataFS embed.FS

// TagInfo describes one tag from the dictionary.
type TagInfo struct {
	Tag         tlv.Tag  `json:"-"`
	TagHex      string   `json:"tag"`
	Name        string   `json:"name"`
	Format      string   `json:"format"`
	Where       []string `json:"where"`
	Description string   `json:"desc"`
}

// Country is an ISO 3166-1 entry.
type Country struct {
	Numeric string `json:"numeric"`
	Alpha2  string `json:"alpha2"`
	Alpha3  string `json:"alpha3"`
	Name    string `json:"name"`
}

// Currency is an ISO 4217 entry. MinorUnits is -1 when not applicable.
type Currency struct {
	Numeric    string `json:"numeric"`
	Code       string `json:"code"`
	Name       string `json:"name"`
	MinorUnits int    `json:"minor_units"`
}

// Language is an ISO 639 entry.
type Language struct {
	Alpha2 string `json:"alpha2"`
	Alpha3 string `json:"alpha3"`
	Name   string `json:"name"`
}

// App describes a known application identifier.
type App struct {
	AID     string `json:"aid"`
	Brand   string `json:"brand"`
	Product string `json:"product"`
	Kind    string `json:"kind"` // debit, credit, prepaid or "" when unknown
	// Category is empty for payment applications and names anything else,
	// e.g. "identity" for travel documents. The card reader only ever
	// selects payment applications.
	Category string `json:"category,omitempty"`
}

// IsPayment reports a payment application.
func (a App) IsPayment() bool { return a.Category == "" }

// Source documents where an embedded table came from.
type Source struct {
	Name      string `json:"source"`
	URL       string `json:"source_url"`
	Published string `json:"published"`
	Retrieved string `json:"retrieved"`
}

type codeTable[T any] struct {
	Source
	Entries []T `json:"entries"`
}

var db struct {
	tags       map[tlv.Tag]TagInfo
	tagList    []TagInfo
	countries  map[string]Country
	currencies map[string]Currency
	languages  map[string]Language
	aids       []App
	rids       map[string]string
	sources    map[string]Source
}

func init() {
	if err := load(); err != nil {
		// The data is embedded at build time, so this only fails for a broken build.
		panic("payment: embedded data: " + err.Error())
	}
}

func load() error {
	var tags struct {
		Tags []TagInfo `json:"tags"`
	}
	if err := readJSON("tags.json", &tags); err != nil {
		return err
	}
	db.tags = map[tlv.Tag]TagInfo{}
	for _, t := range tags.Tags {
		tag, err := tlv.ParseTag(t.TagHex)
		if err != nil {
			return fmt.Errorf("tags.json: %w", err)
		}
		if _, dup := db.tags[tag]; dup {
			return fmt.Errorf("tags.json: duplicate tag %s", t.TagHex)
		}
		t.Tag = tag
		db.tags[tag] = t
		db.tagList = append(db.tagList, t)
	}
	sort.Slice(db.tagList, func(i, j int) bool { return db.tagList[i].TagHex < db.tagList[j].TagHex })

	db.sources = map[string]Source{}

	var countries codeTable[Country]
	if err := readJSON("countries.json", &countries); err != nil {
		return err
	}
	db.countries = map[string]Country{}
	for _, c := range countries.Entries {
		db.countries[c.Numeric] = c
	}
	db.sources["countries"] = countries.Source

	var currencies codeTable[Currency]
	if err := readJSON("currencies.json", &currencies); err != nil {
		return err
	}
	db.currencies = map[string]Currency{}
	for _, c := range currencies.Entries {
		db.currencies[c.Numeric] = c
	}
	db.sources["currencies"] = currencies.Source

	var languages codeTable[Language]
	if err := readJSON("languages.json", &languages); err != nil {
		return err
	}
	db.languages = map[string]Language{}
	for _, l := range languages.Entries {
		db.languages[l.Alpha2] = l
	}
	db.sources["languages"] = languages.Source

	var aids struct {
		AIDs []App `json:"aids"`
		RIDs []struct {
			RID   string `json:"rid"`
			Brand string `json:"brand"`
		} `json:"rids"`
	}
	if err := readJSON("aids.json", &aids); err != nil {
		return err
	}
	db.aids = aids.AIDs
	// Longest AID first, so prefix matching finds the most specific entry.
	sort.Slice(db.aids, func(i, j int) bool { return len(db.aids[i].AID) > len(db.aids[j].AID) })
	db.rids = map[string]string{}
	for _, r := range aids.RIDs {
		db.rids[r.RID] = r.Brand
	}
	return nil
}

func readJSON(name string, v any) error {
	b, err := dataFS.ReadFile("data/" + name)
	if err != nil {
		return err
	}
	if err := json.Unmarshal(b, v); err != nil {
		return fmt.Errorf("%s: %w", name, err)
	}
	return nil
}

// LookupTag returns the dictionary entry for a tag.
func LookupTag(t tlv.Tag) (TagInfo, bool) {
	ti, ok := db.tags[t]
	return ti, ok
}

// TagName returns the tag's name, or "Unknown tag" when it is not in the dictionary.
func TagName(t tlv.Tag) string {
	if ti, ok := db.tags[t]; ok {
		return ti.Name
	}
	return "Unknown tag"
}

// Tags returns all dictionary entries sorted by tag.
func Tags() []TagInfo {
	return append([]TagInfo(nil), db.tagList...)
}

// SearchTags returns entries whose tag, name or description contains query
// (case-insensitive).
func SearchTags(query string) []TagInfo {
	q := strings.ToLower(strings.TrimSpace(query))
	if q == "" {
		return Tags()
	}
	var out []TagInfo
	for _, t := range db.tagList {
		if strings.Contains(strings.ToLower(t.TagHex), q) ||
			strings.Contains(strings.ToLower(t.Name), q) ||
			strings.Contains(strings.ToLower(t.Description), q) {
			out = append(out, t)
		}
	}
	return out
}

// SimilarTags suggests dictionary tags close to an unknown one: same first
// byte, or a shared hex prefix.
func SimilarTags(t tlv.Tag) []TagInfo {
	s := t.String()
	var out []TagInfo
	for _, ti := range db.tagList {
		if len(s) >= 2 && len(ti.TagHex) >= 2 && ti.TagHex[:2] == s[:2] && len(ti.TagHex) == len(s) {
			out = append(out, ti)
		}
	}
	if len(out) > 8 {
		out = out[:8]
	}
	return out
}

// LookupCountry finds a country by its numeric code ("203", "0203" or "40").
func LookupCountry(numeric string) (Country, bool) {
	c, ok := db.countries[normNumeric(numeric)]
	return c, ok
}

// LookupCountryAlpha finds a country by its two- or three-letter code.
func LookupCountryAlpha(code string) (Country, bool) {
	code = strings.ToUpper(strings.TrimSpace(code))
	for _, c := range db.countries {
		if c.Alpha2 == code || c.Alpha3 == code {
			return c, true
		}
	}
	return Country{}, false
}

// LookupCurrency finds a currency by its numeric code.
func LookupCurrency(numeric string) (Currency, bool) {
	c, ok := db.currencies[normNumeric(numeric)]
	return c, ok
}

// LookupLanguage finds a language by its two-letter code.
func LookupLanguage(alpha2 string) (Language, bool) {
	l, ok := db.languages[strings.ToLower(strings.TrimSpace(alpha2))]
	return l, ok
}

// KnownPaymentAIDs returns the payment AIDs of the dictionary as hex
// strings, longest first, for selecting applications one by one on a card
// without a directory (PSE or PPSE). Other applications, such as those of
// identity documents, are left out: reading from a reader is for payment
// cards only.
func KnownPaymentAIDs() []string {
	out := make([]string, 0, len(db.aids))
	for _, a := range db.aids {
		if a.IsPayment() {
			out = append(out, a.AID)
		}
	}
	return out
}

// LookupAID finds the most specific known application for an AID (hex).
// Unknown products of a known scheme still return the brand.
func LookupAID(aid string) (App, bool) {
	aid = strings.ToUpper(aid)
	for _, a := range db.aids {
		if strings.HasPrefix(aid, a.AID) {
			return a, true
		}
	}
	if len(aid) >= 10 {
		if brand, ok := db.rids[aid[:10]]; ok {
			return App{AID: aid, Brand: brand, Product: brand + " (unknown product)"}, true
		}
	}
	return App{}, false
}

// DataSources reports where the embedded ISO tables came from.
func DataSources() map[string]Source {
	out := map[string]Source{}
	for k, v := range db.sources {
		out[k] = v
	}
	return out
}

// normNumeric turns "0203", "203" or "40" into the three-digit form "203"/"040".
func normNumeric(s string) string {
	s = strings.TrimSpace(s)
	for len(s) > 3 && s[0] == '0' {
		s = s[1:]
	}
	for len(s) < 3 {
		s = "0" + s
	}
	return s
}
