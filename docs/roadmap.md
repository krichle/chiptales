# Roadmap

## Phase 1 (done): Cardpeek exports

chiptales decodes XML exports from Cardpeek 0.8.4: `show`, `summary`, `log`,
`browse`, plus the offline tools `hex`, `atr`, `sw`, `tag`, `tags`.

## Phase 2 (done): reading from a PC/SC reader

chiptales reads payment cards directly, so Cardpeek is no longer needed.
Reading from a reader is meant for payment (credit and debit) cards only; the
offline tools stay generic.

### Commands

```
chiptales readers                         list card readers
chiptales read [--reader <n|name>] [--gpo] [--trace <file>]
chiptales read --summary | --log          same views as summary and log
```

### Implementation

- Package `internal/source/pcsc` implements `CardSource` with
  `github.com/ebfe/scard`. Nothing after the card model changes. The reading
  sequence only needs a transport, so it is tested against a simulated card
  built from the synthetic test card (`internal/source/pcsc/pcsctest`).
- Reader selection when several readers are connected.
- T=0 handling: `61xx` → GET RESPONSE; `6Cxx` → repeat with the corrected Le.

### Reading sequence

1. SELECT PSE `1PAY.SYS.DDF01`; fall back to PPSE `2PAY.SYS.DDF01` (contactless
   readers) and to direct SELECT of known payment AIDs. Applications known not
   to be payment applications (identity documents) are never selected.
2. SELECT the application.
3. GET PROCESSING OPTIONS, **only with `--gpo`**. The PDOL is filled with
   defaults: zeros, terminal country and currency 203/CZK, TTQ (9F66) only for
   contactless reads. chiptales warns before sending it.
4. READ RECORD for the records listed in the AFL.
5. GET DATA 9F17, 9F36, 9F13, 9F4F.
6. Read the transaction log (SFI from 9F4D).

### Limited mode (default, without `--gpo`)

GET PROCESSING OPTIONS increases the card's transaction counter (ATC) by one,
which is harmless but visible to the bank. It is therefore off by default.
Without it the card does not reveal its AFL, so chiptales reads what it can
without changing the card's state:

- FCI (including 9F4D) and the transaction log records;
- GET DATA 9F17, 9F36, 9F13 and 9F4F;
- READ RECORD "blind": SFI 1 to 10, records 1 to 16 in each.
  - `6A83` (record not found): stop this SFI, continue with the next. Until
    a record of the SFI was found, records up to 4 are still tried, because
    some cards number the records of a file from 2.
  - `6A82` or `6985`: skip the whole SFI.
  - Any other error status: note it and continue with the next SFI.
  - The T=0 rules above apply.

At the end chiptales prints exactly:

> Limited mode: card was read without GET PROCESSING OPTIONS, some records may be missing. Use --gpo for a full read.

### Read-only rules (enforced in code)

- Every APDU passes `iso7816.CheckCommand` right before it is sent. There is no
  other path to the reader.
- Allowed instructions: SELECT (`A4`), GET PROCESSING OPTIONS (`A8`),
  READ RECORD (`B2`), GET DATA (`CA`), GET RESPONSE (`C0`). The check uses the
  instruction byte regardless of the class byte; class `FF` (reader commands)
  is refused.
- Everything else is blocked, in particular VERIFY (`20`), CHANGE PIN (`24`),
  UNBLOCK PIN (`2C`), GENERATE AC (`AE`), INTERNAL AUTHENTICATE (`88`),
  GET CHALLENGE (`84`) and all write commands (`D0`, `D2`, `D6`, `DC`, `E2`,
  `DA`, `DB`, …).
- The allow-list is one small file, `internal/iso7816/allowlist.go`, with its
  own tests, so it is easy to audit.

### Contactless readers

Before every read chiptales warns and asks for explicit confirmation. There is
no continuous or repeated reading mode: one run reads at most one card, then
the program ends.

### APDU trace

`--trace <file>` saves the command/response log. It is the only case in which
chiptales writes a file. The trace is always redacted as with `--redact`;
`--unmask` has no effect on it.

### cgo

`ebfe/scard` uses `winscard.dll` on Windows without cgo. On Linux and macOS it
needs cgo and pcsclite. The reader code is therefore behind build tags:

- Windows builds always read from card readers.
- Linux and macOS builds with cgo read from card readers (on Linux install
  `libpcsclite-dev` and run `pcscd`). The release workflow builds them
  natively: Linux on Ubuntu 22.04 for x64 and Arm, so the program runs on
  every distribution with the same or a newer C library, and macOS as one
  universal binary for Apple silicon and Intel.
- Builds without cgo, such as the cross-compiled archives of the CI
  workflow, say that this build cannot use card readers; exports still work.

### Installers

A tag `v1.2.3` runs `.github/workflows/release.yml`, which publishes a GitHub
release with the files below. Their names carry no version, so that the
download links in the README always give the newest release.

- Windows: `chiptales-windows-setup.exe` (Inno Setup; installs for
  the current user, x64 and Arm) and zip archives;
- macOS: `chiptales-macos.pkg` with `chiptales.app` and the
  `chiptales` command, and a tar.gz archive;
- Linux: `.deb` and `.rpm` packages for x64 and Arm, which depend on the
  PC/SC service, and tar.gz archives;
- `SHA256SUMS`.

Started from the menu, chiptales opens in a window of its own with its name
and icon: on Windows in Windows Terminal through a profile the installer adds
(or in the console window, which shows the icon of `chiptales.exe`), on macOS
in Terminal through `chiptales.app`, on Linux in the default terminal through
the menu entry. The launchers set `CHIPTALES_WINDOW=1`, which starts the
interactive mode as a double-click does on Windows. The program names the
window chiptales.

### Next

- Signed installers, so that Windows and macOS do not warn about them.

## Non-goals

chiptales will **never** support:

- writing to a card;
- card emulation;
- card cloning;
- exporting track 2 in a format suitable for writing to a magnetic stripe;
- relaying or proxying APDUs;
- GENERATE AC;
- trying or verifying PINs;
- bulk or continuous scanning of cards;
- sending data over the network;
- a BIN database for checking other people's card numbers.

Requests for these features are declined, including pull requests.
