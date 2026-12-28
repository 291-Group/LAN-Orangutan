package types

import "testing"

func TestFormatMAC(t *testing.T) {
	cases := []struct {
		in, format, want string
	}{
		{"74:E9:BF:9E:FE:C0", MACFormatHyphen, "74e9-bf9e-fec0"},
		{"74:E9:BF:9E:FE:C0", MACFormatColon, "74:E9:BF:9E:FE:C0"},
		{"d8:5e:d3:43:15:9c", MACFormatColon, "D8:5E:D3:43:15:9C"},
		{"D8-5E-D3-43-15-9C", MACFormatHyphen, "d85e-d343-159c"},
		{"D8:5E:D3:43:15:9C", "unknown", "D8:5E:D3:43:15:9C"},
		{"", MACFormatHyphen, ""},
		{"not-a-mac", MACFormatHyphen, "not-a-mac"},
	}
	for _, c := range cases {
		if got := FormatMAC(c.in, c.format); got != c.want {
			t.Errorf("FormatMAC(%q, %q) = %q, want %q", c.in, c.format, got, c.want)
		}
	}
}

func TestValidMACFormat(t *testing.T) {
	for _, f := range []string{MACFormatColon, MACFormatHyphen} {
		if !ValidMACFormat(f) {
			t.Errorf("ValidMACFormat(%q) = false, want true", f)
		}
	}
	for _, f := range []string{"", "COLON", "dash", "hyphenated"} {
		if ValidMACFormat(f) {
			t.Errorf("ValidMACFormat(%q) = true, want false", f)
		}
	}
}
