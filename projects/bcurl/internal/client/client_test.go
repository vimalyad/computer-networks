package client

import (
	"bytes"
	"context"
	"encoding/binary"
	"encoding/hex"
	"fmt"
	"io"
	"net"
	"strings"
	"testing"
	"time"
)

// The scripted peers use literal wire bytes, not the production protocol encoder.
const goldenRequestHex = "0000003e0101010001000b2f696e6465782e68746d6c0004" +
	"01000e6c6f63616c686f73743a39303030020007626375726c2f310300032a2f2a04000a6b6565702d616c697665"

func fromHex(value string) []byte {
	data, err := hex.DecodeString(value)
	if err != nil {
		panic(err)
	}
	return data
}

func rawFrame(kind, flags byte, payload []byte) []byte {
	wire := binary.BigEndian.AppendUint32(nil, uint32(len(payload)))
	wire = append(wire, kind, flags, 1, 0)
	return append(wire, payload...)
}

func responseHeaders(status int, length string, end bool) []byte {
	payload := binary.BigEndian.AppendUint16(nil, uint16(status))
	payload = append(payload, 0, 2, 5, 0, 10)
	payload = append(payload, "text/plain"...)
	payload = append(payload, 6)
	payload = binary.BigEndian.AppendUint16(payload, uint16(len(length)))
	payload = append(payload, length...)
	var flags byte
	if end {
		flags = 1
	}
	return rawFrame(2, flags, payload)
}

func fullResponse(status int, body []byte) []byte {
	wire := responseHeaders(status, fmt.Sprint(len(body)), len(body) == 0)
	if len(body) > 0 {
		wire = append(wire, rawFrame(3, 1, body)...)
	}
	return wire
}

func readRawRequest(conn net.Conn) ([]byte, error) {
	var header [8]byte
	if _, err := io.ReadFull(conn, header[:]); err != nil {
		return nil, err
	}
	length := binary.BigEndian.Uint32(header[:4])
	if length > 1<<20 {
		return nil, fmt.Errorf("request too large")
	}
	payload := make([]byte, length)
	if _, err := io.ReadFull(conn, payload); err != nil {
		return nil, err
	}
	return append(header[:], payload...), nil
}

func TestResponseExchanges(t *testing.T) {
	body := []byte("hello\n")
	coalesced := append(responseHeaders(200, "6", false), rawFrame(3, 0, []byte("hel"))...)
	coalesced = append(coalesced, rawFrame(3, 1, []byte("lo\n"))...)
	unknown := rawFrame(127, 255, []byte("future"))
	unknown = append(unknown, responseHeaders(200, "6", false)...)
	unknown = append(unknown, rawFrame(128, 1, nil)...)
	unknown = append(unknown, rawFrame(3, 1, body)...)
	duplicate := append(responseHeaders(200, "6", false), fullResponse(200, body)...)
	truncated := fullResponse(200, body)
	truncated = truncated[:len(truncated)-1]
	badVersion := fullResponse(200, body)
	badVersion[6] = 2
	badReserved := fullResponse(200, body)
	badReserved[7] = 1
	badFlags := fullResponse(200, body)
	badFlags[5] = 128
	partialBody := append(responseHeaders(200, "16", false), rawFrame(3, 0, body)...)
	cases := []struct {
		name      string
		wire      []byte
		wantBody  []byte
		wantCode  int
		fragment  bool
		closePeer bool
	}{
		{"fragmented-keep-open", fullResponse(200, body), body, ExitOK, true, false},
		{"coalesced-multiple-data", coalesced, body, ExitOK, false, false},
		{"binary", fullResponse(200, []byte{0, 255, 0, 128, 10}), []byte{0, 255, 0, 128, 10}, ExitOK, false, false},
		{"empty", fullResponse(200, nil), nil, ExitOK, false, false},
		{"unknown-types-and-flags", unknown, body, ExitOK, true, false},
		{"400", fullResponse(400, body), body, ExitHTTP, false, false},
		{"404", fullResponse(404, body), body, ExitHTTP, false, false},
		{"500", fullResponse(500, body), body, ExitHTTP, false, false},
		{"503-empty", fullResponse(503, nil), nil, ExitHTTP, false, false},
		{"302-without-redirect", fullResponse(302, body), body, ExitOK, false, false},
		{"headers-end-too-early", responseHeaders(200, "6", true), nil, ExitFailure, false, false},
		{"empty-without-end", responseHeaders(200, "0", false), nil, ExitFailure, false, false},
		{"data-before-headers", rawFrame(3, 1, body), nil, ExitFailure, false, false},
		{"empty-data", append(responseHeaders(200, "6", false), rawFrame(3, 0, nil)...), nil, ExitFailure, false, false},
		{"data-too-long", append(responseHeaders(200, "5", false), rawFrame(3, 1, body)...), nil, ExitFailure, false, false},
		{"data-end-too-early", append(responseHeaders(200, "7", false), rawFrame(3, 1, body)...), nil, ExitFailure, false, false},
		{"data-missing-end", append(responseHeaders(200, "6", false), rawFrame(3, 0, body)...), nil, ExitFailure, false, false},
		{"duplicate-headers", duplicate, nil, ExitFailure, false, false},
		{"wrong-direction", rawFrame(1, 1, nil), nil, ExitFailure, false, false},
		{"truncated-payload", truncated, nil, ExitFailure, false, true},
		{"truncated-header", []byte{0, 0, 0}, nil, ExitFailure, false, true},
		{"missing-final-data", partialBody, body, ExitFailure, false, true},
		{"invalid-version", badVersion, nil, ExitFailure, false, false},
		{"reserved-byte", badReserved, nil, ExitFailure, false, false},
		{"unsupported-known-flags", badFlags, nil, ExitFailure, false, false},
		{"oversized-frame", fromHex("0010000103000100"), nil, ExitFailure, false, false},
		{"no-response-timeout", nil, nil, ExitFailure, false, false},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			clientConn, peerConn := net.Pipe()
			defer peerConn.Close()
			requestResult := make(chan []byte, 1)
			peerDone := make(chan struct{})
			go func() {
				defer close(peerDone)
				defer peerConn.Close()
				_ = peerConn.SetDeadline(time.Now().Add(2 * time.Second))
				request, _ := readRawRequest(peerConn)
				requestResult <- request
				if tc.fragment {
					for _, value := range tc.wire {
						if _, err := peerConn.Write([]byte{value}); err != nil {
							return
						}
					}
				} else if len(tc.wire) > 0 {
					if _, err := peerConn.Write(tc.wire); err != nil {
						return
					}
				}
				if tc.closePeer {
					return
				}
				// Keep the peer open: only the client completing/closing can end this read.
				_, _ = peerConn.Read(make([]byte, 1))
			}()
			calls := 0
			dial := func(context.Context, target) (net.Conn, error) {
				calls++
				return clientConn, nil
			}
			var stdout, stderr bytes.Buffer
			code := run([]string{"-v", "-timeout", "250ms", "localhost:9000/index.html"}, &stdout, &stderr, dial)
			if code != tc.wantCode || !bytes.Equal(stdout.Bytes(), tc.wantBody) {
				t.Fatalf("code=%d body=%x; want code=%d body=%x; stderr:\n%s", code, stdout.Bytes(), tc.wantCode, tc.wantBody, stderr.String())
			}
			if calls != 1 {
				t.Fatalf("opened %d connections", calls)
			}
			if actual := <-requestResult; !bytes.Equal(actual, fromHex(goldenRequestHex)) {
				t.Fatalf("CLI request differs from spec: %x", actual)
			}
			if !strings.Contains(stderr.String(), "> REQUEST") {
				t.Fatal("missing request hex dump")
			}
			if tc.name == "unknown-types-and-flags" && !strings.Contains(stderr.String(), "< UNKNOWN(0x7f)") {
				t.Fatal("unknown frame was not dumped")
			}
			<-peerDone
		})
	}
}

