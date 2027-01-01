package protocol

import (
	"encoding/binary"
	"fmt"
	"strconv"
	"strings"
	"unicode/utf8"
)

const (
	MethodGET      byte = 1
	MaxPathBytes        = 4096
	MaxHeaders          = 64
	MaxHeaderName       = 255
	MaxHeaderValue      = 65535
)

// ID zero introduces a literal header name. The table is part of the wire spec.
var headerNames = [...]string{
	"", "host", "user-agent", "accept", "connection", "content-type",
	"content-length", "server", "date", "last-modified", "etag",
}

type Header struct {
	Name  string
	Value string
}

type Request struct {
	Path    string
	Headers []Header
}

type Response struct {
	Status  uint16
	Headers []Header
}

func ValidatePath(path string) error {
	if len(path) == 0 || len(path) > MaxPathBytes || path[0] != '/' || !utf8.ValidString(path) {
		return fmt.Errorf("path must start with '/' and contain 1..%d UTF-8 bytes", MaxPathBytes)
	}
	for _, r := range path {
		if r <= ' ' || r == 127 || r == '?' || r == '#' {
			return fmt.Errorf("path cannot contain whitespace, controls, a query, or a fragment")
		}
	}
	return nil
}

func validateName(name string) error {
	if len(name) == 0 || len(name) > MaxHeaderName || name[0] < 'a' || name[0] > 'z' {
		return fmt.Errorf("header name must be 1..%d lowercase ASCII bytes, beginning with a letter", MaxHeaderName)
	}
	for _, c := range []byte(name) {
		if !(c >= 'a' && c <= 'z' || c >= '0' && c <= '9' || c == '-') {
			return fmt.Errorf("invalid header name %q", name)
		}
	}
	return nil
}

func validateValue(value string) error {
	if len(value) > MaxHeaderValue || !utf8.ValidString(value) {
		return fmt.Errorf("header value must contain at most %d UTF-8 bytes", MaxHeaderValue)
	}
	for _, r := range value {
		if r < 32 || r == 127 {
			return fmt.Errorf("header value cannot contain ASCII control characters")
		}
	}
	return nil
}

func appendUint16(dst []byte, n int) []byte {
	return binary.BigEndian.AppendUint16(dst, uint16(n))
}

func appendString(dst []byte, value string) []byte {
	dst = appendUint16(dst, len(value))
	return append(dst, value...)
}

func appendHeaders(dst []byte, headers []Header) ([]byte, error) {
	if len(headers) > MaxHeaders {
		return nil, fmt.Errorf("too many headers: maximum is %d", MaxHeaders)
	}
	dst = appendUint16(dst, len(headers))
	seen := make(map[string]bool, len(headers))
	for _, h := range headers {
		if err := validateName(h.Name); err != nil {
			return nil, err
		}
		if err := validateValue(h.Value); err != nil {
			return nil, err
		}
		if seen[h.Name] {
			return nil, fmt.Errorf("duplicate header %q", h.Name)
		}
		seen[h.Name] = true
		var id byte
		for index, name := range headerNames {
			if name == h.Name {
				id = byte(index)
				break
			}
		}
		dst = append(dst, id)
		if id == 0 {
			dst = appendString(dst, h.Name)
		}
		dst = appendString(dst, h.Value)
	}
	if len(dst) > MaxFramePayload {
		return nil, fmt.Errorf("message exceeds maximum frame payload")
	}
	return dst, nil
}

func EncodeRequest(request Request) ([]byte, error) {
	if err := ValidatePath(request.Path); err != nil {
		return nil, err
	}
	payload := appendString([]byte{MethodGET}, request.Path)
	return appendHeaders(payload, request.Headers)
}

func EncodeResponse(response Response) ([]byte, error) {
	if response.Status < 200 || response.Status > 599 {
		return nil, fmt.Errorf("response status must be 200..599")
	}
	if _, err := response.ContentLength(); err != nil {
		return nil, err
	}
	return appendHeaders(appendUint16(nil, int(response.Status)), response.Headers)
}

type cursor struct {
	data []byte
	pos  int
}

