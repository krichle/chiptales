// SPDX-License-Identifier: MIT

package payment

// Bit meanings for the bit-field data objects. Positions follow the usual
// "byte.bit" notation: byte 1 is the leftmost byte, bit 8 the most
// significant bit. Bits not listed are reserved for future use.

type bitDef struct {
	Byte, Bit int
	Name      string
}

var aipBits = []bitDef{
	{1, 7, "Static data authentication (SDA) supported"},
	{1, 6, "Dynamic data authentication (DDA) supported"},
	{1, 5, "Cardholder verification supported"},
	{1, 4, "Terminal risk management must be performed"},
	{1, 3, "Issuer authentication supported"},
	{1, 2, "On-device cardholder verification supported (contactless)"},
	{1, 1, "Combined DDA / application cryptogram (CDA) supported"},
	{2, 8, "Contactless: EMV mode supported (kernel specific)"},
	{2, 1, "Relay resistance protocol supported (kernel specific)"},
}

var aucBits = []bitDef{
	{1, 8, "Cash withdrawals in the issuer's country"},
	{1, 7, "Cash withdrawals abroad"},
	{1, 6, "Purchases of goods in the issuer's country"},
	{1, 5, "Purchases of goods abroad"},
	{1, 4, "Payments for services in the issuer's country"},
	{1, 3, "Payments for services abroad"},
	{1, 2, "Use at ATMs"},
	{1, 1, "Use at terminals other than ATMs"},
	{2, 8, "Cashback in the issuer's country"},
	{2, 7, "Cashback abroad"},
}

var tvrBits = []bitDef{
	{1, 8, "Offline data authentication was not performed"},
	{1, 7, "Static data authentication (SDA) failed"},
	{1, 6, "Chip data needed for the checks is missing"},
	{1, 5, "Card is on the terminal's exception (hot) list"},
	{1, 4, "Dynamic data authentication (DDA) failed"},
	{1, 3, "Combined DDA / cryptogram (CDA) failed"},
	{1, 2, "SDA was selected"},
	{2, 8, "Card and terminal use different application versions"},
	{2, 7, "Application has expired"},
	{2, 6, "Application is not yet valid"},
	{2, 5, "Requested service is not allowed for this card"},
	{2, 4, "New card (never used online)"},
	{3, 8, "Cardholder verification was not successful"},
	{3, 7, "Card asked for an unknown verification method"},
	{3, 6, "PIN try limit exceeded"},
	{3, 5, "PIN required but the PIN pad is missing or broken"},
	{3, 4, "PIN required, PIN pad present, but no PIN was entered"},
	{3, 3, "Online PIN was entered"},
	{4, 8, "Amount is above the terminal floor limit"},
	{4, 7, "Lower limit of consecutive offline transactions exceeded"},
	{4, 6, "Upper limit of consecutive offline transactions exceeded"},
	{4, 5, "Transaction randomly selected to go online"},
	{4, 4, "Merchant forced the transaction online"},
	{5, 8, "Default transaction certificate data list was used"},
	{5, 7, "Issuer authentication failed"},
	{5, 6, "Issuer script failed before the final cryptogram"},
	{5, 5, "Issuer script failed after the final cryptogram"},
	{5, 4, "Relay resistance threshold exceeded (kernel specific)"},
	{5, 3, "Relay resistance time limits exceeded (kernel specific)"},
}

var ttqBits = []bitDef{
	{1, 8, "Magnetic stripe mode (MSD) supported"},
	{1, 6, "Contactless chip mode (qVSDC) supported"},
	{1, 5, "Contact chip supported"},
	{1, 4, "Offline-only reader"},
	{1, 3, "Online PIN supported"},
	{1, 2, "Signature supported"},
	{1, 1, "Offline data authentication for online transactions supported"},
	{2, 8, "Online cryptogram required"},
	{2, 7, "Cardholder verification required"},
	{2, 6, "Offline PIN supported (contact chip)"},
	{3, 8, "Issuer update processing supported"},
	{3, 7, "Consumer device verification (e.g. phone unlock) supported"},
}

