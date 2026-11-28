// SPDX-License-Identifier: MIT

// Command gendata converts the official ISO code lists into the small JSON
// tables embedded in chiptales. It is a development tool, run by hand when the
// source lists are refreshed; the program itself never touches the network.
//
// Download the three sources into one directory first:
//
//	iso4217.xml   https://www.six-group.com/dam/download/financial-information/data-center/iso-currrency/lists/list-one.xml
//	iso639-2.txt  https://www.loc.gov/standards/iso639-2/ISO-639-2_utf-8.txt
//	m49.html      https://unstats.un.org/unsd/methodology/m49/overview/
//
// then run:
//
//	go run ./tools/gendata -src <dir> -retrieved 2026-11-01
//
// Only codes and English names are kept (plus minor units for currencies),
// never any descriptive text from the standards.
package main

import (
	"encoding/json"
	"encoding/xml"
	"flag"
	"fmt"
	"html"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"time"
)

type table[T any] struct {
	Source    string `json:"source"`
	SourceURL string `json:"source_url"`
	Published string `json:"published,omitempty"`
	Retrieved string `json:"retrieved"`
	Entries   []T    `json:"entries"`
}

type country struct {
	Numeric string `json:"numeric"`
	Alpha2  string `json:"alpha2"`
	Alpha3  string `json:"alpha3"`
	Name    string `json:"name"`
}

type currency struct {
	Numeric    string `json:"numeric"`
	Code       string `json:"code"`
	Name       string `json:"name"`
	MinorUnits int    `json:"minor_units"` // -1 when the list says "N.A."
}

type language struct {
	Alpha2 string `json:"alpha2"`
	Alpha3 string `json:"alpha3"`
	Name   string `json:"name"`
}

func main() {
	src := flag.String("src", ".", "directory with the downloaded source files")
	out := flag.String("out", filepath.Join("internal", "payment", "data"), "output directory")
	retrieved := flag.String("retrieved", time.Now().Format("2006-01-02"), "date the sources were downloaded")
	flag.Parse()

	if err := run(*src, *out, *retrieved); err != nil {
		fmt.Fprintln(os.Stderr, "gendata:", err)
		os.Exit(1)
	}
}

func run(src, out, retrieved string) error {
	countries, err := readM49(filepath.Join(src, "m49.html"))
	if err != nil {
		return fmt.Errorf("m49: %w", err)
	}
	currencies, published, err := readISO4217(filepath.Join(src, "iso4217.xml"))
	if err != nil {
		return fmt.Errorf("iso4217: %w", err)
	}
	languages, err := readISO639(filepath.Join(src, "iso639-2.txt"))
	if err != nil {
		return fmt.Errorf("iso639: %w", err)
	}

	if err := write(filepath.Join(out, "countries.json"), table[country]{
		Source:    "United Nations Statistics Division, Standard country or area codes for statistical use (M49)",
		SourceURL: "https://unstats.un.org/unsd/methodology/m49/overview/",
		Retrieved: retrieved,
		Entries:   countries,
	}); err != nil {
		return err
	}
	if err := write(filepath.Join(out, "currencies.json"), table[currency]{
		Source:    "SIX Group, ISO 4217 currency code list (list one)",
		SourceURL: "https://www.six-group.com/en/products-services/financial-information/data-standards.html",
		Published: published,
		Retrieved: retrieved,
		Entries:   currencies,
	}); err != nil {
		return err
	}
	return write(filepath.Join(out, "languages.json"), table[language]{
		Source:    "Library of Congress, ISO 639-2 code list",
		SourceURL: "https://www.loc.gov/standards/iso639-2/",
		Retrieved: retrieved,
		Entries:   languages,
	})
}

var (
	rowRe  = regexp.MustCompile(`(?s)<tr>(.*?)</tr>`)
	cellRe = regexp.MustCompile(`(?s)<td>(.*?)</td>`)
)

// supplementCountries lists ISO 3166-1 entries that the UN M49 list omits for
// political reasons but that do appear on real cards.
var supplementCountries = []country{
	{Numeric: "158", Alpha2: "TW", Alpha3: "TWN", Name: "Taiwan"},
}

