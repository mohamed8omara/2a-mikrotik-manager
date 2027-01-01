package discovery

import (
	"encoding/binary"
	"net"
	"strings"
	"testing"
	"time"
)

func tlv(typ int, val []byte) []byte {
	b := make([]byte, 4+len(val))
	binary.LittleEndian.PutUint16(b[0:], uint16(typ))
	binary.LittleEndian.PutUint16(b[2:], uint16(len(val)))
	copy(b[4:], val)
	return b
}

func packet(tlvs ...[]byte) []byte {
	out := []byte{0, 0, 0, 0}
	for _, t := range tlvs {
		out = append(out, t...)
	}
	return out
}

func TestParseMNDPReadsRouterosFields(t *testing.T) {
	mac := []byte{0xAA, 0xBB, 0xCC, 0xDD, 0xEE, 0xFF}
	up := make([]byte, 4)
	binary.LittleEndian.PutUint32(up, 3*3600+20*60)
	b := packet(
		tlv(1, mac),
		tlv(5, []byte("2A-Kiosk")),
		tlv(6, []byte("6.49.10 (stable)")),
		tlv(7, []byte("MikroTik")),
		tlv(8, up),
		tlv(11, []byte("hAP ac2")),
		tlv(17, []byte{192, 168, 88, 1}),
	)
	d, ok := parseMNDP(b)
	if !ok {
		t.Fatal("packet was not recognised")
	}
	if d.MAC != "aa:bb:cc:dd:ee:ff" {
		t.Errorf("mac = %q", d.MAC)
	}
	if d.Identity != "2A-Kiosk" {
		t.Errorf("identity = %q", d.Identity)
	}
	if d.Version != "6.49.10 (stable)" {
		t.Errorf("version = %q", d.Version)
	}
	if d.Board != "hAP ac2" {
		t.Errorf("board = %q", d.Board)
	}
	if d.Address != "192.168.88.1" {
		t.Errorf("address = %q", d.Address)
	}
	if d.Uptime == "" {
		t.Error("uptime was not decoded")
	}
}

func TestParseMNDPIgnoresJunk(t *testing.T) {
	for _, b := range [][]byte{nil, {1, 2}, {0, 0, 0, 0}, packet(tlv(9, []byte("x")))} {
		if _, ok := parseMNDP(b); ok {
			t.Fatalf("junk accepted: %v", b)
		}
	}
}

func TestParseMNDPTruncatedTLV(t *testing.T) {
	b := packet(tlv(5, []byte("router")))
	b = append(b, 5, 0, 40, 0) // claims 40 bytes, none follow
	d, ok := parseMNDP(b)
	if !ok || d.Identity != "router" {
		t.Fatalf("truncated packet lost the good TLV: %+v %v", d, ok)
	}
}

func TestSubnetHintQuietForUnreadableAddress(t *testing.T) {
	if got := SubnetHint(""); got != "" {
		t.Errorf("empty host produced a hint: %q", got)
	}
	if got := SubnetHint("router.local"); got != "" {
		t.Errorf("hostname produced a hint: %q", got)
	}
}

func TestSweepNeverScansWideNetworks(t *testing.T) {
	locals := []Local{{Name: "eth0", Address: "10.1.2.3", Mask: "255.255.0.0", Network: "10.1.0.0/16"}}
	n, devs := sweep(t.Context(), locals, 500*1e6)
	if n != 0 || len(devs) != 0 {
		t.Fatalf("wide network was swept: %d hosts", n)
	}
}

func TestDiscoverTriesTheSavedAddressFirst(t *testing.T) {
	ln, err := net.Listen("tcp", "127.0.0.1:8729")
	if err != nil {
		t.Skip("port 8729 is busy here")
	}
	defer ln.Close()
	go func() {
		for {
			c, err := ln.Accept()
			if err != nil {
				return
			}
			_ = c.Close()
		}
	}()

	res := Discover(t.Context(), 1500*time.Millisecond, "127.0.0.1")
	var saved *Device
	for i := range res.Devices {
		if res.Devices[i].Address == "127.0.0.1" {
			saved = &res.Devices[i]
		}
	}
	if saved == nil {
		t.Fatalf("the saved address was not tried: %+v", res.Devices)
	}
	if !saved.Saved {
		t.Error("device is not marked as the saved address")
	}
}

func TestEmptyNoteMentionsTheSavedAddress(t *testing.T) {
	res := Discover(t.Context(), 800*time.Millisecond, "10.9.9.9")
	if len(res.Devices) != 0 {
		t.Skip("something answered on the network")
	}
	if !strings.Contains(res.Note, "10.9.9.9") {
		t.Errorf("note does not mention the saved address: %q", res.Note)
	}
}