func TestUsageAndConnectionFailureNeverRetry(t *testing.T) {
	for _, args := range [][]string{
		nil, {"a", "b"}, {"localhost/index.html"}, {"localhost:0/x"},
		{"localhost:65536/x"}, {"localhost:09000/x"}, {":9000/x"},
		{"http://localhost:9000/x"}, {"localhost:9000/x?query"},
		{"localhost:9000/x#fragment"}, {"-timeout", "0", "localhost:9000/x"},
		{"-unknown", "localhost:9000/x"},
	} {
		calls := 0
		dial := func(context.Context, target) (net.Conn, error) {
			calls++
			return nil, fmt.Errorf("should not dial")
		}
		var stdout, stderr bytes.Buffer
		if code := run(args, &stdout, &stderr, dial); code != ExitUsage || calls != 0 {
			t.Errorf("args=%q code=%d calls=%d", args, code, calls)
		}
	}
	calls := 0
	dial := func(context.Context, target) (net.Conn, error) {
		calls++
		return nil, fmt.Errorf("connection refused")
	}
	var stdout, stderr bytes.Buffer
	if code := run([]string{"localhost:9000/x"}, &stdout, &stderr, dial); code != ExitFailure || calls != 1 {
		t.Fatalf("connection error code=%d calls=%d", code, calls)
	}
	if code := run([]string{"-h"}, &stdout, &stderr, dial); code != ExitOK || calls != 1 {
		t.Fatal("help attempted a connection")
	}
}

func TestIPv6Target(t *testing.T) {
	destination, err := parseTarget("[::1]:9000/index.html")
	if err != nil || destination.host != "::1" || destination.path != "/index.html" {
		t.Fatalf("IPv6 target = %#v, %v", destination, err)
	}
}

func TestRealTCPExchange(t *testing.T) {
	listener, err := net.Listen("tcp4", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer listener.Close()
	_, port, _ := net.SplitHostPort(listener.Addr().String())
	authority := "localhost:" + port
	result := make(chan []byte, 1)
	go func() {
		conn, err := listener.Accept()
		if err != nil {
			result <- nil
			return
		}
		defer conn.Close()
		_ = conn.SetDeadline(time.Now().Add(2 * time.Second))
		request, _ := readRawRequest(conn)
		_, _ = conn.Write(fullResponse(200, []byte("hello\n")))
		_, _ = conn.Read(make([]byte, 1))
		result <- request
	}()
	var stdout, stderr bytes.Buffer
	if code := Run([]string{"-timeout", "1s", authority + "/index.html"}, &stdout, &stderr); code != ExitOK || stdout.String() != "hello\n" || stderr.Len() != 0 {
		t.Fatalf("real TCP code=%d body=%q stderr=%q", code, stdout.String(), stderr.String())
	}
	golden := fromHex(goldenRequestHex)
	want := append([]byte(nil), golden[:25]...)
	want = binary.BigEndian.AppendUint16(want, uint16(len(authority)))
	want = append(want, authority...)
	want = append(want, golden[41:]...)
	binary.BigEndian.PutUint32(want[:4], uint32(len(want)-8))
	if actual := <-result; !bytes.Equal(actual, want) {
		t.Fatalf("real TCP request differs from expected: %x", actual)
	}
}
