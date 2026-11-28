# Architecture

chiptales is one Go binary without runtime dependencies. All data tables are
JSON files next to the code that uses them, embedded with `go:embed`.

## Data flow

```mermaid
flowchart LR
    X[Cardpeek XML export] --> CP[source/cardpeek]
    R[PC/SC card reader] --> PC[source/pcsc]
    CP --> M[card.Card model]
    PC --> M
    M --> D[payment decoders]
    M --> RD[redact.Masker]
    D --> UI[ui/render, ui/browse]
    RD --> UI
    UI --> T[terminal]
```

A `CardSource` turns its input into the shared `card.Card` model. Decoders and
output only see the model, so they do not know or care where the data came
from. Phase 2 adds a second source without changing anything after the model.

## Packages

| Package | Responsibility |
|---|---|
| `main.go` | entry point; embeds `LICENSE` and `legal/THIRD_PARTY_NOTICES` |
| `internal/about` | fixed name, author, repository (constants); version and commit set at build time |
| `internal/cmd` | command line: flags, help, commands, exit codes, `--unmask` confirmation |
| `internal/card` | source-independent card model |
| `internal/source` | the `CardSource` interface |
| `internal/source/cardpeek` | tolerant parser of Cardpeek XML exports |
| `internal/source/pcsc` | reads a card from a PC/SC reader: reader selection, reading sequence, limited mode, T=0 handling; `pcsctest` simulates a card for tests |
| `internal/tlv` | BER-TLV parser: multi-byte tags and lengths, nesting, DOLs, errors with offsets |
| `internal/payment` | tag dictionary, ISO tables, AID table and decoders |
| `internal/iso7816` | status words, command recognition, **read-only allow-list** (`allowlist.go`) |
| `internal/atr` | Answer To Reset parser and list of known ATRs |
| `internal/redact` | masking of card numbers and personal data |
| `internal/ui/style` | colours, Unicode/ASCII glyphs, terminal width, classic console detection |
| `internal/ui/logo` | big logo and one-line banner: Sixel image, block characters or ASCII |
| `internal/ui/sixel` | small Sixel encoder (palette, transparency, RLE) |
| `internal/ui/termquery` | asks the terminal for Sixel support, cell size and background colour |
| `internal/brand` | reads the vector mark, rasterises it, blends colours, renders it as blocks |
| `assets` | embeds `assets/brand/chiptales-mark.svg`, the single source of the mark |
| `internal/ui/render` | text output of all commands |
| `internal/ui/browse` | interactive tree (bubbletea) |
| `internal/ui/prompt` | command line of the interactive mode (started from Explorer) with suggestions while typing; what to suggest comes from `internal/cmd/complete.go` |
| `tools/*` | development tools: ISO table generator, synthetic test card, notices, pre-commit check, PDF guide, brand assets |
| `packaging/*` | installers: Inno Setup script (Windows), app bundle and installer package (macOS), nfpm configuration and menu entry (Linux); built by `.github/workflows/release.yml` |

Dependencies: the Go standard library, the Charm libraries `lipgloss`,
`bubbletea` and `bubbles` (plus their own dependencies), and
`golang.org/x/image` for rasterising the logo. Nothing else.

## The `CardSource` interface

```go
type CardSource interface {
    Name() string
    Read(ctx context.Context) (*card.Card, error)
}
```

- `cardpeek.Export` (phase 1) reads an XML export from a file or standard input.
- `pcsc.Reader` (phase 2) reads a card from a PC/SC reader. Every command it
  sends passes `iso7816.CheckCommand` right before `SCardTransmit`, which is the
  only call that reaches the card. The reading sequence works on a `Transport`
  interface, so tests run it against `pcsctest.Card`, a simulated card built
  from the synthetic test card. The PC/SC code is behind build tags: Windows
  always, Linux and macOS only with cgo (`scard.go`, `scard_none.go`).

## The card model

```go
type Card struct {
    Source, SourceVersion string
    ATR          []byte
    Apps         []*App        // applications and PSE/PPSE directories
    Extra        []*tlv.Node   // card-level data outside applications
    Unrecognized []Unknown     // input that did not fit; shown, never dropped
    Warnings     []string
}

type App struct {
    AID       []byte
    Directory bool             // 1PAY.SYS.DDF01 / 2PAY.SYS.DDF01
    FCI       []*tlv.Node      // answer to SELECT
    GPO       []*tlv.Node      // answer to GET PROCESSING OPTIONS
    GetData   []*tlv.Node      // values from GET DATA
    Records   []Record         // READ RECORD results (SFI, number, TLV or raw)
    Log       *Log             // 9F4F format + raw log records
}
```

Data objects are kept as parsed TLV (`tlv.Node`): tag, raw value, children.
Decoding happens only when output is produced.

## Decoders

`payment.Decode(tag, value, ctx)` returns a `Decoded` value: a short readable
value, its meaning, structured items (for example CVM rules or AFL entries),
bit lists and warnings. Decoders are registered in one map keyed by tag; a new
decoder is one function and one line in that map. Tags without a dedicated
decoder are shown according to their format in the dictionary (text, numbers,
hex). The `Context` carries card-wide facts such as the application currency
and exponent, and whether personal data must be redacted.

## Privacy

`redact.Masker` learns the sensitive values of the card (card number, track
data, name, IBAN, BIC, expiry) and replaces them in every output string, in
decimal, grouped and hex form. The renderer passes everything through it, and
runs it once more over the whole output before writing. Issuer discretionary
data and PIN blocks are hidden by the decoders themselves at every level.

## Output

`ui/style` decides once per run whether colours and Unicode can be used: no
colours when the output is not a terminal, with `--no-color` or `NO_COLOR`; ASCII
with `--ascii` or on a Windows console without escape sequence support. The
width follows the terminal and is 80 columns when output is redirected (or
`COLUMNS`).

The logo is computed from the vector paths of `assets/brand/chiptales-mark.svg`:

```mermaid
flowchart LR
    S[chiptales-mark.svg] --> B[brand: rasterise with x/image/vector]
    B --> X{terminal}
    X -->|Sixel in DA1, cell size known| SX[sixel image]
    X -->|colours, no Sixel| BL[block characters, blended colours]
    X -->|no colours, file, --ascii| AS[ASCII]
```

`termquery` sends the background (OSC 11), cell size (CSI 16 t / 14 t) and DA1
queries at once and waits for the DA1 answer, at most 150 ms, and only when
standard input and output are terminals. See [brand.md](brand.md).

## Tests

Table-driven unit tests cover every package. `internal/cmd` compares the output
of all commands with golden files in `testdata/golden` (plain text, ASCII) and
checks that no command leaks a card number. Test data is synthetic only:
`testdata/visa-synthetic.xml` is generated by `tools/mksynthetic` and uses the
public test number 4111 1111 1111 1111.
