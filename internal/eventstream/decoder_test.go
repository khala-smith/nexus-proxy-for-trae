package eventstream

import (
	"bytes"
	"encoding/binary"
	"hash/crc32"
	"io"
	"testing"
)

// buildMessage constructs a valid AWS Event Stream binary message.
func buildMessage(headers map[string]string, payload []byte) []byte {
	// Encode headers
	var hdrBuf bytes.Buffer
	for name, value := range headers {
		hdrBuf.WriteByte(byte(len(name)))
		hdrBuf.WriteString(name)
		hdrBuf.WriteByte(headerTypeString) // type 7 = string
		binary.Write(&hdrBuf, binary.BigEndian, uint16(len(value)))
		hdrBuf.WriteString(value)
	}
	headerBytes := hdrBuf.Bytes()

	// total = 12 (prelude) + headers + payload + 4 (message CRC)
	totalLength := uint32(12 + len(headerBytes) + len(payload) + 4)
	headersLength := uint32(len(headerBytes))

	// Build prelude
	prelude := make([]byte, 12)
	binary.BigEndian.PutUint32(prelude[0:4], totalLength)
	binary.BigEndian.PutUint32(prelude[4:8], headersLength)
	preludeCRC := crc32.Checksum(prelude[0:8], crc32Table)
	binary.BigEndian.PutUint32(prelude[8:12], preludeCRC)

	// Build full message without message CRC
	var msg bytes.Buffer
	msg.Write(prelude)
	msg.Write(headerBytes)
	msg.Write(payload)

	// Compute and append message CRC
	messageCRC := crc32.Checksum(msg.Bytes(), crc32Table)
	binary.Write(&msg, binary.BigEndian, messageCRC)

	return msg.Bytes()
}

func TestDecodeSimpleMessage(t *testing.T) {
	payload := []byte(`{"text":"hello"}`)
	headers := map[string]string{
		":event-type":   "contentBlockDelta",
		":content-type": "application/json",
		":message-type": "event",
	}

	data := buildMessage(headers, payload)
	decoder := NewDecoder(bytes.NewReader(data))

	msg, err := decoder.Decode()
	if err != nil {
		t.Fatalf("Decode() error: %v", err)
	}

	if got := msg.Headers[":event-type"].String(); got != "contentBlockDelta" {
		t.Errorf(":event-type = %q, want %q", got, "contentBlockDelta")
	}
	if got := msg.Headers[":content-type"].String(); got != "application/json" {
		t.Errorf(":content-type = %q, want %q", got, "application/json")
	}
	if got := msg.Headers[":message-type"].String(); got != "event" {
		t.Errorf(":message-type = %q, want %q", got, "event")
	}
	if !bytes.Equal(msg.Payload, payload) {
		t.Errorf("payload = %q, want %q", msg.Payload, payload)
	}
}

func TestDecodeMultipleMessages(t *testing.T) {
	var buf bytes.Buffer

	msg1 := buildMessage(map[string]string{":event-type": "messageStart"}, []byte(`{"role":"assistant"}`))
	msg2 := buildMessage(map[string]string{":event-type": "contentBlockDelta"}, []byte(`{"delta":{"text":"hi"}}`))
	msg3 := buildMessage(map[string]string{":event-type": "messageStop"}, []byte(`{"stopReason":"end_turn"}`))

	buf.Write(msg1)
	buf.Write(msg2)
	buf.Write(msg3)

	decoder := NewDecoder(&buf)

	eventTypes := []string{"messageStart", "contentBlockDelta", "messageStop"}
	for i, expected := range eventTypes {
		msg, err := decoder.Decode()
		if err != nil {
			t.Fatalf("Decode() message %d error: %v", i, err)
		}
		if got := msg.Headers[":event-type"].String(); got != expected {
			t.Errorf("message %d :event-type = %q, want %q", i, got, expected)
		}
	}

	// Should get EOF on next read
	_, err := decoder.Decode()
	if err != io.EOF {
		t.Errorf("expected io.EOF, got %v", err)
	}
}

func TestDecodeEmptyPayload(t *testing.T) {
	data := buildMessage(map[string]string{":event-type": "ping"}, nil)
	decoder := NewDecoder(bytes.NewReader(data))

	msg, err := decoder.Decode()
	if err != nil {
		t.Fatalf("Decode() error: %v", err)
	}

	if len(msg.Payload) != 0 {
		t.Errorf("expected empty payload, got %d bytes", len(msg.Payload))
	}
}

func TestDecodeInvalidPreludeCRC(t *testing.T) {
	data := buildMessage(map[string]string{":event-type": "test"}, []byte("hello"))
	// Corrupt the prelude CRC (byte 8-11)
	data[8] ^= 0xFF

	decoder := NewDecoder(bytes.NewReader(data))
	_, err := decoder.Decode()
	if err == nil {
		t.Fatal("expected CRC error, got nil")
	}
}

func TestDecodeInvalidMessageCRC(t *testing.T) {
	data := buildMessage(map[string]string{":event-type": "test"}, []byte("hello"))
	// Corrupt the last byte (part of message CRC)
	data[len(data)-1] ^= 0xFF

	decoder := NewDecoder(bytes.NewReader(data))
	_, err := decoder.Decode()
	if err == nil {
		t.Fatal("expected CRC error, got nil")
	}
}

func TestDecodeLargePayload(t *testing.T) {
	payload := bytes.Repeat([]byte("A"), 65536)
	data := buildMessage(map[string]string{":event-type": "data"}, payload)

	decoder := NewDecoder(bytes.NewReader(data))
	msg, err := decoder.Decode()
	if err != nil {
		t.Fatalf("Decode() error: %v", err)
	}
	if len(msg.Payload) != 65536 {
		t.Errorf("payload length = %d, want 65536", len(msg.Payload))
	}
}
