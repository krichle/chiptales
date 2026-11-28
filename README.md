<img alt="chiptales" src="assets/brand/chiptales-logo-plate.svg" width="360">

**chiptales** is an offline, read-only command line tool that decodes the data on
chip cards, mainly EMV payment cards, and explains every item in plain English:
the code, the value and what it means.

**Status:** phase 2. chiptales reads payment cards directly from a PC/SC card
reader, and also the XML file that [Cardpeek](https://github.com/L1L1/cardpeek)
0.8.4 saves from its card view. Installers for Windows, macOS and Linux are on
the [Releases page](https://github.com/krichle/chiptales/releases), and all of
them read from card readers; so does every Windows build. A build of your own
on Linux or macOS needs cgo and pcsclite (see [docs/roadmap.md](docs/roadmap.md)).

## What it shows

- **Summary:** brand, credit or debit, card number (masked), expiry, cardholder,
  issuer country, currency, PIN tries left, where the card may be used, how
  the cardholder is verified, and which security features the card supports.
- **Every data object** with tag, name, length, decoded value, meaning and a short
  description. Bit fields such as AIP, AUC, TVR and Issuer Action Codes are
  listed bit by bit.
- **Transaction log** as a table: date, time, amount, currency, country, type,
  counter and merchant.
- **Tools** for any chip card: TLV decoder, ATR analysis, status word meanings
  and a dictionary of tags.

The card security code (CVV/CVC) is not stored on the chip; it is only printed
on the card, so chiptales cannot and does not show it.

## Quick start

1. **Install chiptales.** Download the installer for your system; the links
   always give the newest version: [![Newest release](https://img.shields.io/github/v/release/krichle/chiptales?style=flat-square&label=release&color=D9A42B&labelColor=0E0E0E)](https://github.com/krichle/chiptales/releases/latest)

   | System | Download |
   |---|---|
   | Windows 10 and 11 (x64 and Arm) | [chiptales-windows-setup.exe](https://github.com/krichle/chiptales/releases/latest/download/chiptales-windows-setup.exe) |
   | macOS 12 or newer (Apple silicon and Intel) | [chiptales-macos.pkg](https://github.com/krichle/chiptales/releases/latest/download/chiptales-macos.pkg) |
   | Ubuntu, Debian, Linux Mint | [chiptales-linux-amd64.deb](https://github.com/krichle/chiptales/releases/latest/download/chiptales-linux-amd64.deb), for Arm [chiptales-linux-arm64.deb](https://github.com/krichle/chiptales/releases/latest/download/chiptales-linux-arm64.deb) |
   | Fedora, openSUSE | [chiptales-linux-amd64.rpm](https://github.com/krichle/chiptales/releases/latest/download/chiptales-linux-amd64.rpm), for Arm [chiptales-linux-arm64.rpm](https://github.com/krichle/chiptales/releases/latest/download/chiptales-linux-arm64.rpm) |

   Archives with the program alone and earlier versions are on the
   [Releases page](https://github.com/krichle/chiptales/releases).

   It adds chiptales with its icon to the Start menu, Applications or the
   application menu, and the `chiptales` command to the terminal. On macOS and
   Linux it also sets up what card readers need. The installers are not signed
   yet, so Windows and macOS may warn about them; the
   [user guide](docs/user-guide.md#1-get-chiptales) says how to continue.
   Nothing else is needed: the program is a single file with all tables
   built in.
2. **Read your card** in a card reader:

   ```
   chiptales read --summary
   ```

   Or export it from Cardpeek (run the EMV analyzer from the *Analyzer* menu,
   then *Save* in the *card view* tab) and decode the XML file:

   ```
   chiptales summary card.xml
   ```

A user guide with examples is in [docs/user-guide.md](docs/user-guide.md)
(also as [PDF](docs/chiptales-user-guide.pdf)).

## Commands

```
chiptales show <export.xml>      whole card tree with decoded values and explanations
chiptales summary <export.xml>   one screen: brand, type, card number, expiry, holder, limits
chiptales log <export.xml>       transaction log as a table
chiptales browse <export.xml>    interactive tree (arrows, Enter, / to search, q to quit)
chiptales read                   read the payment card in a PC/SC card reader
chiptales readers                list the connected card readers
chiptales hex ["<hex>"]          decode any TLV data (e.g. copied from Cardpeek's reader tab)
chiptales atr ["<hex>"]          explain an Answer To Reset
chiptales sw <SW1SW2>            meaning of a status word (e.g. 6A82, 63C2)
chiptales tag <tag>              explain a tag from the dictionary (e.g. 9F07)
chiptales tags [search]          list known tags, optionally filtered
chiptales licenses               license of chiptales and its dependencies
chiptales version                version, author and license
chiptales help [command]         help
```

Flags work before or after the command:

| Flag | Effect |
|---|---|
| `--redact` | also hide name, IBAN, BIC and expiry, for sharing output (e.g. in an issue) |
| `--unmask` | show the full card number; asks you to type `unmask` first |
| `--no-color` | plain ASCII text without colours (also `NO_COLOR=1`); output to a file or pipe is plain ASCII as well |
| `--ascii` | ASCII characters instead of Unicode lines and symbols |
| `--raw` | show the hex value of every item |
| `--logo=MODE` | logo style: `auto` (default), `sixel`, `blocks` or `ascii`; also `CHIPTALES_LOGO` |

Flags of `read`:

| Flag | Effect |
|---|---|
| `--reader <n\|name>` | which reader to use, by its number from `readers` or part of its name |
| `--gpo` | also send GET PROCESSING OPTIONS for a full read; it increases the card's transaction counter (ATC) by one |
| `--trace <file>` | save the commands and responses, always redacted as with `--redact`; never overwrites a file |
| `--summary`, `--log` | show the summary or the transaction log instead of every item |

Without `--gpo` the card is read in limited mode: chiptales reads what the card
gives without GET PROCESSING OPTIONS and ends with a note that some records may
be missing. A contactless card is read only after you type `read` to confirm,
and at most one per run.

Use `-` as the file name to read the export from standard input. `hex` and `atr`
read standard input when no argument is given. `NO_COLOR` turns colours off, and
`COLUMNS` sets the output width when writing to a file or pipe.

Examples:

```
chiptales readers
chiptales read --summary
chiptales read --gpo --reader 2
chiptales summary card.xml
chiptales show card.xml --raw
chiptales log card.xml
chiptales hex "6F 1B 84 07 A0 00 00 00 03 10 10 A5 10 50 0B 56 49 53 41 20 43 52 45 44 49 54 87 01 01 90 00"
chiptales atr "3B7E94000080 25D2031001005600000002 0200"
chiptales sw 63C2
chiptales tag 9F07
chiptales tags currency
chiptales summary card.xml --redact > summary.txt
```

Exit codes: `0` success, `1` the input could not be read or parsed, `2` wrong
command line.

**Its own window.** Start chiptales from the Start menu, Applications or the
application menu, or on Windows drop an export on `chiptales.exe` to see its
summary, or double-click the program. A window named chiptales stays open
with a `chiptales>` prompt: type `summary C:\path\card.xml` (or drag the file
into the window), then `show`, `log` or `browse` reuse the last file. While you
type, chiptales suggests commands, flags, folders and export files, tags and
status words: Tab completes, ↑ ↓ choose, Esc hides the list, and ↑ on an empty
line brings back earlier commands. `exit` closes the window.

## Privacy and offline use

- chiptales never uses the network. All tables (tags, countries, currencies,
  languages, status words, ATRs, AIDs) are built into the program.
- It only reads the card or file you give it and writes to the terminal. It
  saves nothing, except a redacted trace when you ask for one with `--trace`.
- The card number is masked by default to at most the first 6 and last 4 digits.
  `--unmask` shows it in full only after you confirm it by typing `unmask`, and
  it refuses to work in scripts or with redirected input.
- `--redact` additionally hides the cardholder name, IBAN, BIC and expiry date.
- Issuer discretionary data of the track 1 and track 2 equivalents, and PIN
  blocks of VERIFY commands, are always hidden. No option shows them.

## Suggestions and problems

Ideas, suggestions and bug reports are welcome: open an issue at
<https://github.com/krichle/chiptales/issues>. I read every one and will
look into it. It helps to include:

- what you did, what you expected and what happened instead;
- the chiptales version (`chiptales version`) and your operating system;
- for a card reader problem, the output of `chiptales readers`.

Never attach a real card export. If output helps, create it with `--redact`
first and check it before you post it. Security problems go privately, see
[SECURITY.md](.github/SECURITY.md).

## Development

You only need Go to change chiptales or build it yourself, not to use it.
Build it with Go 1.27 or newer:

```
go build -o chiptales.exe .   # on Linux and macOS: go build -o chiptales .
go test ./...                 # all tests
go vet ./...
gofmt -l .                    # must print nothing
go run ./tools/mksynthetic    # regenerate testdata/visa-synthetic.xml
go test ./internal/cmd -update   # refresh golden output after intended changes
go run ./tools/notices        # regenerate legal/THIRD_PARTY_NOTICES (go-licenses)
go run ./tools/mkguide        # regenerate the PDF user guide and its examples (needs Typst)
go run ./tools/brand          # regenerate the logo files and the exe resources (docs/brand.md)
```

**Pre-commit hook.** The repository must never contain real card data. Enable the
hook once per clone:

```
git config core.hooksPath .githooks
```

It refuses a commit when a staged file contains a number that looks like a
real card number (13 to 19 digits starting with 2 to 6, valid Luhn check, not one of
the public test numbers). CI runs the same check on all files.

The project structure is described in [docs/architecture.md](docs/architecture.md),
the logo and its rules in [docs/brand.md](docs/brand.md);
see also [CONTRIBUTING.md](.github/CONTRIBUTING.md) and [SECURITY.md](.github/SECURITY.md).

## Data sources

The code tables are generated by `tools/gendata` from these official lists.
Only codes and English names are used.

| Table | Source | Retrieved |
|---|---|---|
| Countries (ISO 3166-1 numeric) | United Nations Statistics Division, [M49 standard country codes](https://unstats.un.org/unsd/methodology/m49/overview/); Taiwan (158) added from ISO 3166-1 | 2026-11-01 |
| Currencies (ISO 4217) | SIX Group, [ISO 4217 list one](https://www.six-group.com/en/products-services/financial-information/data-standards.html), published 2026-09-17 | 2026-11-01 |
| Languages (ISO 639) | Library of Congress, [ISO 639-2 code list](https://www.loc.gov/standards/iso639-2/) | 2026-11-01 |

Tag names, codes and bit meanings are facts from the public EMV and ISO/IEC 7816
specifications. All descriptions are written for chiptales in our own words.

## Responsible use

chiptales is an educational, **read-only** tool for inspecting data on **your own** payment and smart cards.

- Only read cards that you own or have explicit permission to read. Reading other people's cards without consent may be illegal and is not a supported use.
- It cannot clone, emulate, write to, or relay cards, and it will never support those features.
- Card numbers are masked and PIN-related data is redacted by default. Everything runs offline; no data ever leaves your computer.
- Do not publish raw dumps of real cards. Example files in this repository are synthetic.

When reading directly from a card reader:

- It only sends SELECT, GET PROCESSING OPTIONS, READ RECORD, GET DATA and GET RESPONSE commands. VERIFY (PIN), GENERATE AC, PIN change and all write commands are blocked in code.
- GET PROCESSING OPTIONS may increment the card's Application Transaction Counter (ATC). This is harmless but visible to your bank; it is disabled unless you pass `--gpo`.
- A contactless card is read only after you confirm it, and one run reads at most one card. There is no continuous or bulk reading.

## Disclaimer

This software is provided "as is", without warranty of any kind (see LICENSE). The authors are not responsible for any misuse or for any effect on your cards or accounts. This project is not affiliated with or endorsed by EMVCo, Visa, Mastercard, any card issuer, or the Cardpeek project. chiptales is an independent implementation written from public specifications and contains no Cardpeek code.

EMV® is a registered trademark in the U.S. and other countries and an unregistered trademark elsewhere. The EMV trademark is owned by EMVCo, LLC. Visa and Mastercard are trademarks of their respective owners.

## Author

Šimon Kotršál ([@krichle](https://github.com/krichle))

## License

| Part | Licence |
|---|---|
| Source code | MIT License, see [LICENSE](LICENSE) |
| Documentation (the Markdown files and the PDF user guide) | CC BY 4.0, see [LICENSE-docs](legal/LICENSE-docs) |
| Name, logo and mark | all rights reserved, see [TRADEMARKS.md](legal/TRADEMARKS.md) |
| Fonts in `assets/fonts/` | SIL Open Font License 1.1 |

Code examples and commands in the documentation are also available under the
MIT License, so you can copy them freely into your own projects.

Licences of the bundled dependencies are in
[THIRD_PARTY_NOTICES](legal/THIRD_PARTY_NOTICES) and are printed by
`chiptales licenses`.