func (c *cursor) take(n int) ([]byte, error) {
	if n > len(c.data)-c.pos {
		return nil, fmt.Errorf("truncated message at payload offset %d", c.pos)
	}
	value := c.data[c.pos : c.pos+n]
	c.pos += n
	return value, nil
}

func (c *cursor) byte() (byte, error) {
	value, err := c.take(1)
	if err != nil {
		return 0, err
	}
	return value[0], nil
}

func (c *cursor) uint16() (int, error) {
	value, err := c.take(2)
	if err != nil {
		return 0, err
	}
	return int(binary.BigEndian.Uint16(value)), nil
}

func (c *cursor) string(limit int) (string, error) {
	length, err := c.uint16()
	if err != nil {
		return "", err
	}
	if length > limit {
		return "", fmt.Errorf("string length %d exceeds %d bytes", length, limit)
	}
	value, err := c.take(length)
	if err != nil {
		return "", err
	}
	if !utf8.Valid(value) {
		return "", fmt.Errorf("invalid UTF-8 string")
	}
	return string(value), nil
}

func (c *cursor) headers() ([]Header, error) {
	count, err := c.uint16()
	if err != nil {
		return nil, err
	}
	if count > MaxHeaders {
		return nil, fmt.Errorf("header count %d exceeds %d", count, MaxHeaders)
	}
	headers := make([]Header, 0, count)
	seen := make(map[string]bool, count)
	for i := 0; i < count; i++ {
		id, err := c.byte()
		if err != nil {
			return nil, err
		}
		var name string
		if id == 0 {
			name, err = c.string(MaxHeaderName)
		} else if int(id) < len(headerNames) {
			name = headerNames[id]
		} else {
			err = fmt.Errorf("unknown indexed header ID %d; use literal ID zero", id)
		}
		if err != nil {
			return nil, err
		}
		if err := validateName(name); err != nil {
			return nil, err
		}
		value, err := c.string(MaxHeaderValue)
		if err != nil {
			return nil, err
		}
		if err := validateValue(value); err != nil {
			return nil, err
		}
		if seen[name] {
			return nil, fmt.Errorf("duplicate header %q", name)
		}
		seen[name] = true
		headers = append(headers, Header{Name: name, Value: value})
	}
	return headers, nil
}

func (c *cursor) done() error {
	if c.pos != len(c.data) {
		return fmt.Errorf("%d trailing payload bytes", len(c.data)-c.pos)
	}
	return nil
}

func DecodeRequest(payload []byte) (Request, error) {
	c := cursor{data: payload}
	method, err := c.byte()
	if err != nil {
		return Request{}, err
	}
	if method != MethodGET {
		return Request{}, fmt.Errorf("unsupported request method ID %d", method)
	}
	path, err := c.string(MaxPathBytes)
	if err != nil {
		return Request{}, err
	}
	if err := ValidatePath(path); err != nil {
		return Request{}, err
	}
	headers, err := c.headers()
	if err != nil {
		return Request{}, err
	}
	if err := c.done(); err != nil {
		return Request{}, err
	}
	return Request{Path: path, Headers: headers}, nil
}

func DecodeResponse(payload []byte) (Response, error) {
	c := cursor{data: payload}
	status, err := c.uint16()
	if err != nil {
		return Response{}, err
	}
	if status < 200 || status > 599 {
		return Response{}, fmt.Errorf("response status must be 200..599")
	}
	headers, err := c.headers()
	if err != nil {
		return Response{}, err
	}
	if err := c.done(); err != nil {
		return Response{}, err
	}
	response := Response{Status: uint16(status), Headers: headers}
	if _, err := response.ContentLength(); err != nil {
		return Response{}, err
	}
	return response, nil
}

func (r Response) ContentLength() (uint64, error) {
	var value string
	found := false
	for _, h := range r.Headers {
		if h.Name == "content-length" {
			if found {
				return 0, fmt.Errorf("duplicate content-length header")
			}
			value, found = h.Value, true
		}
	}
	if !found {
		return 0, fmt.Errorf("response requires a content-length header")
	}
	length, err := strconv.ParseUint(value, 10, 64)
	if err != nil || strings.TrimSpace(value) != value || strconv.FormatUint(length, 10) != value {
		return 0, fmt.Errorf("content-length must be a canonical unsigned decimal integer")
	}
	return length, nil
}
