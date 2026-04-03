package eventstream

import (
	"encoding/binary"
	"fmt"
	"hash/crc32"
	"io"
)

var crc32Table = crc32.MakeTable(crc32.IEEE)

// Message represents a decoded AWS Event Stream message.
type Message struct {
	Headers map[string]HeaderValue
	Payload []byte
}

// HeaderValue holds a typed header value from an Event Stream message.
type HeaderValue struct {
	Type  uint8
	Value interface{}
}

// String returns the string value or empty string.
func (h HeaderValue) String() string {
	if s, ok := h.Value.(string); ok {
		return s
	}
	return ""
}

// Header value type constants.
const (
	headerTypeBoolTrue  = 0
	headerTypeBoolFalse = 1
	headerTypeByte      = 2
	headerTypeShort     = 3
	headerTypeInt       = 4
	headerTypeLong      = 5
	headerTypeBytes     = 6
	headerTypeString    = 7
	headerTypeTimestamp = 8
	headerTypeUUID      = 9
)

// Decoder reads AWS Event Stream messages from an io.Reader.
type Decoder struct {
	r io.Reader
}

// NewDecoder creates a new Event Stream decoder.
func NewDecoder(r io.Reader) *Decoder {
	return &Decoder{r: r}
}

// Decode reads one message from the stream.
// Returns io.EOF when no more messages are available.
func (d *Decoder) Decode() (Message, error) {
	// 1. Read 12-byte prelude: total_len(4) + headers_len(4) + prelude_crc(4)
	prelude := make([]byte, 12)
	if _, err := io.ReadFull(d.r, prelude); err != nil {
		return Message{}, err
	}

	totalLength := binary.BigEndian.Uint32(prelude[0:4])
	headersLength := binary.BigEndian.Uint32(prelude[4:8])
	preludeCRC := binary.BigEndian.Uint32(prelude[8:12])

	// 2. Verify prelude CRC (covers first 8 bytes)
	computed := crc32.Checksum(prelude[0:8], crc32Table)
	if computed != preludeCRC {
		return Message{}, fmt.Errorf("eventstream: prelude CRC mismatch: got %08x, want %08x", computed, preludeCRC)
	}

	// Sanity check lengths
	if totalLength < 16 {
		return Message{}, fmt.Errorf("eventstream: total length %d too small", totalLength)
	}

	// 3. Read remaining bytes (total - 12 bytes prelude already read)
	remaining := make([]byte, totalLength-12)
	if _, err := io.ReadFull(d.r, remaining); err != nil {
		return Message{}, fmt.Errorf("eventstream: read remaining: %w", err)
	}

	// 4. Verify message CRC (covers prelude + headers + payload, everything except last 4 bytes)
	messageCRC := binary.BigEndian.Uint32(remaining[len(remaining)-4:])
	fullMessage := make([]byte, 0, totalLength-4)
	fullMessage = append(fullMessage, prelude...)
	fullMessage = append(fullMessage, remaining[:len(remaining)-4]...)
	computed = crc32.Checksum(fullMessage, crc32Table)
	if computed != messageCRC {
		return Message{}, fmt.Errorf("eventstream: message CRC mismatch: got %08x, want %08x", computed, messageCRC)
	}

	// 5. Parse headers
	headerBytes := remaining[:headersLength]
	headers, err := parseHeaders(headerBytes)
	if err != nil {
		return Message{}, fmt.Errorf("eventstream: parse headers: %w", err)
	}

	// 6. Extract payload (between headers and message CRC)
	payload := remaining[headersLength : len(remaining)-4]

	return Message{Headers: headers, Payload: payload}, nil
}

func parseHeaders(data []byte) (map[string]HeaderValue, error) {
	headers := make(map[string]HeaderValue)
	offset := 0

	for offset < len(data) {
		if offset >= len(data) {
			break
		}

		// Name length (1 byte)
		nameLen := int(data[offset])
		offset++

		if offset+nameLen > len(data) {
			return nil, fmt.Errorf("header name overflows: need %d bytes at offset %d", nameLen, offset)
		}
		name := string(data[offset : offset+nameLen])
		offset += nameLen

		if offset >= len(data) {
			return nil, fmt.Errorf("unexpected end of headers after name %q", name)
		}

		// Value type (1 byte)
		valueType := data[offset]
		offset++

		var hv HeaderValue
		hv.Type = valueType

		switch valueType {
		case headerTypeBoolTrue:
			hv.Value = true
		case headerTypeBoolFalse:
			hv.Value = false
		case headerTypeByte:
			if offset >= len(data) {
				return nil, fmt.Errorf("unexpected end reading byte header %q", name)
			}
			hv.Value = data[offset]
			offset++
		case headerTypeShort:
			if offset+2 > len(data) {
				return nil, fmt.Errorf("unexpected end reading short header %q", name)
			}
			hv.Value = int16(binary.BigEndian.Uint16(data[offset : offset+2]))
			offset += 2
		case headerTypeInt:
			if offset+4 > len(data) {
				return nil, fmt.Errorf("unexpected end reading int header %q", name)
			}
			hv.Value = int32(binary.BigEndian.Uint32(data[offset : offset+4]))
			offset += 4
		case headerTypeLong:
			if offset+8 > len(data) {
				return nil, fmt.Errorf("unexpected end reading long header %q", name)
			}
			hv.Value = int64(binary.BigEndian.Uint64(data[offset : offset+8]))
			offset += 8
		case headerTypeBytes:
			if offset+2 > len(data) {
				return nil, fmt.Errorf("unexpected end reading bytes header length %q", name)
			}
			bytesLen := int(binary.BigEndian.Uint16(data[offset : offset+2]))
			offset += 2
			if offset+bytesLen > len(data) {
				return nil, fmt.Errorf("bytes header %q overflows", name)
			}
			val := make([]byte, bytesLen)
			copy(val, data[offset:offset+bytesLen])
			hv.Value = val
			offset += bytesLen
		case headerTypeString:
			if offset+2 > len(data) {
				return nil, fmt.Errorf("unexpected end reading string header length %q", name)
			}
			strLen := int(binary.BigEndian.Uint16(data[offset : offset+2]))
			offset += 2
			if offset+strLen > len(data) {
				return nil, fmt.Errorf("string header %q overflows", name)
			}
			hv.Value = string(data[offset : offset+strLen])
			offset += strLen
		case headerTypeTimestamp:
			if offset+8 > len(data) {
				return nil, fmt.Errorf("unexpected end reading timestamp header %q", name)
			}
			hv.Value = int64(binary.BigEndian.Uint64(data[offset : offset+8]))
			offset += 8
		case headerTypeUUID:
			if offset+16 > len(data) {
				return nil, fmt.Errorf("unexpected end reading uuid header %q", name)
			}
			val := make([]byte, 16)
			copy(val, data[offset:offset+16])
			hv.Value = val
			offset += 16
		default:
			return nil, fmt.Errorf("unsupported header value type: %d for header %q", valueType, name)
		}

		headers[name] = hv
	}

	return headers, nil
}
