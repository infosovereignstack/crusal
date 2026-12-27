package main

import (
	"encoding/json"
	"strings"
	"testing"
	"time"
)

func TestHistory(t *testing.T) {
	now := time.Now().Unix()
	h := history{}
	for i := 31 * 24 * 4; i >= 0; i-- {
		h.record(map[string]sample{"zod": {Size: int64(i) + 1, CPU: 2.5, Packets: 100}}, now-int64(i)*900)
	}
	dir := t.TempDir()
	h.save(dir)
	saved := loadHistory(dir)
	if len(saved["zod"]) != 30*24*4+1 || saved.view(0, now) != nil {
		t.Fatal("bad retention")
	}
	for _, span := range []int64{3600, 86400, 7 * 86400, 30 * 86400} {
		rows := saved.view(span, now)["zod"]
		if len(rows) > 152 || rows[0].At != now-span || rows[len(rows)-1].At != now {
			t.Fatal("bad range", span)
		}
	}
}
func TestProcessReadings(t *testing.T) {
	m := packetCounts(",packets_in,packets_out,\nvere.981,124,12,\nother.1,not available,9,")
	if len(m) != 1 || m[981] != 136 {
		t.Fatal(m)
	}
	if !udpLine.MatchString("n*:41129\n") || !keysLine.MatchString("[life=[~ 1] rift=[~ 0]]") {
		t.Fatal("diagnostic fields")
	}
	if shipID.MatchString("zod\n+code") || deskID.MatchString("base, =verb &") {
		t.Fatal("unsafe generator argument")
	}
	raw, _ := json.Marshal(ship{Name: "zod", lens: 12321, pid: 55555})
	if strings.Contains(string(raw), "12321") || strings.Contains(string(raw), "55555") {
		t.Fatal("internal process details exposed")
	}
}
