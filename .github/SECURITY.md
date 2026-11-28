# Security policy

## Reporting a problem

Please report security problems **privately** through GitHub's
*Private vulnerability reporting* (the "Report a vulnerability" button on the
repository's *Security* tab). Do not open a public issue for them.

You can expect a first answer within two weeks.

## What counts as a security problem

Most serious:

- **Bypassing the command allow-list:** any way to make chiptales send a
  command other than SELECT, GET PROCESSING OPTIONS, READ RECORD, GET DATA or
  GET RESPONSE to a card, for example through a crafted class byte, chaining,
  T=0 handling or a code path that skips `iso7816.CheckCommand`.
- **Leaking sensitive data:** output that shows
  - an unmasked card number without `--unmask`;
  - issuer discretionary data or a PIN block, in any mode;
  - the name, IBAN, BIC or expiry date although `--redact` is used.
- **Network or file access** that chiptales is not supposed to perform.

Also welcome: crashes or hangs on crafted export files or hex input.

## What to include

- chiptales version (`chiptales version`) and operating system;
- the command line you used;
- a minimal **synthetic** input that shows the problem.

**Never attach data from a real card**, not even partly masked. Recreate the
problem with invented values and the public test number 4111 1111 1111 1111.
