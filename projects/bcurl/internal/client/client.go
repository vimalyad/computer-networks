package client

import (
	"context"
	"encoding/hex"
	"errors"
	"flag"
	"fmt"
	"io"
	"net"
	"strconv"
	"strings"
	"time"

	"github.com/vimalyad/computer-networks/projects/bcurl/internal/protocol"
)

const (
	ExitOK      = 0
	ExitFailure = 1
	ExitUsage   = 2
	ExitHTTP    = 22
)

type target struct {
	host      string
	port      string
	authority string
	path      string
}

type dialFunc func(context.Context, target) (net.Conn, error)

func parseTarget(input string) (target, error) {
	if strings.Contains(input, "://") {
		return target{}, fmt.Errorf("use host:port/path without a URL scheme")
	}
	authority, path, hasPath := strings.Cut(input, "/")
	if hasPath {
		path = "/" + path
	} else {
		path = "/"
	}
	host, port, err := net.SplitHostPort(authority)
	if err != nil || host == "" || strings.ContainsAny(host, "@ \t\r\n?#") {
		return target{}, fmt.Errorf("target must use host:port/path; bracket IPv6 addresses")
	}
	portNumber, err := strconv.Atoi(port)
	if err != nil || portNumber < 1 || portNumber > 65535 || strconv.Itoa(portNumber) != port {
		return target{}, fmt.Errorf("port must be a decimal integer from 1 to 65535")
	}
	if err := protocol.ValidatePath(path); err != nil {
		return target{}, err
	}
	return target{host: host, port: port, authority: authority, path: path}, nil
}

// dialOne resolves once, selects one address, and makes one TCP dial attempt.
// Using a numeric address prevents automatic IPv4/IPv6 fallback connections.
func dialOne(ctx context.Context, destination target) (net.Conn, error) {
	addresses, err := net.DefaultResolver.LookupIPAddr(ctx, destination.host)
	if err != nil {
		return nil, fmt.Errorf("resolve host: %w", err)
	}
	if len(addresses) == 0 {
		return nil, fmt.Errorf("host resolved to no addresses")
	}
	selected := addresses[0]
	for _, address := range addresses {
		if address.IP.To4() != nil {
			selected = address
			break
		}
	}
	network := "tcp6"
	if selected.IP.To4() != nil {
		network = "tcp4"
	}
	dialer := net.Dialer{}
	return dialer.DialContext(ctx, network, net.JoinHostPort(selected.String(), destination.port))
}

// Run executes a single request. File bytes go to stdout; diagnostics go to stderr.
func Run(args []string, stdout, stderr io.Writer) int {
	return run(args, stdout, stderr, dialOne)
}

