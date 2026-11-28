# chiptales user guide

chiptales reads the data of a chip card, mainly a payment card, and explains it
item by item: the code, the value and what it means. It works completely
offline and never changes anything on the card.

The examples in this guide are real chiptales output for
`testdata/visa-synthetic.xml`, an invented Visa card with the public test
number 4111 1111 1111 1111, saved as `card.xml`.

## 1. Get chiptales

Download the installer for your system. The links always give the newest
version; earlier versions are on the
[Releases page](https://github.com/krichle/chiptales/releases). The installer
adds chiptales with its icon, a menu entry and the `chiptales` command, and on
macOS and Linux everything that card readers need.

| System | Download |
|---|---|
| Windows 10 and 11, x64 and Arm | [chiptales-windows-setup.exe](https://github.com/krichle/chiptales/releases/latest/download/chiptales-windows-setup.exe) |
| macOS 12 or newer, Apple silicon and Intel | [chiptales-macos.pkg](https://github.com/krichle/chiptales/releases/latest/download/chiptales-macos.pkg) |
| Ubuntu, Debian, Linux Mint | [chiptales-linux-amd64.deb](https://github.com/krichle/chiptales/releases/latest/download/chiptales-linux-amd64.deb), for Arm [chiptales-linux-arm64.deb](https://github.com/krichle/chiptales/releases/latest/download/chiptales-linux-arm64.deb) |
| Fedora, openSUSE | [chiptales-linux-amd64.rpm](https://github.com/krichle/chiptales/releases/latest/download/chiptales-linux-amd64.rpm), for Arm [chiptales-linux-arm64.rpm](https://github.com/krichle/chiptales/releases/latest/download/chiptales-linux-arm64.rpm) |

The Windows installer installs chiptales for you only, so it needs no
administrator rights. The macOS package installs `chiptales.app` and the
`chiptales` command. The Linux packages also install the card reader service
(`pcscd` or `pcsc-lite`).

The installers are not signed yet, so the system may warn about them:

- **Windows** says *Windows protected your PC*: choose *More info*, then
  *Run anyway*.
- **macOS** says that it cannot verify `chiptales-macos.pkg`: close the message,
  open *System Settings*, *Privacy & Security*, and choose *Open Anyway* next
  to the note about the package.
- **Linux:** open the file with the software installer, or in a terminal:
  `sudo apt install ./chiptales-linux-amd64.deb` or
  `sudo dnf install ./chiptales-linux-amd64.rpm`.

Then start chiptales from the Start menu, from Applications or Launchpad, or
from the application menu. In any terminal, check that it works:

```
chiptales version
```

The Releases page also has archives with the program alone (zip for Windows,
tar.gz for macOS and Linux). chiptales is a single file that needs no other
files; on Linux card readers need the `pcscd` service.

To uninstall, use *Installed apps* in the Windows settings, your package
manager on Linux (`sudo apt remove chiptales`), or on macOS move chiptales
from Applications to the Bin and run `sudo rm /usr/local/bin/chiptales`.

### Building it yourself

This is only for those who want to change chiptales or build it from the
source code. The installers and the program itself need nothing else, not
even Go.

To build chiptales you need Go 1.27 or newer:

```
git clone https://github.com/krichle/chiptales
cd chiptales
go build -o chiptales.exe .
```

On Linux and macOS use `go build -o chiptales .`. To read card readers there,
the build needs cgo: on Linux install `libpcsclite-dev` and run `pcscd`, on
macOS install the Xcode command line tools. The installers are built by
`.github/workflows/release.yml` (see `.github/CONTRIBUTING.md`).

### Its own window

You can use chiptales without opening a terminal first:

- **From the Start menu, Applications or the application menu.** A window
  named chiptales opens with the help. On Windows it opens in Windows
  Terminal, when it is installed, as a tab with the chiptales name and icon;
  otherwise in a console window with the chiptales icon. On macOS it opens in
  Terminal, on Linux in your default terminal.
- **Drop an export file on `chiptales.exe` (Windows).** A window opens with the
  file's summary.
- **Double-click `chiptales.exe` (Windows).** A window opens with the help.

The window stays open with a `chiptales>` prompt. Type commands without the
word `chiptales`:

```
chiptales> summary C:\Users\me\Documents\card.xml
chiptales> log
chiptales> sw 63C2
```

On macOS and Linux paths look like `/Users/me/Documents/card.xml`. A file path
on its own shows the summary, and dragging a file into the window types its
path. `show`, `summary`, `log` and `browse` without a file use the
last one.

While you type, suggestions appear below the line: the commands with a short
description, and then what the command expects: folders and XML files for the
card commands, tags for `tag`, status words for `sw`, the flags after `-` and
the styles after `--logo=`. The rest of the highlighted suggestion is shown in
grey after the cursor.

| Key | What it does |
|---|---|
| Tab | completes the highlighted suggestion; on an empty line lists the commands |
| ↑ ↓ | choose a suggestion; on an empty line go through earlier commands |
| → | takes the grey rest of the suggestion |
| Enter | runs the line; after choosing with ↑ ↓ it takes the suggestion first |
| Esc | hides the suggestions; a second Esc clears the line |
| Ctrl+C | clears the line; on an empty line closes the window |

`exit` closes the window.

## 2. Read your card

chiptales reads a payment card directly from a card reader, or decodes the XML
file that Cardpeek 0.8.4 saves. Both give the same views.

### With a card reader

Connect a smart card reader (many laptops have one built in) and insert
**your own** card. Then:

```
chiptales readers
chiptales read --summary
```

`readers` lists the readers with a number, whether a card is inserted and
whether the reader is contactless. `read` shows every item like `show`;
`--summary` and `--log` give the other views.

**Several readers.** When only one reader holds a card, `read` uses that one.
Otherwise it asks you to choose with `--reader 2` (the number from `readers`)
or with part of the reader's name, for example `--reader omnikey`.

**Drivers.** Most USB card readers follow the CCID standard, which Windows,
macOS and Linux support without a driver; on Debian and Ubuntu the `.deb`
package installs it together with `pcscd`. When a connected reader is not listed, chiptales says what to
check on your system: on Windows whether Device Manager shows it under
*Smart card readers* or as an unknown device, on Linux whether `pcscd` runs
and the CCID driver is installed. A reader that needs its own driver gets it
from the maker's website.

- **Limited mode.** By default chiptales does not send GET PROCESSING OPTIONS,
  because that command increases the card's transaction counter (ATC) by one,
  which the bank can see. Without it the card does not say where its records
  are, so chiptales tries the usual places and ends with *Limited mode: card
  was read without GET PROCESSING OPTIONS, some records may be missing.* Items
  it did not get, often the cardholder name, show as "not read" in the
  summary. Add `--gpo` for a full read.
- **Contactless cards** are read only after you type `read` to confirm, and
  one run reads at most one card. Keep other cards away from the reader.
- **Only read commands.** chiptales sends SELECT, GET PROCESSING OPTIONS,
  READ RECORD, GET DATA and GET RESPONSE. Every other command, such as PIN
  verification or anything that writes, is blocked in the code.
- **Trace.** `--trace trace.txt` saves the commands and responses, redacted as
  with `--redact`. chiptales never overwrites an existing file.

The installers and archives from the Releases page work with card readers on
every system, and so does every Windows build. A build of your own on Linux
or macOS needs cgo (see chapter 1); other builds say that they cannot use
card readers.

### From a Cardpeek export

1. Connect a smart card reader and insert **your own** card.
2. Start Cardpeek and choose the reader.
3. In the *Analyzer* menu run the EMV script. Cardpeek reads the card and
   shows a tree in the *card view* tab.
4. Click *Save* in the card view and store the XML file, for example as
   `card.xml`.

> **Keep this file private.** It contains your card number and possibly your
> name. Never upload it anywhere.

## 3. The summary

`summary` shows the most important facts on one screen:

```terminal lines=1-41
chiptales summary card.xml

 ■  chiptales · summary · card.xml · PAN masked
────────────────────────────────────────────────────────────────────────────────

── Card summary · A0000000031010 · Visa Credit/Debit ───────────────────────────
 Brand           Visa  Visa Credit/Debit
 Type            Credit  from application label
 Card number     4111 11** **** 1111  masked; --unmask shows it in full
 Security code   not stored on the chip  the CVV/CVC is only printed on the card
 Expires         2029-12-31
 Valid from      2024-12-01
 Cardholder      SAMPLE/CARDHOLDER
 Application     Visa Credit · A0000000031010
 Issuer country  Czechia (CZ)
 Currency        Czech Koruna (CZK), 2 decimal places
 Languages       Czech, English
 PIN tries       3 attempts left
 Transactions    66  last online at 64
 Service code    201
                 can be used internationally, chip must be used where possible;
                 normal authorisation; no restrictions

Allowed use (AUC 9F07)
 ✓ 1.8  Cash withdrawals in the issuer's country
 ✓ 1.7  Cash withdrawals abroad
 ✓ 1.6  Purchases of goods in the issuer's country
 ✓ 1.5  Purchases of goods abroad
 ✓ 1.4  Payments for services in the issuer's country
 ✓ 1.3  Payments for services abroad
 ✓ 1.2  Use at ATMs
 ✓ 1.1  Use at terminals other than ATMs
 ✗ 2.8  Cashback in the issuer's country
 ✗ 2.7  Cashback abroad

Cardholder verification (CVM List 8E)
 Amount X  0.00 CZK
 Amount Y  0.00 CZK
 Rule 1    Enciphered PIN checked online
           if the terminal supports this method; if it fails: try the next rule
 Rule 2    Signature (paper)
           if the terminal supports this method; if it fails: verification fails
 Rule 3    No verification required  always; if it fails: verification fails
 …
```

The output continues with the security features the card supports (AIP) and
the number of records in the transaction log.

What the lines mean:

| Line | Meaning |
|---|---|
| Brand | payment scheme and product, from the application ID (AID) |
| Type | credit, debit or prepaid, and where that information comes from. If the card does not say, chiptales writes "unknown" instead of guessing. |
| Card number | masked by default; see section 8 |
| Security code | the CVV/CVC is never on the chip, only printed on the card |
| Expires, Valid from | when the card application may be used |
| Cardholder | name stored on the chip; many newer cards leave it out |
| Issuer country, Currency | country of the bank and currency of the account |
| PIN tries | wrong offline PIN attempts left before the PIN is blocked |
| Transactions | the card's transaction counter (ATC), and its value at the last online approval |
| Service code | three digits from the magnetic stripe data: where the card works, how it is authorised, whether a PIN is needed |
| Allowed use | issuer rules for cash, purchases, ATMs, home and abroad |
| Cardholder verification | the order in which terminals try PIN, signature or no verification |

## 4. Every item: `show`

`show` lists everything the export contains, grouped by application and by
the command that returned it (SELECT, GET PROCESSING OPTIONS, GET DATA,
READ RECORD):

```terminal lines=1-2,164-176,187-192
chiptales show card.xml

 ■  chiptales · show · card.xml · PAN masked
────────────────────────────────────────────────────────────────────────────────
 …
Record 1 of file SFI 2
└─ 70  Record Template  133 B
   ├─ 5A  Application PAN  8 B
   │     4111 11** **** 1111
   │     → Card number; the check digit is valid.
   │     The card number (Primary Account Number). chiptales masks it by
   │     default.
   ├─ 5F24  Application Expiration Date  3 B  2029-12-31
   │     Last day the application may be used (YYMMDD).
   ├─ 5F25  Application Effective Date  3 B  2024-12-01
   │     First day the application may be used (YYMMDD).
   ├─ 5F28  Issuer Country Code  2 B  203  → Czechia (CZ)
   │     Country of the issuing bank as an ISO 3166 numeric code.
 …
   ├─ 9F07  Application Usage Control (AUC)  2 B
   │     FF00
   │     → Where and for what the issuer allows the card to be used. 8 of 10
   │     listed features set.
   │     ✓ 1.8  Cash withdrawals in the issuer's country
   │     ✓ 1.7  Cash withdrawals abroad
 …
```

*Shortened; … marks left-out lines.*

How to read one item:

- **`5F28`** is the tag, the code that identifies the data object.
- **Issuer Country Code** is its name, **2 B** its length in bytes.
- **203** is the decoded value, and **→ Czechia (CZ)** is what it means.
- The grey line below is a short description of the tag.
- For bit fields, every bit is listed as `byte.bit` with ✔ (set) or ✘ (not set).
  Long fields such as the TVR and Issuer Action Codes list only the set bits;
  `--raw` lists all of them.
- Tags chiptales does not know are shown as "unknown tag" with their hex value.
- Anything in the export that does not fit the card model is listed at the end
  under "Unrecognised input", so nothing is dropped silently.

Add `--raw` to see the hex value of every item.

## 5. Transaction log: `log`

Many cards keep a log of recent payments. `log` shows one payment in two
lines:

```terminal
chiptales log card.xml

 ■  chiptales · log · card.xml · PAN masked
────────────────────────────────────────────────────────────────────────────────

── Transaction log · A0000000031010 · Visa Credit/Debit ────────────────────────
  1  2026-10-28 14:02:11    349.00 CZK  Czechia  ATC 66
     Purchase · SAMPLE GROCERY PRAHA
  2  2026-10-25 09:15:40  1,200.00 CZK  Czechia  ATC 65
     Cash withdrawal · SAMPLE BANK ATM
  3  2026-10-20 18:47:03     12.50 EUR  Austria  ATC 64
     Purchase · SAMPLE CAFE WIEN
  4  2026-10-12 12:00:05     29.99 EUR  Germany  ATC 63
     Purchase · SAMPLE BOOKS BERLIN
  5  2026-10-03 08:01:02    150.00 CZK  Czechia  ATC 62
     Purchase with cashback · SAMPLE FUEL BRNO
```

In a wider window, or with `COLUMNS` set when writing to a file, the log
becomes a table:

```terminal columns=110
chiptales log card.xml

 ■  chiptales · log · card.xml · PAN masked
──────────────────────────────────────────────────────────────────────────────────────────────────────────────

── Transaction log · A0000000031010 · Visa Credit/Debit ──────────────────────────────────────────────────────
─────────────────────────────────────────────────────────────────────────────────────────────────────────
 #  Date        Time      Amount    Currency  Country  Type                    ATC  Merchant
─────────────────────────────────────────────────────────────────────────────────────────────────────────
 1  2026-10-28  14:02:11    349.00  CZK       Czechia  Purchase                66   SAMPLE GROCERY PRAHA
 2  2026-10-25  09:15:40  1,200.00  CZK       Czechia  Cash withdrawal         65   SAMPLE BANK ATM
 3  2026-10-20  18:47:03     12.50  EUR       Austria  Purchase                64   SAMPLE CAFE WIEN
 4  2026-10-12  12:00:05     29.99  EUR       Germany  Purchase                63   SAMPLE BOOKS BERLIN
 5  2026-10-03  08:01:02    150.00  CZK       Czechia  Purchase with cashback  62   SAMPLE FUEL BRNO
─────────────────────────────────────────────────────────────────────────────────────────────────────────
```

Columns the card does not record are left out. Not every card keeps a log.

## 6. Interactive view: `browse`

```
chiptales browse card.xml
```

The card is shown as a tree on the left and the details of the selected item
on the right.

| Key | Action |
|---|---|
| ↑ ↓, PgUp PgDn, Home End | move |
| Enter, Space | fold or unfold a branch |
| → ← | unfold / fold |
| / | search by tag, name or value; Enter confirms |
| n, N | next / previous match |
| J, K | scroll the detail pane |
| q, Esc | quit |

## 7. Tools for any card

These commands do not need an export and work for any chip card.

**Decode TLV data**, for example a response copied from Cardpeek's *reader*
tab. Spaces, line breaks and colons are ignored; a status word at the end is
explained separately:

```terminal
chiptales hex "6F 1B 84 07 A0 00 00 00 03 10 10 A5 10 50 0B 56 49 53 41 20 43 52 45 44 49 54 87 01 01 90 00"

 ■  chiptales · hex · PAN masked
────────────────────────────────────────────────────────────────────────────────

── TLV data (29 bytes) ─────────────────────────────────────────────────────────
└─ 6F  File Control Information (FCI) Template  27 B
   ├─ 84  Dedicated File (DF) Name  7 B  A0000000031010  → Visa Credit/Debit
   │     Name of the selected file. For a payment application it equals the AID.
   └─ A5  FCI Proprietary Template  16 B
      ├─ 50  Application Label  11 B  VISA CREDIT
      │     Short name of the application that a terminal may show to the
      │     cardholder, for example VISA DEBIT.
      └─ 87  Application Priority Indicator  1 B
            1
            → Priority 1 (1 is highest).
            Order in which applications should be offered, and whether the
            cardholder must confirm the choice.

 Status word  9000
 Kind         ok
 Success.
```

**Explain an ATR** (the card's answer to reset):

```terminal
chiptales atr "3B7E94000080 25D2031001005600000002 0200"

 ■  chiptales · atr
────────────────────────────────────────────────────────────────────────────────

── Answer To Reset · 3B7E9400008025D20310010056000000020200 ────────────────────
 TS         3B  direct convention
 T0         7E  14 historical bytes; next: TA1 TB1 TC1
 TA1        94  Fi=512 (max 5 MHz), Di=8: speed factor 64 clock cycles per bit
 TB1        00  programming voltage (deprecated, normally 00)
 TC1        00  extra guard time of 0 units
 Protocols  T=0
 TCK        none  not used when only T=0 is offered

Historical bytes (14) · compact-TLV (category 80)
 8025D20310010056000000020200
 Issuer identification number  D203100100
                               national registration (D + 203 = Czechia)
 Card issuer's data            000000020200

 Known card  Czech national identity card (eOP)
             Contact interface of the electronic ID card issued in Czechia.
```

**Explain a status word:**

```terminal
chiptales sw 63C2

 ■  chiptales · sw
────────────────────────────────────────────────────────────────────────────────

 Status word  63C2  matches 63CX
 Kind         warning
 Warning: verification failed, 2 tries left (or a counter with value 2).
```

**Look up tags:**

```
chiptales tag 9F07          one tag in detail
chiptales tags              all known tags
chiptales tags currency     tags whose name or description mentions "currency"
```

## 8. Privacy

| What | Default | `--redact` | `--unmask` |
|---|---|---|---|
| Card number | first 6 and last 4 digits | masked | full (after confirmation) |
| Name, IBAN, BIC, expiry | shown | hidden | shown |
| Issuer data in track 1/2 | always hidden | hidden | hidden |
| PIN block of a VERIFY command | always hidden | hidden | hidden |

- Use `--redact` when you want to share output, for example in a bug report.
- `--unmask` asks you to type `unmask` before it shows the full number. It
  refuses to run in scripts or with redirected input.
- chiptales never connects to the network and saves nothing, except a trace
  when you ask for one with `--trace`; the trace is always redacted.

## 9. Output options

| Option | Effect |
|---|---|
| `--no-color` or `NO_COLOR=1` | plain ASCII text, e.g. for saving to a file (a file or pipe gets it anyway) |
| `--ascii` | ASCII lines and symbols, for old consoles |
| `--raw` | hex value of every item |
| `COLUMNS=120` | output width when writing to a file or pipe |
| `-` as file name | read the export from standard input |
| `--logo=MODE` or `CHIPTALES_LOGO` | how the logo is drawn: `auto`, `sixel`, `blocks`, `ascii` |

Colours are turned off automatically when the output is not a terminal.

**The logo.** `chiptales version`, `--help` and `chiptales` without arguments
show the big logo; other commands start with a one-line banner (the small
mark, the command, the file and the privacy mode). The mark is computed from
the official vector logo:

- **Windows Terminal 1.22 and newer** (and other terminals with Sixel
  graphics) show it as a real image.
- **Other colour terminals and the classic Windows console** show it with block
  characters.
- **Files, pipes, `--no-color` and `--ascii`** get a plain ASCII version
  (`#` in the banner).

`auto` picks the best mode by asking the terminal; use `--logo=blocks` or
`--logo=ascii` if a terminal claims Sixel support but draws it badly.

## 10. When something goes wrong

| Message or exit code | What to do |
|---|---|
| exit code 1 | the file could not be read or is not a Cardpeek export; check the path and that it was saved from the card view |
| exit code 2 | wrong command line; run `chiptales help <command>` |
| "Unrecognised input" | parts of the export chiptales does not know; the rest is still decoded |
| "No transaction log found" | the next line says why: the card keeps no log (no tag 9F4D), Cardpeek did not read it, or the export holds its records without marking them as a log |
| strange characters in an old console | add `--ascii` |
| "no card reader found" | connect the reader; the lines after the message say what to check on your system (driver, Device Manager, `pcscd`) |
| "there is no card in the reader" | insert the card, chip first, or choose another reader with `--reader` |
| "the smart card service is not running" | on Windows start the *Smart Card* service, on Linux `pcscd` |
| "this build of chiptales cannot use card readers" | install chiptales from the Releases page, or build it with cgo (chapter 1) |
| *Windows protected your PC*, or macOS cannot verify the package | the installers are not signed yet; see chapter 1 |
| "Limited mode: …" at the end | some records may be missing; `--gpo` reads them all |

If something is not listed here, does not work as described, or you miss a
feature, open an issue at <https://github.com/krichle/chiptales/issues>.
Every suggestion and bug report is read and looked into. Add the version
(`chiptales version`), your operating system and what you did; never attach a
real card export, and share output only after `--redact`.

## 11. Responsible use

- Only read cards that you own or have explicit permission to read.
- chiptales cannot clone, emulate, write to or relay cards, and it never will.
- Do not publish raw dumps of real cards.

> **Never enter your PIN into a reading tool.** chiptales does not need it,
> and wrong attempts can block the card.

## 12. Licence

Different parts of chiptales are licensed differently:

| Part | Licence | In short |
|---|---|---|
| Source code | MIT License | use, change and share freely; keep the copyright notice |
| Documentation | CC BY 4.0 | share and adapt with credit to the author |
| Code examples and commands in the documentation | also MIT License | copy them freely into your own projects |
| Name, logo and mark | all rights reserved | may be used unmodified to refer to the project |
| Fonts IBM Plex and Inter | SIL Open Font License 1.1 | used for the logo and this guide |

The full texts are in the files `LICENSE`, `legal/LICENSE-docs` and
`legal/TRADEMARKS.md` of the repository. `chiptales licenses` prints the
licences of all bundled components.

chiptales is © 2026 Šimon Kotršál. EMV® is a registered trademark of EMVCo,
LLC. chiptales is an independent project, not affiliated with or endorsed by
EMVCo, Visa, Mastercard, any card issuer or the Cardpeek project.
