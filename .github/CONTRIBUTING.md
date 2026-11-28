# Contributing to chiptales

chiptales is written and maintained by Šimon Kotršál (GitHub `krichle`).
Contributions are welcome under the rules below.

## License of contributions

By contributing you agree that code contributions are released under the MIT
License ([LICENSE](../LICENSE)) and documentation contributions under CC BY 4.0
([LICENSE-docs](../legal/LICENSE-docs)); code examples in the documentation are also
MIT. The copyright notice, the author, the project name and the logo stay as
they are ([TRADEMARKS.md](../legal/TRADEMARKS.md)); pull requests that change them are
not accepted. Materials follow [docs/brand.md](../docs/brand.md).

## Rules

- **No code copied from GPL projects such as Cardpeek.** Do not copy or translate
  code, scripts, tag tables, strings or test files from Cardpeek or any other
  GPL-licensed project. chiptales is an independent implementation written from
  public specifications.
- **No real card dumps, only synthetic test data.** Never commit exports, traces
  or hex dumps of real cards. Use the public test numbers such as
  4111 1111 1111 1111. Enable the pre-commit hook that checks this:

  ```
  git config core.hooksPath .githooks
  ```

- **No copied specification text.** Tag names, codes and bit meanings are
  facts and may be used; descriptions must be written in your own words.
- **No "EMV" in names** of packages, files, commands, flags or domains (EMVCo
  trademark). Descriptive text may use it.
- **Every Go file starts with** `// SPDX-License-Identifier: MIT`.
- **Non-goals are not accepted:** writing to cards, emulation, cloning,
  exporting track 2 for writing, relaying APDUs, GENERATE AC, trying PINs,
  bulk or continuous scanning, sending data over the network, BIN databases.
  See [docs/roadmap.md](../docs/roadmap.md#non-goals).
- **The command allow-list** (`internal/iso7816/allowlist.go`) is never extended
  beyond SELECT, GET PROCESSING OPTIONS, READ RECORD, GET DATA and GET RESPONSE.

## Workflow

1. Write table-driven tests for every change.
2. Run before every commit:

   ```
   gofmt -l .
   go vet ./...
   go test ./...
   ```

3. If the output of a command changes on purpose, refresh the golden files with
   `go test ./internal/cmd -update` and review the diff.
4. After changing dependencies run `go run ./tools/notices`.
5. Update the documentation that describes the changed behaviour in the same
   commit.
6. Everything in the repository is in English.

## Releases

1. Set `Release` in `internal/about/about.go` to the new version (`v1.2.3`),
   run `go run ./tools/mkguide` so that the user guide states it, and commit
   both. The Release workflow stops when the tag differs from `Release`.
2. Make sure that CI passes.
3. Tag the commit and push the tag:

   ```
   git tag v1.2.3
   git push origin v1.2.3
   ```

4. The Release workflow (`.github/workflows/release.yml`) builds the
   installers and archives for Windows, macOS and Linux and publishes the
   release with generated notes and `SHA256SUMS`. A tag with a suffix, such
   as `v0.1.0-beta.1`, is published as a pre-release.

To try the installers without a release, start the Release workflow by hand
(*Actions*, *Release*, *Run workflow*); the files are attached to the run.

The packaging files are in `packaging/`, the icons come from `tools/brand`
([docs/brand.md](../docs/brand.md)):

- `packaging/windows/chiptales.iss`: the Windows installer (Inno Setup 6).
  Build `dist/windows/chiptales-amd64.exe` and `chiptales-arm64.exe`, then run
  `iscc packaging\windows\chiptales.iss`. `packaging/windows/README.txt` is
  the plain-text readme of the program folder and the zip archives; the
  installer keeps its uninstaller in the `uninstall` subfolder.
- `packaging/macos/`: `chiptales.app` and the installer package. On a Mac:
  `sh packaging/macos/build.sh v1.2.3`.
- `packaging/linux/`: the nfpm configuration of the `.deb` and `.rpm`
  packages and the menu entry. Build `build/chiptales` with cgo, then run
  nfpm as the workflow does.

The installers name the author, the repository and the copyright; a test in
`internal/about` keeps them in sync with the constants there. Another test
checks that the Windows installer puts only files that open with a
double-click (`.exe`, `.txt`, `.pdf`) in the program folder, and that
`README.txt` lists them.
