// SPDX-License-Identifier: MIT

package payment

import "strings"

// CardKind guesses whether the application is debit, credit or prepaid.
// It returns "" when the card data does not say; the caller must then admit
// that instead of guessing.
func CardKind(aid, label, preferredName string) (kind, reason string) {
	if app, ok := LookupAID(aid); ok && app.Kind != "" {
		return app.Kind, "from application ID (" + app.Product + ")"
	}
	for _, src := range []struct{ text, from string }{
		{label, "application label"},
		{preferredName, "application preferred name"},
	} {
		t := strings.ToUpper(src.text)
		switch {
		case strings.Contains(t, "PREPAID"):
			return "prepaid", "from " + src.from
		case strings.Contains(t, "DEBIT"), strings.Contains(t, "ELECTRON"),
			strings.Contains(t, "V PAY"), strings.Contains(t, "MAESTRO"):
			return "debit", "from " + src.from
		case strings.Contains(t, "CREDIT"):
			return "credit", "from " + src.from
		}
	}
	return "", "not stated by the card"
}
