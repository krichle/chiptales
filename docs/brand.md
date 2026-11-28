# chiptales brand and design guidelines

This document defines how all chiptales materials look: the logo, the terminal
output, the README, the user guide (PDF) and any other document. Follow it
exactly. When something is not covered here, choose the simpler option.

![chiptales logo](../assets/brand/chiptales-logo-plate.svg)

## 1. Character

Clean, elegant, symmetric, timeless, modern, technical. Every material should
feel like it was designed by the same person who drew the logo: one colour
accent, a clear central axis, nothing decorative.

## 2. Logo

### Mark

An open book turned upside down that also reads as an EMV chip: two halves
split by a vertical gap, each cut into three bands (the middle band is the
largest). It is a single colour; the cuts are transparent. Use this geometry
unchanged:

```svg
<svg xmlns="http://www.w3.org/2000/svg" viewBox="14 24 92 73"><path fill="#D9A42B" d="M63.5 24L98 30Q106 31 106 39V48.79L63.5 41.06ZM63.5 45.56L106 53.29V77.17L63.5 69.44ZM63.5 73.94L106 81.67V90Q106 98 98 97L63.5 91ZM56.5 24L22 30Q14 31 14 39V48.79L56.5 41.06ZM56.5 45.56L14 53.29V77.17L56.5 69.44ZM56.5 73.94L14 81.67V90Q14 98 22 97L56.5 91Z"/></svg>
```

The file `assets/brand/chiptales-mark.svg` holds exactly this geometry and is
the single source for every rendering of the mark.

### Lockup (the logo)

The logo is always the mark and the wordmark side by side. Never show the
wordmark alone, and use the mark alone only where the wordmark cannot fit
(favicon, app icon, GitHub avatar).

- Wordmark: `chiptales`, lowercase, Inter SemiBold (600), letter-spacing
  −1.5 % of the font size. In the logo files it is converted to outlines, so
  they do not depend on installed fonts.
- Height: the mark's highest point (top corner at the central gap) is level
  with the top of the letters h, t, l. Its lowest point (outer bottom corners)
  sits one third of the descender of "p" below the baseline. Measure from glyph
  bounds, not from font ascent/descent; the mark is scaled to fill exactly
  this range. The dot of "i" reaches slightly higher than h and l; it is not a
  letter top and is ignored.
- Gap between mark and wordmark: 0.28 × font size.
- Clear space: at least the height of the letter "c" on every side. The
  `chiptales-logo-*.svg` files include it; the `chiptales-lockup-*.svg` files
  are cut to the ink, for layouts that set the clear space themselves.
- Minimum size: lockup 20 mm / 110 px wide; mark alone 16 px.

### Logo colours

| Background | Mark | Wordmark |
|---|---|---|
| Light | Gold `#D9A42B` | Ink `#151413` |
| Dark | Gold `#D9A42B` | White `#FFFFFF` |

The mark is always gold. Do not recolour, outline, stretch, rotate, add effects
or place it on busy backgrounds. Do not set the wordmark in another typeface or
in capitals, do not change its spacing, and place nothing inside the clear
space.

## 3. Colours

| Name | Hex | Use |
|---|---|---|
| Gold | `#D9A42B` | Logo, thin rules, the one accent colour |
| Gold text | `#B8891F` | Gold numbers and markers on white (better contrast) |
| Night | `#0E0E0E` | Covers, dark surfaces |
| Ink | `#151413` | Headings and body text |
| Grey | `#8A867F` | Captions, secondary text, page numbers |
| Paper | `#F5F3EE` | Code and terminal examples in documents |
| Hairline | `#E6E1D7` | Table row lines and dividers |
| White | `#FFFFFF` | Page background |

Gold is an accent, never a fill for large areas inside documents. No other
colours, except a muted green `#4F7A28` for "OK" states in terminal examples.

## 4. Typography

| Role | Typeface | Weight | Size (A4 print) |
|---|---|---|---|
| Wordmark only | Inter | 600 | per lockup |
| Chapter title | IBM Plex Sans | 300 | 30 pt, line height 1.12 |
| Section heading | IBM Plex Sans | 600 | 12.6 pt |
| Subheading | IBM Plex Sans | 600 | 10.2 pt |
| Body | IBM Plex Sans | 400 | 10.2 pt, line height 1.62 |
| Caption | IBM Plex Sans | 400 | 8.6 pt, grey, centred |
| Code, numbers, page numbers | IBM Plex Mono | 400/500 | 8.6 to 9 pt |