func run(args []string, stdout, stderr io.Writer, dial dialFunc) int {
	flags := flag.NewFlagSet("bcurl", flag.ContinueOnError)
	flags.SetOutput(stderr)
	verbose := flags.Bool("v", false, "dump every sent and received binary frame to stderr")
	timeout := flags.Duration("timeout", 10*time.Second, "timeout for connecting and each frame read/write")
	flags.Usage = func() {
		fmt.Fprintln(stderr, "Usage: bcurl [-v] [-timeout 10s] host:port/path")
		flags.PrintDefaults()
	}
	if err := flags.Parse(args); err != nil {
		if errors.Is(err, flag.ErrHelp) {
			return ExitOK
		}
		return ExitUsage
	}
	if flags.NArg() != 1 || *timeout <= 0 {
		flags.Usage()
		fmt.Fprintln(stderr, "bcurl: supply one target and a positive timeout")
		return ExitUsage
	}
	destination, err := parseTarget(flags.Arg(0))
	if err != nil {
		fmt.Fprintf(stderr, "bcurl: %v\n", err)
		return ExitUsage
	}
	payload, err := protocol.EncodeRequest(protocol.Request{
		Path: destination.path,
		Headers: []protocol.Header{
			{Name: "host", Value: destination.authority},
			{Name: "user-agent", Value: "bcurl/1"},
			{Name: "accept", Value: "*/*"},
			{Name: "connection", Value: "keep-alive"},
		},
	})
	if err != nil {
		fmt.Fprintf(stderr, "bcurl: encode request: %v\n", err)
		return ExitUsage
	}
	ctx, cancel := context.WithTimeout(context.Background(), *timeout)
	conn, err := dial(ctx, destination)
	cancel()
	if err != nil {
		fmt.Fprintf(stderr, "bcurl: connect: %v\n", err)
		return ExitFailure
	}
	defer conn.Close()
	request := protocol.Frame{Type: protocol.TypeRequest, Flags: protocol.FlagEnd, Payload: payload}
	err = conn.SetWriteDeadline(time.Now().Add(*timeout))
	if err == nil {
		err = protocol.WriteFrame(conn, request)
	}
	if err == nil && *verbose {
		err = dumpFrame(stderr, ">", request)
	}
	if err != nil {
		fmt.Fprintf(stderr, "bcurl: send request: %v\n", err)
		return ExitFailure
	}
	status, err := receiveResponse(conn, stdout, stderr, *verbose, *timeout)
	if err != nil {
		fmt.Fprintf(stderr, "bcurl: receive response: %v\n", err)
		return ExitFailure
	}
	if status >= 400 {
		fmt.Fprintf(stderr, "bcurl: server returned status %d\n", status)
		return ExitHTTP
	}
	return ExitOK
}

func dumpFrame(w io.Writer, direction string, frame protocol.Frame) error {
	wire, err := frame.MarshalBinary()
	if err != nil {
		return err
	}
	_, err = fmt.Fprintf(w, "%s %s payload=%d flags=0x%02x\n%s", direction, frame.Name(), len(frame.Payload), frame.Flags, hex.Dump(wire))
	return err
}

func receiveResponse(conn net.Conn, stdout, stderr io.Writer, verbose bool, timeout time.Duration) (uint16, error) {
	var status uint16
	var remaining uint64
	seenHeaders := false
	for {
		if err := conn.SetReadDeadline(time.Now().Add(timeout)); err != nil {
			return 0, err
		}
		frame, err := protocol.ReadFrame(conn)
		if err != nil {
			return 0, err
		}
		if verbose {
			if err := dumpFrame(stderr, "<", frame); err != nil {
				return 0, err
			}
		}
		if !frame.KnownType() {
			continue
		}
		switch frame.Type {
		case protocol.TypeResponseHeaders:
			if seenHeaders {
				return 0, fmt.Errorf("duplicate RESPONSE_HEADERS frame")
			}
			response, err := protocol.DecodeResponse(frame.Payload)
			if err != nil {
				return 0, err
			}
			status = response.Status
			remaining, err = response.ContentLength()
			if err != nil {
				return 0, err
			}
			seenHeaders = true
			end := frame.Flags&protocol.FlagEnd != 0
			if end != (remaining == 0) {
				return 0, fmt.Errorf("RESPONSE_HEADERS END flag must be set exactly when content-length is zero")
			}
			if end {
				return status, nil
			}
		case protocol.TypeData:
			if !seenHeaders {
				return 0, fmt.Errorf("DATA arrived before RESPONSE_HEADERS")
			}
			length := uint64(len(frame.Payload))
			if length == 0 || length > remaining {
				return 0, fmt.Errorf("DATA length %d is invalid for %d remaining body bytes", length, remaining)
			}
			end := frame.Flags&protocol.FlagEnd != 0
			if end != (length == remaining) {
				return 0, fmt.Errorf("DATA END flag does not match content-length")
			}
			if err := protocol.WriteAll(stdout, frame.Payload); err != nil {
				return 0, fmt.Errorf("write body: %w", err)
			}
			remaining -= length
			if end {
				return status, nil
			}
		default:
			return 0, fmt.Errorf("server sent a REQUEST frame")
		}
	}
}
