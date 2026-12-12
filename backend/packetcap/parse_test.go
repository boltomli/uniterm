package packetcap

import (
	"testing"
	"time"
)

// Regression (2026-12-12 audit F-051225eff2 / F-d19df25af6 / X-fbedf58863): a
// malformed frame must never panic the backend, whichever field the sender
// got wrong.
func TestParseFrameToleratesMalformedFields(t *testing.T) {
	build := func(totalLen uint16, payload []byte) []byte {
		eth := make([]byte, 14)
		eth[12], eth[13] = 0x08, 0x00 // IPv4
		ip := make([]byte, 20)
		ip[0] = 0x45 // v4, IHL=5
		ip[2] = byte(totalLen >> 8)
		ip[3] = byte(totalLen)
		ip[9] = 17 // UDP
		return append(append(eth, ip...), payload...)
	}
	frames := [][]byte{
		build(4, nil),                    // total-length < IHL
		build(0, nil),                    // total-length 0
		build(1000, nil),                 // total-length beyond the frame
		build(28, []byte{0, 0, 0, 0, 0}), // truncated UDP header
		build(40, make([]byte, 8)),       // DHCP-ish short payload
		build(60, make([]byte, 28+0x20)), // DHCP payload shorter than 236
		{0x00},                           // runt frame
	}
	for i, f := range frames {
		func() {
			defer func() {
				if r := recover(); r != nil {
					t.Fatalf("frame %d panicked: %v", i, r)
				}
			}()
			_ = ParseFrame(f, time.Now())
			_ = safeParseFrame(f)
		}()
	}
}
