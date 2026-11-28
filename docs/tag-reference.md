# Tag reference

chiptales knows the data objects below. Names, codes and bit meanings are facts
from the public EMV and ISO/IEC 7816 specifications; the descriptions shown by
`chiptales tag <tag>` and `chiptales show` are written in our own words. Tags
not listed here are shown as "unknown tag" with their hex value.

## Where tags are found

| Location | Meaning |
|---|---|
| FCI | answer to SELECT (File Control Information) |
| directory | entries of the PSE/PPSE directory |
| GPO | answer to GET PROCESSING OPTIONS |
| record | records read with READ RECORD |
| GET DATA | values the card returns to GET DATA |
| GENERATE AC | answer to GENERATE AC (not sent by chiptales, but may appear in data) |
| INTERNAL AUTHENTICATE | answer to INTERNAL AUTHENTICATE (not sent by chiptales, but may appear in data) |
| terminal | data supplied by the terminal; appears in DOLs and in the transaction log |
| log | transaction log records |

## Decoders

Tags marked *yes* in the table have a dedicated decoder:

- **Bit fields**, listed bit by bit as `byte.bit` with ✓/✗:
  82 AIP, 9F07 AUC, 95 TVR, 9F0D/9F0E/9F0F Issuer Action Codes (with what the
  code means: decline, go online, default action), 9F66 TTQ, 9F6C CTQ,
  9F33 terminal capabilities.
- **8E CVM List:** amounts X and Y in the application currency, every rule with
  method, condition and what happens when it fails.
- **94 AFL:** SFI, record range and records used for offline authentication.
- **DOLs** 8C, 8D, 9F38, 9F49 and the log format 9F4F: requested tags with names
  and lengths.
- **57 / 9F6B Track 2 and 56 Track 1:** card number, expiry, service code with
  the meaning of all three digits; discretionary data is always hidden.
- **Transaction log** (9F4D + 9F4F + records): table with date, time, amount,
  currency, country, type, counter and merchant.
- **Codes to names:** countries (5F28, 9F1A, 5F55, 5F56), currencies (5F2A,
  9F42), languages (5F2D), AIDs (4F, 84).
- **Dates** (YYMMDD) and **amounts** (BCD, with decimals from 9F44 or ISO 4217).
- **Small values:** 9F17 PIN tries left, 9F36/9F13 counters, 9F27 cryptogram
  type, 9C transaction type, 87 priority, 9F35 terminal type, 9F34 CVM results.

## Tags

