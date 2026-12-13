package mikrotik

import (
	"bufio"
	"encoding/hex"
	"fmt"
	"io"
)

// RouterOS API wire protocol: every sentence is a list of words. A word is a
// length prefix followed by the bytes. Lengths below 0x80 fit in one byte;
// larger lengths use a leading marker byte and the remaining big-endian bytes.
func encodeLength(l int) []byte {
	switch {
	case l < 0x80:
		return []byte{byte(l)}
	case l < 0x4000:
		return []byte{byte(l>>8) | 0x80, byte(l)}
	case l < 0x200000:
		return []byte{byte(l>>16) | 0xC0, byte(l >> 8), byte(l)}
	case l < 0x10000000:
		return []byte{byte(l>>24) | 0xE0, byte(l >> 16), byte(l >> 8), byte(l)}
	default:
		return []byte{0xF0, byte(l >> 24), byte(l >> 16), byte(l >> 8), byte(l)}
	}
}

func writeSentence(w io.Writer, words ...string) error {
	var buf []byte
	for _, word := range words {
		buf = append(buf, encodeLength(len(word))...)
		buf = append(buf, word...)
	}
	buf = append(buf, 0)
	_, err := w.Write(buf)
	return err
}

func readLength(r *bufio.Reader) (int, error) {
	b, err := r.ReadByte()
	if err != nil {
		return 0, err
	}
	switch {
	case b&0x80 == 0x00:
		return int(b), nil
	case b&0xC0 == 0x80:
		b2, err := r.ReadByte()
		if err != nil {
			return 0, err
		}
		return int(b&^0x80)<<8 | int(b2), nil
	case b&0xE0 == 0xC0:
		rest := make([]byte, 2)
		if _, err := io.ReadFull(r, rest); err != nil {
			return 0, err
		}
		return int(b&^0xC0)<<16 | int(rest[0])<<8 | int(rest[1]), nil
	case b&0xF0 == 0xE0:
		rest := make([]byte, 3)
		if _, err := io.ReadFull(r, rest); err != nil {
			return 0, err
		}
		return int(b&^0xE0)<<24 | int(rest[0])<<16 | int(rest[1])<<8 | int(rest[2]), nil
	default:
		rest := make([]byte, 4)
		if _, err := io.ReadFull(r, rest); err != nil {
			return 0, err
		}
		return int(rest[0])<<24 | int(rest[1])<<16 | int(rest[2])<<8 | int(rest[3]), nil
	}
}

// readSentence reads one sentence (up to the zero-length terminator word).
func readSentence(r *bufio.Reader) ([]string, error) {
	var words []string
	for {
		l, err := readLength(r)
		if err != nil {
			return words, err
		}
		if l == 0 {
			return words, nil
		}
		buf := make([]byte, l)
		if _, err := io.ReadFull(r, buf); err != nil {
			return words, err
		}
		words = append(words, string(buf))
	}
}

// Reply is a decoded RouterOS API reply: the terminating word plus its
// attributes and any !re records that arrived before it.
type Reply struct {
	Done       bool
	Trap       bool
	Fatal      bool
	Attributes map[string]string
	Records    []map[string]string
}

func decodeReply(words []string) Reply {
	rep := Reply{Attributes: map[string]string{}}
	var cur map[string]string
	for _, w := range words {
		switch {
		case w == "!done":
			rep.Done = true
			cur = rep.Attributes
		case w == "!trap":
			rep.Trap = true
			cur = map[string]string{}
		case w == "!fatal":
			rep.Fatal = true
			cur = map[string]string{}
		case w == "!re":
			cur = map[string]string{}
			rep.Records = append(rep.Records, cur)
		case len(w) > 0 && w[0] == '=':
			if cur == nil {
				cur = rep.Attributes
			}
			k, v := splitAttr(w)
			cur[k] = v
		case w == "!empty":
			// no payload
		}
	}
	return rep
}

func splitAttr(w string) (string, string) {
	for i := 1; i < len(w); i++ {
		if w[i] == '=' {
			return w[1:i], w[i+1:]
		}
	}
	return w[1:], ""
}

// loginResponse builds the legacy challenge-response answer:
// "00" + md5(0x00 + password + challenge).
func loginResponse(password, challengeHex string) (string, error) {
	ch, err := hex.DecodeString(challengeHex)
	if err != nil {
		return "", fmt.Errorf("bad login challenge: %w", err)
	}
	sum := md5Sum(append([]byte{0}, append([]byte(password), ch...)...))
	return "00" + hex.EncodeToString(sum), nil
}
