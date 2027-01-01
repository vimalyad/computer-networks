package protocol

import (
	"bytes"
	"encoding/hex"
	"errors"
	"io"
	"os"
	"reflect"
	"strings"
	"testing"
)

// These literal fixtures describe the specification, independently of the encoder.
const requestHex = "0000003e01010100" +
	"01000b2f696e6465782e68746d6c0004" +
	"01000e6c6f63616c686f73743a39303030" +
	"020007626375726c2f31" +
	"0300032a2f2a" +
	"04000a6b6565702d616c697665"

const responseHex = "000000150200010000c8000205000a746578742f706c61696e06000136"

func TestPublishedWireExamples(t *testing.T) {
	for _, example := range []struct{ name, hex string }{
		{"request", requestHex},
		{"response", responseHex + "000000060301010068656c6c6f0a"},
	} {
		actual, err := os.ReadFile("../../docs/examples/" + example.name + ".bin")
		if err != nil {
			t.Fatal(err)
		}
		if !bytes.Equal(actual, unhex(t, example.hex)) {
			t.Fatalf("published %s differs from the specification-derived fixture", example.name)
		}
	}
}

func unhex(t testing.TB, value string) []byte {
	t.Helper()
	decoded, err := hex.DecodeString(value)
	if err != nil {
		t.Fatal(err)
	}
	return decoded
}

func TestRequestGolden(t *testing.T) {
	request := Request{Path: "/index.html", Headers: []Header{
		{"host", "localhost:9000"}, {"user-agent", "bcurl/1"},
		{"accept", "*/*"}, {"connection", "keep-alive"},
	}}
	payload, err := EncodeRequest(request)
	if err != nil {
		t.Fatal(err)
	}
	wire, err := (Frame{TypeRequest, FlagEnd, payload}).MarshalBinary()
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(wire, unhex(t, requestHex)) {
		t.Fatalf("request bytes differ from spec:\n%s", hex.Dump(wire))
	}
	frame, err := ReadFrame(bytes.NewReader(unhex(t, requestHex)))
	if err != nil {
		t.Fatal(err)
	}
	decoded, err := DecodeRequest(frame.Payload)
	if err != nil || !reflect.DeepEqual(decoded, request) {
		t.Fatalf("decoded request = %#v, %v", decoded, err)
	}
}

func TestResponseGolden(t *testing.T) {
	response := Response{Status: 200, Headers: []Header{
		{"content-type", "text/plain"}, {"content-length", "6"},
	}}
	payload, err := EncodeResponse(response)
	if err != nil {
		t.Fatal(err)
	}
	wire, err := (Frame{TypeResponseHeaders, 0, payload}).MarshalBinary()
	if err != nil || !bytes.Equal(wire, unhex(t, responseHex)) {
		t.Fatalf("response bytes differ from spec: %x, %v", wire, err)
	}
	frame, err := ReadFrame(bytes.NewReader(unhex(t, responseHex)))
	if err != nil {
		t.Fatal(err)
	}
	decoded, err := DecodeResponse(frame.Payload)
	if err != nil || !reflect.DeepEqual(decoded, response) {
		t.Fatalf("decoded response = %#v, %v", decoded, err)
	}
}

func TestLiteralHeaderUTF8Golden(t *testing.T) {
	want := unhex(t, "0100012f0001000006782d6e6f74650005636166c3a9")
	request := Request{Path: "/", Headers: []Header{{"x-note", "café"}}}
	payload, err := EncodeRequest(request)
	if err != nil || !bytes.Equal(payload, want) {
		t.Fatalf("literal encoding = %x, %v", payload, err)
	}
	decoded, err := DecodeRequest(want)
	if err != nil || !reflect.DeepEqual(decoded, request) {
		t.Fatalf("literal decoding = %#v, %v", decoded, err)
	}
}

type chunkReader struct{ *bytes.Reader }

func (r chunkReader) Read(p []byte) (int, error) {
	if len(p) > 1 {
		p = p[:1]
	}
	return r.Reader.Read(p)
}

func TestFragmentedAndCoalescedFrames(t *testing.T) {
	wire := append(unhex(t, responseHex), unhex(t, "000000060301010068656c6c6f0a")...)
	for _, reader := range []io.Reader{bytes.NewReader(wire), chunkReader{bytes.NewReader(wire)}} {
		first, err := ReadFrame(reader)
		if err != nil || first.Type != TypeResponseHeaders {
			t.Fatalf("first frame = %#v, %v", first, err)
		}
		second, err := ReadFrame(reader)
		if err != nil || second.Type != TypeData || string(second.Payload) != "hello\n" {
			t.Fatalf("second frame = %#v, %v", second, err)
		}
	}
}

