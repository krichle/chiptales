// SPDX-License-Identifier: MIT

package payment

import "testing"

func TestKnownPaymentAIDs(t *testing.T) {
	aids := KnownPaymentAIDs()
	has := map[string]bool{}
	for _, a := range aids {
		has[a] = true
	}
	if !has["A0000000031010"] || !has["A0000000041010"] {
		t.Error("Visa and Mastercard must be known payment AIDs")
	}
	for _, a := range []string{"A0000002471001", "A0000002472001"} {
		if has[a] {
			t.Errorf("%s is an identity document, not a payment application", a)
		}
		if app, ok := LookupAID(a); !ok || app.IsPayment() {
			t.Errorf("%s should be known as a non-payment application", a)
		}
	}
}
