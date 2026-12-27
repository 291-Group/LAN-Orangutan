package types

// CSVCell makes a text value safe to open in a spreadsheet. Excel, LibreOffice
// and Google Sheets treat a cell starting with = + - @ (or a tab or carriage
// return before one) as a formula, and hostnames come from the network, where
// any device can name itself `=HYPERLINK(...)`. A leading apostrophe makes the
// spreadsheet show the text as text; it is the standard defence (OWASP).
func CSVCell(s string) string {
	if s == "" {
		return s
	}
	switch s[0] {
	case '=', '+', '-', '@', '\t', '\r':
		return "'" + s
	}
	return s
}
