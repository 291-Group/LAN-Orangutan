package types

import (
	"encoding/json"
	"testing"
)

func TestMACFormats(t *testing.T) {
	const mac = "D8:5E:D3:43:15:9C"
	for _, f := range MACFormats {
		got := FormatMAC(mac, f.ID)
		if got != f.Example {
			t.Errorf("%s = %s, want %s", f.ID, got, f.Example)
		}
		if back, ok := ParseMAC(got); !ok || back != "d8:5e:d3:43:15:9c" {
			t.Errorf("%s reads back as %q", got, back)
		}
	}
	for _, s := range []string{"", "not a mac"} {
		if got := FormatMAC(s, "hyphen"); got != s {
			t.Errorf("%q became %q", s, got)
		}
		if _, ok := ParseMAC(s); ok {
			t.Errorf("%q parsed", s)
		}
	}
}

// A damaged history is dropped, never an error: one would stop the whole
// device list loading.
func TestDamagedHistoryLoads(t *testing.T) {
	for in, want := range map[string]int{
		`"1000000-1010000,1100000-1200000"`: 2, `"1000000-1010000,junk,5-1,-,99"`: 1,
		`""`: 0, `null`: 0, `[1,2]`: 0, `7`: 0, `"9999999999999999999-1"`: 0,
	} {
		var d Device
		if err := json.Unmarshal([]byte(`{"ip":"10.0.0.1","online_history":`+in+`}`), &d); err != nil || len(d.OnlineHistory) != want {
			t.Errorf("%s: %d periods, %v", in, len(d.OnlineHistory), err)
		}
	}
	data, err := json.Marshal(OnlineHistory{})
	if err != nil || string(data) != `""` {
		t.Errorf("empty = %s, %v", data, err)
	}
}