Inter is used for the wordmark only. All fonts are SIL OFL 1.1 and must be
listed in THIRD_PARTY_NOTICES. The font files and their licences are in
`assets/fonts/`, so every computer and CI renders the same result.

Sentence case everywhere. No all-caps labels with wide letter-spacing.

## 5. Layout principles

- **Central axis.** Logo centred in the page header, page number centred in
  the footer, chapter openings centred. Body text is always left-aligned (never
  centred or justified).
- **The gap.** The vertical gap of the mark is the signature motif. Use it as a
  thin gold vertical line (0.35 mm) between two mirrored columns: the left
  column aligns to the line, the right column aligns away from it.
- **Chapter opening.** Centred: chapter number in IBM Plex Mono 500, 11 pt,
  gold text colour, letter-spacing 0.24 em (`01`, `02` …), then the title
  (Plex Sans 300, 24 pt), then a short gold rule 14 mm × 0.5 mm. Chapters
  follow each other without a page break, so that no page is left half empty;
  the opening always stays on the same page as the text after it.
- **Tables.** A 0.35 mm ink rule above and below the table, 0.2 mm under the
  header row, hairlines between rows. No vertical lines, no fills, no zebra
  stripes.
- **Code and terminal examples.** Paper background `#F5F3EE`, no border, no
  rounded corners, IBM Plex Mono 8.6 pt. Caption below, centred, grey.
- **Notes.** A centred paragraph between two hairlines. No coloured boxes.
- **Lists.** Simple bullets or numbers in gold text colour.

## 6. Documents (A4)

### Cover

Night background, full bleed. Top row in grey small caps-free text: "User
guide" left, version right (24 mm from the edges). Lockup with white wordmark,
19 mm tall, left-aligned at 24 mm, roughly at 40 % of the page height. Tagline
under it in IBM Plex Sans 17 pt, grey `#B9B5AD`. Near the bottom a 22 mm gold
rule with a short description under it. Footer: repository URL left, copyright
right.

### Inner pages

Margins: 20 mm left and right, 26 mm top, 22 mm bottom. Header: lockup 5 mm
tall, centred. Footer: page number in IBM Plex Mono 8 pt, grey, centred. Both
stay at least 12 mm from the paper edge, because printers cannot print the
outer few millimetres.
Contents page: centred title and a 130 mm wide list with gold mono numbers and
page numbers on the right.

### Printing

The document must print as a booklet as well as on both sides of single
sheets. The contents are on page 2 and the first chapter follows on the same
page. Blank pages before the back cover make the page count a multiple of
four (a folded sheet holds four pages), so the back cover is always the last
outside page. Keep their number low: when a change to the text adds them,
check whether a little tightening saves the page.

### Back cover

Night background. Lockup with white wordmark, centred, 9 mm tall, URL under it
in grey. Bottom line: licence summary, centred.

### Build

Write documents in Markdown and render them to PDF with a template that
implements these rules. chiptales uses Typst: `tools/mkguide` converts the
Markdown to Typst and runs `typst compile` with `--font-path assets/fonts`
and without system fonts. Generate example outputs from the real program using
synthetic test data.

## 7. Terminal

- Large logo only for `version`, `--help` and running without arguments. It is
  computed at run time from the vector paths of `chiptales-mark.svg`, gold
  `#D9A42B`, with three lines of text on the right (name and version, tagline,
  repository).
- Every other command starts with one header line: the small mark, `chiptales`
  in bold, then grey `· <command> · <file> · PAN masked`, followed by a thin
  grey rule.
- Colours: labels default, values bold, secondary information grey, warnings
  gold, errors red only when something actually failed. "OK" marks use the
  muted green `#4F7A28`.
- `--no-color` and redirected output fall back to plain ASCII.

How the mark is drawn depends on the terminal:

| Mode | Where | How |
|---|---|---|
| `sixel` | terminals with Sixel graphics, e.g. Windows Terminal 1.22+ | a real image, 8 rows high, anti-aliased against the terminal background |
| `blocks` | other colour terminals, the classic Windows console | block characters with blended colours, 5 rows high |
| `ascii` | `--no-color`, `NO_COLOR`, output to a file or pipe, `--ascii` | plain text |