func readM49(path string) ([]country, error) {
	b, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	page := string(b)
	start := strings.Index(page, `id = "downloadTableEN"`)
	if start < 0 {
		return nil, fmt.Errorf("English table not found")
	}
	page = page[start:]
	if end := strings.Index(page, "</table>"); end > 0 {
		page = page[:end]
	}

	seen := map[string]bool{}
	var list []country
	for _, row := range rowRe.FindAllStringSubmatch(page, -1) {
		cells := cellRe.FindAllStringSubmatch(row[1], -1)
		if len(cells) < 12 {
			continue
		}
		get := func(i int) string { return strings.TrimSpace(html.UnescapeString(cells[i][1])) }
		c := country{Name: get(8), Numeric: get(9), Alpha2: get(10), Alpha3: get(11)}
		// Areas without an ISO alpha-2 code are M49-only and never on a card.
		if c.Alpha2 == "" || c.Numeric == "" || c.Numeric == "M49 Code" || seen[c.Numeric] {
			continue
		}
		seen[c.Numeric] = true
		list = append(list, c)
	}
	for _, c := range supplementCountries {
		if !seen[c.Numeric] {
			list = append(list, c)
		}
	}
	if len(list) < 200 {
		return nil, fmt.Errorf("only %d countries parsed, page format changed?", len(list))
	}
	sort.Slice(list, func(i, j int) bool { return list[i].Numeric < list[j].Numeric })
	return list, nil
}

func readISO4217(path string) ([]currency, string, error) {
	b, err := os.ReadFile(path)
	if err != nil {
		return nil, "", err
	}
	var doc struct {
		Published string `xml:"Pblshd,attr"`
		Entries   []struct {
			Name   string `xml:"CcyNm"`
			Code   string `xml:"Ccy"`
			Number string `xml:"CcyNbr"`
			Minor  string `xml:"CcyMnrUnts"`
		} `xml:"CcyTbl>CcyNtry"`
	}
	if err := xml.Unmarshal(b, &doc); err != nil {
		return nil, "", err
	}
	seen := map[string]bool{}
	var list []currency
	for _, e := range doc.Entries {
		if e.Number == "" || e.Code == "" || seen[e.Number] {
			continue
		}
		seen[e.Number] = true
		minor := -1
		if n, err := strconv.Atoi(strings.TrimSpace(e.Minor)); err == nil {
			minor = n
		}
		list = append(list, currency{
			Numeric:    e.Number,
			Code:       e.Code,
			Name:       strings.TrimSpace(e.Name),
			MinorUnits: minor,
		})
	}
	if len(list) < 100 {
		return nil, "", fmt.Errorf("only %d currencies parsed", len(list))
	}
	sort.Slice(list, func(i, j int) bool { return list[i].Numeric < list[j].Numeric })
	return list, doc.Published, nil
}

func readISO639(path string) ([]language, error) {
	b, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	text := strings.TrimPrefix(string(b), string(rune(0xFEFF)))
	var list []language
	for _, line := range strings.Split(text, "\n") {
		// Format: alpha3-bibliographic|alpha3-terminology|alpha2|English|French
		f := strings.Split(strings.TrimSpace(line), "|")
		if len(f) < 4 || f[2] == "" {
			continue
		}
		alpha3 := f[0]
		if f[1] != "" {
			alpha3 = f[1]
		}
		name := f[3]
		// Alternative names are separated by "; ", the first one is enough.
		if i := strings.Index(name, ";"); i > 0 {
			name = name[:i]
		}
		list = append(list, language{Alpha2: f[2], Alpha3: alpha3, Name: strings.TrimSpace(name)})
	}
	if len(list) < 100 {
		return nil, fmt.Errorf("only %d languages parsed", len(list))
	}
	sort.Slice(list, func(i, j int) bool { return list[i].Alpha2 < list[j].Alpha2 })
	return list, nil
}

func write(path string, v any) error {
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return err
	}
	b, err := json.MarshalIndent(v, "", "  ")
	if err != nil {
		return err
	}
	return os.WriteFile(path, append(b, '\n'), 0o644)
}
