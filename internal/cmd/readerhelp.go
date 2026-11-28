// SPDX-License-Identifier: MIT

package cmd

// hintError is an error followed by advice on what to do about it, printed
// on its own lines after the error.
type hintError struct {
	err  error
	hint string
}

func (h hintError) Error() string { return h.err.Error() }
func (h hintError) Unwrap() error { return h.err }

// noReaderHelp says what to check when no card reader is found. Most readers
// follow the USB CCID standard, which every supported system drives itself,
// so a missing driver is the exception, and the place to look differs by
// system.
func noReaderHelp(goos string) string {
	const common = "Most USB card readers work without installing a driver. If yours is plugged in but not listed, "
	switch goos {
	case "windows":
		return common + `open Device Manager: the reader should be under "Smart card readers". If it is listed as an unknown device or with a warning sign, install the driver from the reader maker's website.`
	case "darwin":
		return common + "unplug it and plug it in again; if it is still missing, install the driver from the reader maker's website."
	default:
		return common + "check that the card reader service runs (sudo systemctl enable --now pcscd.socket) and that the CCID driver is installed (package libccid on Debian and Ubuntu, pcsc-lite-ccid on Fedora); other readers need the driver from the reader maker's website."
	}
}
