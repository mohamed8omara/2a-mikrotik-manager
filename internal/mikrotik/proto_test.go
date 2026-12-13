package mikrotik

import (
	"bufio"
	"bytes"
	"testing"
)

func TestLengthRoundTrip(t *testing.T) {
	for _, n := range []int{0, 1, 127, 128, 16383, 16384, 2097151, 2097152, 268435455} {
		b := encodeLength(n)
		got, err := readLength(bufio.NewReader(bytes.NewReader(b)))
		if err != nil {
			t.Fatalf("len %d: %v", n, err)
		}
		if got != n {
			t.Fatalf("len %d decoded as %d", n, got)
		}
	}
}

func TestSentenceRoundTrip(t *testing.T) {
	var buf bytes.Buffer
	words := []string{"/ip/hotspot/user/add", "=name=K7M2QP4X", "=limit-uptime=2h"}
	if err := writeSentence(&buf, words...); err != nil {
		t.Fatal(err)
	}
	got, err := readSentence(bufio.NewReader(&buf))
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != len(words) {
		t.Fatalf("got %d words, want %d", len(got), len(words))
	}
	for i := range words {
		if got[i] != words[i] {
			t.Fatalf("word %d = %q, want %q", i, got[i], words[i])
		}
	}
}

func TestDecodeReply(t *testing.T) {
	rep := decodeReply([]string{"!re", "=name=abc", "=.id=*1", "!done"})
	if !rep.Done || len(rep.Records) != 1 || rep.Records[0]["name"] != "abc" {
		t.Fatalf("bad decode: %+v", rep)
	}
}

func TestLoginResponse(t *testing.T) {
	got, err := loginResponse("pass", "00112233445566778899aabbccddeeff")
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != 34 || got[:2] != "00" {
		t.Fatalf("bad response: %q", got)
	}
}