var ctqBits = []bitDef{
	{1, 8, "Online PIN required"},
	{1, 7, "Signature required"},
	{1, 6, "Go online if offline authentication fails and the reader can go online"},
	{1, 5, "Switch interface if offline authentication fails"},
	{1, 4, "Go online if the application has expired"},
	{1, 3, "Switch interface for cash transactions"},
	{1, 2, "Switch interface for cashback transactions"},
	{2, 8, "Consumer device verification was performed"},
	{2, 7, "Card supports issuer update processing at the point of sale"},
}

var termCapBits = []bitDef{
	{1, 8, "Manual key entry"},
	{1, 7, "Magnetic stripe"},
	{1, 6, "Chip with contacts"},
	{2, 8, "Plaintext PIN checked by the card"},
	{2, 7, "Enciphered PIN checked online"},
	{2, 6, "Signature (paper)"},
	{2, 5, "Enciphered PIN checked by the card"},
	{2, 4, "No verification required"},
	{3, 8, "Static data authentication (SDA)"},
	{3, 7, "Dynamic data authentication (DDA)"},
	{3, 6, "Card capture"},
	{3, 4, "Combined DDA / cryptogram (CDA)"},
}

// cvmMethods maps the low six bits of a CVM rule's first byte.
var cvmMethods = map[byte]string{
	0x00: "Fail cardholder verification",
	0x01: "Plaintext PIN checked by the card",
	0x02: "Enciphered PIN checked online",
	0x03: "Plaintext PIN checked by the card, and signature",
	0x04: "Enciphered PIN checked by the card",
	0x05: "Enciphered PIN checked by the card, and signature",
	0x1E: "Signature (paper)",
	0x1F: "No verification required",
	0x3F: "Not available for use",
}

// cvmConditions maps the second byte of a CVM rule.
var cvmConditions = map[byte]string{
	0x00: "always",
	0x01: "if unattended cash",
	0x02: "if not unattended cash, not manual cash and not cashback",
	0x03: "if the terminal supports this method",
	0x04: "if manual cash",
	0x05: "if purchase with cashback",
	0x06: "if in application currency and under X",
	0x07: "if in application currency and over X",
	0x08: "if in application currency and under Y",
	0x09: "if in application currency and over Y",
}

var transactionTypes = map[string]string{
	"00": "Purchase",
	"01": "Cash withdrawal",
	"09": "Purchase with cashback",
	"17": "Cash disbursement",
	"20": "Refund",
	"30": "Balance inquiry",
	"31": "Balance inquiry",
	"40": "Transfer",
	"50": "Payment",
}

var serviceCode1 = map[byte]string{
	'1': "can be used internationally",
	'2': "can be used internationally, chip must be used where possible",
	'5': "national use only",
	'6': "national use only, chip must be used where possible",
	'7': "private card, no interchange",
	'9': "test card",
}

var serviceCode2 = map[byte]string{
	'0': "normal authorisation",
	'2': "must be authorised online by the issuer",
	'4': "must be authorised online by the issuer unless a bilateral agreement applies",
}

var serviceCode3 = map[byte]string{
	'0': "no restrictions, PIN required",
	'1': "no restrictions",
	'2': "goods and services only",
	'3': "ATM only, PIN required",
	'4': "cash only",
	'5': "goods and services only, PIN required",
	'6': "no restrictions, PIN asked when a PIN pad is present",
	'7': "goods and services only, PIN asked when a PIN pad is present",
}

var terminalTypeOperator = map[byte]string{
	'1': "financial institution",
	'2': "merchant",
	'3': "cardholder",
}

var terminalTypeEnv = map[byte]string{
	'1': "attended, online only",
	'2': "attended, offline with online capability",
	'3': "attended, offline only",
	'4': "unattended, online only",
	'5': "unattended, offline with online capability",
	'6': "unattended, offline only",
}