func TestFrameRejectsTruncationAndInvalidHeader(t *testing.T) {
	golden := unhex(t, requestHex)
	for length := 0; length < len(golden); length++ {
		if _, err := ReadFrame(bytes.NewReader(golden[:length])); err == nil {
			t.Fatalf("accepted truncated frame of %d bytes", length)
		}
	}
	for _, tc := range []struct {
		name   string
		offset int
		value  byte
	}{
		{"version", 6, 2}, {"reserved", 7, 1}, {"known-flags", 5, 0x80},
	} {
		t.Run(tc.name, func(t *testing.T) {
			wire := bytes.Clone(golden)
			wire[tc.offset] = tc.value
			if _, err := ReadFrame(bytes.NewReader(wire)); err == nil {
				t.Fatal("accepted invalid header")
			}
		})
	}
	// This advertises more than 1 MiB and contains no payload. Reject before allocating/reading.
	if _, err := ReadFrame(bytes.NewReader(unhex(t, "0010000103000100"))); err == nil {
		t.Fatal("accepted oversized payload")
	}
}

func TestUnknownFramePreservesUnknownFlags(t *testing.T) {
	frame, err := ReadFrame(bytes.NewReader(unhex(t, "000000067fff0100667574757265")))
	if err != nil || frame.KnownType() || frame.Flags != 255 || string(frame.Payload) != "future" {
		t.Fatalf("unknown frame = %#v, %v", frame, err)
	}
}

func TestMessagesRejectInvalidFields(t *testing.T) {
	for _, value := range []string{
		"0200012f0000",                 // Unsupported method.
		"010001780000",                 // Path is not absolute.
		"010001ff0000",                 // Invalid UTF-8.
		"0100012f000000",               // Trailing byte.
		"0100012f0041",                 // Too many headers.
		"0100012f00010b000178",         // Unknown header index.
		"0100012f00010000000000",       // Empty literal name.
		"0100012f000100000158000178",   // Uppercase literal name.
		"0100012f00010100010a",         // Control in value.
		"0100012f00020100016101000162", // Duplicate header.
	} {
		if _, err := DecodeRequest(unhex(t, value)); err == nil {
			t.Errorf("accepted invalid request %s", value)
		}
	}
	for _, value := range []string{
		"00c7000106000130",   // Status 199.
		"0258000106000130",   // Status 600.
		"00c80000",           // Missing content-length.
		"00c800010600023036", // Noncanonical 06.
		"00c800010600022b36", // Noncanonical +6.
	} {
		if _, err := DecodeResponse(unhex(t, value)); err == nil {
			t.Errorf("accepted invalid response %s", value)
		}
	}
	for _, value := range []string{"", "-1", " 1", "1 ", "18446744073709551616"} {
		if _, err := (Response{Headers: []Header{{"content-length", value}}}).ContentLength(); err == nil {
			t.Errorf("accepted invalid content-length %q", value)
		}
	}
	for _, path := range []string{"", "relative", "/a b", "/x?y", "/x#y", "/\x00", "/" + strings.Repeat("x", MaxPathBytes)} {
		if _, err := EncodeRequest(Request{Path: path}); err == nil {
			t.Errorf("accepted invalid path %q", path)
		}
	}
}

type shortWriter struct{ bytes.Buffer }

func (w *shortWriter) Write(p []byte) (int, error) {
	if len(p) > 2 {
		p = p[:2]
	}
	return w.Buffer.Write(p)
}

type stuckWriter struct{}

func (stuckWriter) Write([]byte) (int, error) { return 0, nil }

func TestWriteAllHandlesPartialWritesAndNoProgress(t *testing.T) {
	var writer shortWriter
	frame := Frame{TypeData, FlagEnd, []byte("hello\n")}
	if err := WriteFrame(&writer, frame); err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(writer.Bytes(), unhex(t, "000000060301010068656c6c6f0a")) {
		t.Fatal("partial writes lost bytes")
	}
	if err := WriteAll(stuckWriter{}, []byte("x")); !errors.Is(err, io.ErrNoProgress) {
		t.Fatalf("no-progress error = %v", err)
	}
}

func FuzzMessages(f *testing.F) {
	f.Add(unhex(f, requestHex)[FrameHeaderSize:])
	f.Add(unhex(f, responseHex)[FrameHeaderSize:])
	f.Add([]byte{0xff, 0xff, 0xff})
	f.Fuzz(func(t *testing.T, payload []byte) {
		if len(payload) > MaxFramePayload {
			return
		}
		_, _ = DecodeRequest(payload)
		_, _ = DecodeResponse(payload)
	})
}