| Tag | Name | Found in | Decoder |
|---|---|---|---|
| `42` | Issuer Identification Number (IIN) | FCI | yes |
| `4F` | Application Identifier (AID) | FCI, directory | yes |
| `50` | Application Label | FCI, directory | yes |
| `56` | Track 1 Data | record | yes |
| `57` | Track 2 Equivalent Data | record, GPO | yes |
| `5A` | Application PAN | record | yes |
| `5F20` | Cardholder Name | record | yes |
| `5F24` | Application Expiration Date | record | yes |
| `5F25` | Application Effective Date | record | yes |
| `5F28` | Issuer Country Code | record | yes |
| `5F2A` | Transaction Currency Code | terminal, log | yes |
| `5F2D` | Language Preference | FCI | yes |
| `5F30` | Service Code | record | yes |
| `5F34` | PAN Sequence Number | record | yes |
| `5F50` | Issuer URL | record | yes |
| `5F53` | International Bank Account Number (IBAN) | record | yes |
| `5F54` | Bank Identifier Code (BIC) | record | yes |
| `5F55` | Issuer Country Code (alpha-2) | record | yes |
| `5F56` | Issuer Country Code (alpha-3) | record | yes |
| `61` | Application Template | directory |  |
| `6F` | File Control Information (FCI) Template | FCI |  |
| `70` | Record Template | record |  |
| `77` | Response Message Template Format 2 | GPO, GENERATE AC |  |
| `80` | Response Message Template Format 1 | GPO, GENERATE AC |  |
| `82` | Application Interchange Profile (AIP) | GPO | yes |
| `84` | Dedicated File (DF) Name | FCI | yes |
| `87` | Application Priority Indicator | FCI, directory | yes |
| `88` | Short File Identifier (SFI) | FCI | yes |
| `8A` | Authorisation Response Code | terminal | yes |
| `8C` | Card Risk Management Data Object List 1 (CDOL1) | record | yes |
| `8D` | Card Risk Management Data Object List 2 (CDOL2) | record | yes |
| `8E` | Cardholder Verification Method (CVM) List | record | yes |
| `8F` | Certification Authority Public Key Index | record | yes |
| `90` | Issuer Public Key Certificate | record | yes |
| `91` | Issuer Authentication Data | terminal |  |
| `92` | Issuer Public Key Remainder | record | yes |
| `93` | Signed Static Application Data | record | yes |
| `94` | Application File Locator (AFL) | GPO | yes |
| `95` | Terminal Verification Results (TVR) | terminal, log | yes |
| `9A` | Transaction Date | terminal, log | yes |
| `9C` | Transaction Type | terminal, log | yes |
| `9F02` | Amount, Authorised | terminal, log | yes |
| `9F03` | Amount, Other | terminal, log | yes |
| `9F07` | Application Usage Control (AUC) | record | yes |
| `9F08` | Application Version Number (card) | record | yes |
| `9F0A` | Application Selection Registered Proprietary Data | FCI |  |
| `9F0B` | Cardholder Name Extended | record | yes |
| `9F0D` | Issuer Action Code - Default | record | yes |
| `9F0E` | Issuer Action Code - Denial | record | yes |
| `9F0F` | Issuer Action Code - Online | record | yes |
| `9F10` | Issuer Application Data (IAD) | GENERATE AC |  |
| `9F11` | Issuer Code Table Index | FCI | yes |
| `9F12` | Application Preferred Name | FCI | yes |
| `9F13` | Last Online ATC Register | GET DATA | yes |
| `9F17` | PIN Try Counter | GET DATA | yes |
| `9F1A` | Terminal Country Code | terminal, log | yes |
| `9F1E` | Interface Device (IFD) Serial Number | terminal | yes |
| `9F1F` | Track 1 Discretionary Data | record | yes |
| `9F20` | Track 2 Discretionary Data | record | yes |
| `9F21` | Transaction Time | terminal, log | yes |
| `9F26` | Application Cryptogram | GENERATE AC |  |
| `9F27` | Cryptogram Information Data (CID) | GENERATE AC, log | yes |
| `9F32` | Issuer Public Key Exponent | record | yes |
| `9F33` | Terminal Capabilities | terminal | yes |
| `9F34` | Cardholder Verification Method (CVM) Results | terminal | yes |
| `9F35` | Terminal Type | terminal | yes |
| `9F36` | Application Transaction Counter (ATC) | GET DATA, GENERATE AC, log | yes |
| `9F37` | Unpredictable Number | terminal |  |
| `9F38` | Processing Options Data Object List (PDOL) | FCI | yes |
| `9F40` | Additional Terminal Capabilities | terminal |  |
| `9F42` | Application Currency Code | record | yes |
| `9F44` | Application Currency Exponent | record | yes |
| `9F45` | Data Authentication Code | terminal |  |
| `9F46` | ICC Public Key Certificate | record | yes |
| `9F47` | ICC Public Key Exponent | record | yes |
| `9F48` | ICC Public Key Remainder | record | yes |
| `9F49` | Dynamic Data Authentication Data Object List (DDOL) | record | yes |
| `9F4A` | Static Data Authentication Tag List | record | yes |
| `9F4B` | Signed Dynamic Application Data | INTERNAL AUTHENTICATE, GENERATE AC | yes |
| `9F4C` | ICC Dynamic Number | terminal |  |
| `9F4D` | Log Entry | FCI | yes |
| `9F4E` | Merchant Name and Location | terminal, log | yes |
| `9F4F` | Log Format | GET DATA | yes |
| `9F5D` | Available Offline Spending Amount | GPO, GET DATA | yes |
| `9F66` | Terminal Transaction Qualifiers (TTQ) | terminal | yes |
| `9F68` | Card Additional Processes | record |  |
| `9F69` | Card Authentication Related Data | record |  |
| `9F6B` | Track 2 Data | record | yes |
| `9F6C` | Card Transaction Qualifiers (CTQ) | GPO, record | yes |
| `9F6E` | Form Factor Indicator / Third Party Data | record |  |
| `9F7C` | Customer Exclusive Data | GPO, GENERATE AC |  |
| `A5` | FCI Proprietary Template | FCI |  |
| `BF0C` | FCI Issuer Discretionary Data | FCI |  |

## Other tables

| Table | Content |
|---|---|
| Status words | ISO/IEC 7816-4 status words with meanings (`chiptales sw`) |
| Known ATRs | answers to reset of known cards, e.g. the Czech identity card (`chiptales atr`) |
| AIDs | Visa, Visa Electron, V PAY, Mastercard, Maestro, American Express, Discover, JCB, UnionPay, Interac, girocard, Mir, ICAO eMRTD and others |

## Data sources

| Table | Source | Retrieved |
|---|---|---|
| Countries (ISO 3166-1 numeric) | United Nations Statistics Division, M49 standard country codes; Taiwan (158) added from ISO 3166-1 | 2026-11-01 |
| Currencies (ISO 4217) | SIX Group, ISO 4217 list one, published 2026-09-17 | 2026-11-01 |
| Languages (ISO 639) | Library of Congress, ISO 639-2 code list | 2026-11-01 |

Only codes and English names (and minor units for currencies) are used. The
tables are generated by `tools/gendata`.
