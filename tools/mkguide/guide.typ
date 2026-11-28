// SPDX-License-Identifier: MIT
//
// Page template of the chiptales user guide. It implements the document
// rules of docs/brand.md (section 6); tools/mkguide fills it from Markdown.

#let gold = rgb("#D9A42B")
#let goldtext = rgb("#B8891F")
#let night = rgb("#0E0E0E")
#let ink = rgb("#151413")
#let grey = rgb("#8A867F")
#let paper = rgb("#F5F3EE")
#let hairline = rgb("#E6E1D7")
#let covergrey = rgb("#B9B5AD")
#let green = rgb("#4F7A28")

// The semibold and medium cuts carry their own family names.
#let sans = "IBM Plex Sans"
#let sans-semibold = "IBM Plex Sans SmBld"
#let mono = "IBM Plex Mono"
#let mono-medium = "IBM Plex Mono Medm"

#let two(n) = if n < 10 { "0" + str(n) } else { str(n) }

// Example blocks: a list of lines, each a list of segments
// (t: text, c: colour name, b: bold) or (img: "lockup") for the small logo.
#let colours = (ink: ink, grey: grey, gold: goldtext, green: green)
#let seg(s) = {
  if "img" in s {
    box(image("lockup-light.svg", height: 0.95em), baseline: 0.12em)
  } else {
    text(fill: colours.at(s.c), font: if s.b { mono-medium } else { mono }, s.t)
  }
}
#let example(lines, size: 8.6pt) = block(
  fill: paper, width: 100%, inset: (x: 6mm, y: 5mm), breakable: true,
  above: 5mm, below: 5mm,
  {
    set text(size: size, fill: ink, hyphenate: false)
    set par(leading: 0.62em, justify: false)
    for (i, l) in lines.enumerate() {
      if i > 0 { linebreak() }
      if l.len() == 0 { text(font: mono, "\u{a0}") }
      for s in l { seg(s) }
    }
  },
)

#let caption(body) = block(above: -2mm, below: 6mm, width: 100%,
  align(center, text(size: 8.6pt, fill: grey, body)))

// A note is a centred paragraph between two hairlines.
#let note(body) = block(above: 6mm, below: 6mm, width: 100%, {
  line(length: 100%, stroke: 0.2mm + hairline)
  v(1.5mm)
  align(center, body)
  v(1.5mm)
  line(length: 100%, stroke: 0.2mm + hairline)
})

// Rules above, below and under the header, hairlines between rows, no
// vertical lines.
#let guidetable(columns, header, rows) = block(above: 5mm, below: 6mm, {
  set text(size: 9pt)
  set par(leading: 0.55em)
  let cells = ()
  for (i, r) in rows.enumerate() {
    if i > 0 { cells.push(table.hline(stroke: 0.2mm + hairline)) }
    cells += r
  }
  table(
    columns: columns,
    stroke: none,
    align: left + top,
    column-gutter: 4mm,
    inset: (x: 0pt, y: 2.4mm),
    table.hline(stroke: 0.35mm + ink),
    table.header(..header.map(h => text(font: sans-semibold, weight: 600, h))),
    table.hline(stroke: 0.2mm + ink),
    ..cells,
    table.hline(stroke: 0.35mm + ink),
  )
})

#let opening(title) = {
  v(5mm)
  align(center, title)
  v(8mm)
  align(center, line(length: 14mm, stroke: 0.5mm + gold))
  v(12mm)
}