`--logo=auto|sixel|blocks|ascii` or `CHIPTALES_LOGO` choose the mode; `auto`
(the default) asks the terminal what it supports. The terminal is queried only
when standard input and output are both terminals, and never for longer than
150 ms.

## 8. README and web

- Top of the README: the lockup, then one plain sentence describing the tool.
  No badges wall, no emoji.
- **Exception:** one square badge (shields.io `flat-square`, label on Night,
  value on Gold) next to the download links shows the newest release, because
  it updates itself. No other badges.
- **Exception:** the README shows `chiptales-logo-plate.svg`, the lockup with
  white wordmark on a Night plate with rounded corners, instead of a
  `<picture>` with light and dark versions. GitHub picks `<picture>` sources by
  the colour scheme of the system, not by the theme chosen on GitHub, so a
  dark GitHub on a light system showed the dark wordmark on a dark page. The
  plate reads on light and dark pages alike. This is the only place where a
  rounded plate is allowed.
- Images: screenshots of the real terminal output only. No stock images, no
  illustrations.

## 9. Writing style

Plain, short, factual. Describe what the tool does, not how amazing it is. No
marketing slogans inside documents (the cover tagline is the only exception),
no exclamation marks, no filler like "seamless", "powerful", "simply". Avoid
long dashes; use full stops and commas. Write numbers and commands exactly as
the user types them.

## 10. Never

Gradients, shadows, glows, blur, emoji, icon sets, rounded cards (except the
README plate in section 8), pill badges, coloured boxes, decorative shapes,
more than one accent colour, centred body text, all-caps micro-labels, Inter
for body text, placeholder illustrations, or anything that looks like a
generic template.

## 11. Rights

The chiptales name, logo and mark are © 2026 Šimon Kotršál, all rights
reserved, and are not covered by the MIT License or CC BY 4.0 (see
[TRADEMARKS.md](../legal/TRADEMARKS.md)). The source files of the logo live in
`assets/brand/`.

## 12. Files

All in `assets/brand/`, generated by `tools/brand` from the mark and the fonts
in `assets/fonts/`:

| File | Content |
|---|---|
| `chiptales-mark.svg` | the mark alone; the single source of its geometry (not generated) |
| `chiptales-logo-light.svg` | lockup for light backgrounds (Ink wordmark), with clear space |
| `chiptales-logo-dark.svg` | lockup for dark backgrounds (White wordmark), with clear space |
| `chiptales-lockup-light.svg`, `chiptales-lockup-dark.svg` | the same lockups cut to the ink, for document layouts |
| `chiptales-logo-plate.svg` | the dark lockup on a Night plate, corner radius half the clear space; only for the README (section 8) |
| `chiptales-icon.svg`, `chiptales-icon-{512,256,128,64,32,16}.png` | the mark centred in a square with a 12 % margin, transparent background |
| `favicon.ico` | 16, 32 and 48 px |
| `chiptales.ico` | the program icon for the Windows installer and the Windows Terminal profile, 16 to 256 px |
| `chiptales.icns` | the icon of `chiptales.app` on macOS, 16 to 1024 px |
| `social-preview.png` | 1280 × 640 px for GitHub: Night background, lockup with White wordmark at about 55 % of the width, tagline below in IBM Plex Sans, grey `#B9B5AD` |

The program icon of `chiptales.exe` (16 to 256 px, each size rendered from the
vectors) and its file details (description, version, product name, copyright,
language English) live in `rsrc_windows_amd64.syso` and
`rsrc_windows_arm64.syso` in the repository root; `go build` links them into
Windows builds automatically. They are written by `tools/brand` itself,
without external tools, from the mark and the constants in `internal/about`;
this part needs no font. The committed files say version `dev`; CI stamps the
tag version into release builds (`-version v1.2.3`) and checks the committed
files with `-check`. The installers use `chiptales.ico` and `chiptales.icns`,
the Linux packages the PNG icons and `chiptales-icon.svg`.

To regenerate everything:

```
go run ./tools/brand
```

The outputs are committed, so this only needs to run when the brand changes.
