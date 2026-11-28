# Cardpeek XML export format

This page describes the structure of the XML file that Cardpeek 0.8.4 writes
with *Save* in its card view, as far as chiptales relies on it. It describes
elements and attributes only. chiptales is an independent implementation and
contains no Cardpeek code.

## File

- An XML declaration. Cardpeek writes a non-standard pseudo-attribute
  (`type` instead of `encoding`), so chiptales ignores the declaration.
- Root element `<cardpeek>` without attributes.
- First child `<version>` with the Cardpeek version that wrote the file.
- Then one or more `<node>` elements, nested to any depth.
- Elements are indented with two spaces. Files written on Windows may use CRLF
  line ends.

## Nodes and attributes

A `<node>` has no XML attributes. Its properties are child elements
`<attr name="...">value</attr>`, followed by its child `<node>` elements. An
empty node may be written as `<node />`.

Common attribute names:

| Name | Meaning |
|---|---|
| `classname` | kind of node, e.g. `card`, `atr`, `application`, `header`, `block`, `file`, `record`, `item` |
| `label` | human-readable label |
| `id` | identifier: a tag in hex for data objects, a number for files and records, `#` plus hex for applications |
| `size` | length of the value |
| `val` | the value |
| `alt` | an interpreted form of the value |

Scripts may add other attribute names; chiptales ignores unknown ones.

## Values

- **Bytes** are written as `<attr name="val" encoding="bytes">8:A0000000031010</attr>`.
  The number before the colon is the bit width of each element: `8` for bytes
  in hex, `4` for nibbles, `1` for bits. Versions before 0.8.3 used `type="bytes"`
  instead of `encoding="bytes"`. Hex may be in either case.
- **Text** is written as escaped XML text. Any attribute can hold bytes or text.
- Text may contain bytes that are not valid UTF-8; chiptales reads them as
  ISO 8859-1.

## Tree of a payment card

```
node card
├─ node atr                      val = ATR bytes
├─ node application              id = #<hex of 1PAY.SYS.DDF01>  (directory)
│  ├─ node header                val = answer to SELECT; children = data objects
│  └─ node file  id=1
│     └─ node record id=1        children = data objects
└─ node application              id = #A0000000031010
   ├─ node header                answer to SELECT
   ├─ node block                 label processing_options; answer to GPO
   ├─ node block  id=9F36 ...    values read with GET DATA
   ├─ node file   id=<SFI>
   │  └─ node record id=<n>      data objects (or raw val when not TLV)
   └─ node file   label log file
      ├─ node block              label log format; val = 9F4F
      └─ node record id=<n>      one child per log field, in format order
```

Data objects are nodes whose `id` is the tag. Constructed tags (such as `6F`,
`70`, `A5`) have child nodes instead of a value. Primitive tags have a `val`;
Cardpeek may add explanatory child nodes below them (bit lists, AFL entries),
which chiptales ignores because it decodes the value itself.

Command and response APDUs are not stored in the export.

## How chiptales maps it

| Export | chiptales model |
|---|---|
| first `atr` node | `Card.ATR` |
| `application` | `App`; directory when the id decodes to `1PAY.SYS.DDF01` or `2PAY.SYS.DDF01` |
| `header` / label containing "select" | `App.FCI` (parsed from `val`, otherwise rebuilt from children) |
| label containing "processing" | `App.GPO` |
| `file` with label containing "log" | `App.Log` |
| other `file` → `record` | `App.Records` |
| other nodes with a tag as `id` | `App.GetData` (or `Card.Extra` at card level) |
| anything else | `Card.Unrecognized`, listed in the output |