#let guide(
  lang: "en",
  title: "",
  version: "",
  labels: (:),
  tagline: "",
  description: [],
  notes: [],
  body,
) = {
  set document(title: title, author: "Šimon Kotršál", date: none)
  set text(font: sans, size: 10.2pt, fill: ink, lang: lang, top-edge: "ascender", bottom-edge: "descender")
  set par(leading: 0.32em, spacing: 1.05em, justify: false)
  show strong: it => text(font: sans-semibold, weight: 600, it.body)
  // Typst sets raw text at 0.8 em; 1.1 of that is 0.88 em of the text.
  show raw: set text(font: mono, size: 1.1em)
  show link: set text(fill: ink)
  set list(marker: text(fill: goldtext)[•], indent: 0pt, body-indent: 3mm, spacing: 0.8em)
  set enum(numbering: n => text(font: mono, size: 9pt, fill: goldtext)[#n.], indent: 0pt, body-indent: 3mm, spacing: 0.8em)

  // Chapters follow each other without a page break, so that no page is
  // left half empty: centred number, light title, gold rule, kept together
  // with the text that follows.
  show heading.where(level: 1): it => {
    let n = counter("chapter")
    n.step()
    block(above: 14mm, below: 9mm, width: 100%, sticky: true, breakable: false, align(center, {
      text(font: mono-medium, size: 11pt, fill: goldtext, tracking: 0.24em, context two(n.get().first()))
      v(1.5mm)
      block(text(font: sans, weight: 300, size: 24pt, top-edge: "cap-height", bottom-edge: "baseline", it.body))
      v(5mm)
      line(length: 14mm, stroke: 0.5mm + gold)
    }))
  }
  show heading.where(level: 2): it => block(above: 8mm, below: 3.5mm, sticky: true,
    text(font: sans-semibold, weight: 600, size: 12.6pt, it.body))
  show heading.where(level: 3): it => block(above: 6mm, below: 3mm, sticky: true,
    text(font: sans-semibold, weight: 600, size: 10.2pt, it.body))

  let small(c, body) = text(size: 7.5pt, fill: c, body)

  // Cover.
  page(fill: night, margin: 0pt, header: none, footer: none, {
    place(top + left, dx: 24mm, dy: 22mm, small(grey, labels.userguide))
    place(top + right, dx: -24mm, dy: 22mm, small(grey, labels.version))
    place(top + left, dx: 24mm, dy: 118mm, image("lockup-dark.svg", height: 19mm))
    place(top + left, dx: 24mm, dy: 150mm, text(size: 17pt, weight: 300, fill: covergrey, tagline))
    place(top + left, dx: 24mm, dy: 211mm, line(length: 22mm, stroke: 0.6mm + gold))
    place(top + left, dx: 24mm, dy: 216mm, block(width: 96mm, {
      set par(leading: 0.42em)
      text(size: 9pt, fill: covergrey, description)
    }))
    place(bottom + left, dx: 24mm, dy: -20mm, small(grey, labels.url))
    place(bottom + right, dx: -24mm, dy: -20mm, small(grey, labels.copyright))
  })

  // The header and footer keep at least 12 mm from the paper edge: many
  // printers cannot print the outer 4 to 6 mm, some inkjets up to 12 mm at
  // the bottom.
  set page(
    paper: "a4",
    margin: (left: 20mm, right: 20mm, top: 26mm, bottom: 22mm),
    header-ascent: 9mm,
    footer-descent: 5mm,
    header: align(center, image("lockup-light.svg", height: 5mm)),
    footer: align(center, text(font: mono, size: 8pt, fill: grey, context counter(page).display())),
  )
  counter(page).update(1)

  // Contents, with the first chapter running on below them.
  opening(text(font: sans, weight: 300, size: 30pt, top-edge: "cap-height", bottom-edge: "baseline", labels.contents))
  align(center, block(width: 130mm, context {
    set block(spacing: 0pt)
    let chapters = query(heading.where(level: 1))
    for (i, h) in chapters.enumerate() {
      let p = counter(page).at(h.location()).first()
      grid(
        columns: (12mm, 1fr, auto),
        inset: (y: 2.9mm),
        align: (left + horizon, left + horizon, right + horizon),
        text(font: mono, size: 9pt, fill: goldtext, two(i + 1)),
        link(h.location(), h.body),
        text(font: mono, size: 9pt, fill: grey, str(p)),
      )
      line(length: 100%, stroke: 0.2mm + hairline)
    }
  }))
  v(7mm)
  align(center, block(width: 130mm, text(size: 8.6pt, fill: grey, notes)))

  body
  [#metadata(none) <guide-end>]

  // Blank pages before the back cover make the page count a multiple of
  // four, so that the back cover is the last outside page both in duplex
  // printing and in a folded booklet. The marker gives the last text page;
  // the location of the context itself would already be the next one.
  context {
    let last = locate(<guide-end>).page()
    let k = calc.rem(4 - calc.rem(last + 1, 4), 4)
    for _ in range(k) { page(header: none, footer: none, []) }
  }

  // Back cover.
  page(fill: night, margin: 0pt, header: none, footer: none, {
    place(center + horizon, dy: -6mm, image("lockup-dark.svg", height: 9mm))
    place(center + horizon, dy: 12mm, text(size: 8.6pt, fill: grey, labels.url))
    place(bottom + center, dy: -20mm, small(grey, labels.licences))
  })
}
