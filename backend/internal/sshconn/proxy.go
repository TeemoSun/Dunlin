package sshconn

import (
	"bufio"
	"context"
	"encoding/base64"
	"errors"
	"fmt"
	"io"
	"net"
	"net/netip"
	"strconv"
	"strings"
	"time"
)

// bufferedConn preserves bytes already read into a bufio.Reader (the HTTP
// CONNECT response headers) while delegating everything else to the
// underlying connection.
type bufferedConn struct {
	net.Conn
	r *bufio.Reader
}

func (c *bufferedConn) Read(p []byte) (int, error) { return c.r.Read(p) }

func dialTCP(ctx context.Context, addr string) (net.Conn, error) {
	var d net.Dialer
	return d.DialContext(ctx, "tcp", addr)
}

// dialTransport opens a TCP connection to the target, either directly or
// through the configured SOCKS5 / HTTP CONNECT proxy.
func dialTransport(ctx context.Context, target Target) (net.Conn, error) {
	dest := net.JoinHostPort(target.Address, strconv.Itoa(target.Port))
	switch target.Proxy.Type {
	case "", "none":
		conn, err := dialTCP(ctx, dest)
		if err != nil {
			return nil, fmt.Errorf("connect to %s: %w", dest, err)
		}
		return conn, nil
	case "socks5", "http":
		proxyAddr := net.JoinHostPort(target.Proxy.Host, strconv.Itoa(target.Proxy.Port))
		conn, err := dialTCP(ctx, proxyAddr)
		if err != nil {
			return nil, fmt.Errorf("connect to %s proxy %s: %w", target.Proxy.Type, proxyAddr, err)
		}
		if deadline, ok := ctx.Deadline(); ok {
			_ = conn.SetDeadline(deadline)
		}
		var out net.Conn
		switch target.Proxy.Type {
		case "socks5":
			err = socks5Handshake(conn, target.Address, target.Port, target.Proxy.Username, target.Proxy.Password)
			out = conn
		case "http":
			out, err = httpConnectHandshake(conn, dest, target.Proxy.Username, target.Proxy.Password)
		}
		if err != nil {
			_ = conn.Close()
			return nil, fmt.Errorf("%s proxy %s: %w", target.Proxy.Type, proxyAddr, err)
		}
		_ = out.SetDeadline(time.Time{})
		return out, nil
	default:
		return nil, fmt.Errorf("unsupported proxy type %q", target.Proxy.Type)
	}
}

// socks5Handshake performs an RFC 1928 CONNECT (with optional RFC 1929
// username/password authentication) over conn.
func socks5Handshake(conn net.Conn, host string, port int, username, password string) error {
	methods := []byte{0x00}
	if username != "" || password != "" {
		methods = []byte{0x00, 0x02}
	}
	greeting := append([]byte{0x05, byte(len(methods))}, methods...)
	if _, err := conn.Write(greeting); err != nil {
		return fmt.Errorf("send SOCKS5 greeting: %w", err)
	}
	var resp [2]byte
	if _, err := io.ReadFull(conn, resp[:]); err != nil {
		return fmt.Errorf("read SOCKS5 greeting: %w", err)
	}
	if resp[0] != 0x05 {
		return fmt.Errorf("unexpected SOCKS version 0x%02x in greeting", resp[0])
	}
	switch resp[1] {
	case 0x00:
		// No authentication required.
	case 0x02:
		if username == "" && password == "" {
			return errors.New("proxy requires username/password authentication")
		}
		if len(username) > 255 || len(password) > 255 {
			return errors.New("proxy credentials are too long for SOCKS5")
		}
		auth := make([]byte, 0, 3+len(username)+len(password))
		auth = append(auth, 0x01, byte(len(username)))
		auth = append(auth, username...)
		auth = append(auth, byte(len(password)))
		auth = append(auth, password...)
		if _, err := conn.Write(auth); err != nil {
			return fmt.Errorf("send SOCKS5 authentication: %w", err)
		}
		var authResp [2]byte
		if _, err := io.ReadFull(conn, authResp[:]); err != nil {
			return fmt.Errorf("read SOCKS5 authentication: %w", err)
		}
		if authResp[0] != 0x01 || authResp[1] != 0x00 {
			return errors.New("SOCKS5 proxy authentication failed")
		}
	default:
		return fmt.Errorf("SOCKS5 proxy offered no acceptable authentication method (0x%02x)", resp[1])
	}

	req := []byte{0x05, 0x01, 0x00}
	if addr, err := netip.ParseAddr(host); err == nil {
		addr = addr.Unmap()
		if addr.Is4() {
			b := addr.As4()
			req = append(req, 0x01)
			req = append(req, b[:]...)
		} else {
			b := addr.As16()
			req = append(req, 0x04)
			req = append(req, b[:]...)
		}
	} else {
		if host == "" || len(host) > 255 {
			return errors.New("invalid target host for SOCKS5")
		}
		req = append(req, 0x03, byte(len(host)))
		req = append(req, host...)
	}
	req = append(req, byte(port>>8), byte(port))
	if _, err := conn.Write(req); err != nil {
		return fmt.Errorf("send SOCKS5 connect request: %w", err)
	}

	var head [4]byte
	if _, err := io.ReadFull(conn, head[:]); err != nil {
		return fmt.Errorf("read SOCKS5 connect reply: %w", err)
	}
	if head[0] != 0x05 {
		return fmt.Errorf("unexpected SOCKS version 0x%02x in reply", head[0])
	}
	if head[1] != 0x00 {
		return fmt.Errorf("SOCKS5 proxy rejected the connection: %s", socks5ReplyText(head[1]))
	}
	// Consume the bound address so the stream is positioned at tunnel data.
	switch head[3] {
	case 0x01:
		var skip [4 + 2]byte
		if _, err := io.ReadFull(conn, skip[:]); err != nil {
			return fmt.Errorf("read SOCKS5 bound address: %w", err)
		}
	case 0x04:
		var skip [16 + 2]byte
		if _, err := io.ReadFull(conn, skip[:]); err != nil {
			return fmt.Errorf("read SOCKS5 bound address: %w", err)
		}
	case 0x03:
		var length [1]byte
		if _, err := io.ReadFull(conn, length[:]); err != nil {
			return fmt.Errorf("read SOCKS5 bound address: %w", err)
		}
		if _, err := io.CopyN(io.Discard, conn, int64(length[0])+2); err != nil {
			return fmt.Errorf("read SOCKS5 bound address: %w", err)
		}
	default:
		return fmt.Errorf("unsupported SOCKS5 address type 0x%02x", head[3])
	}
	return nil
}

func socks5ReplyText(code byte) string {
	switch code {
	case 0x01:
		return "general SOCKS server failure"
	case 0x02:
		return "connection not allowed by ruleset"
	case 0x03:
		return "network unreachable"
	case 0x04:
		return "host unreachable"
	case 0x05:
		return "connection refused"
	case 0x06:
		return "TTL expired"
	case 0x07:
		return "command not supported"
	case 0x08:
		return "address type not supported"
	default:
		return "code 0x" + strconv.FormatUint(uint64(code), 16)
	}
}

// httpConnectHandshake sends an HTTP CONNECT request over conn and returns a
// connection positioned at the tunnel data (possibly wrapping conn to preserve
// buffered bytes).
func httpConnectHandshake(conn net.Conn, targetAddr, username, password string) (net.Conn, error) {
	var b strings.Builder
	fmt.Fprintf(&b, "CONNECT %s HTTP/1.1\r\n", targetAddr)
	fmt.Fprintf(&b, "Host: %s\r\n", targetAddr)
	if username != "" || password != "" {
		cred := base64.StdEncoding.EncodeToString([]byte(username + ":" + password))
		fmt.Fprintf(&b, "Proxy-Authorization: Basic %s\r\n", cred)
	}
	b.WriteString("User-Agent: dunlin\r\n\r\n")
	if _, err := io.WriteString(conn, b.String()); err != nil {
		return nil, fmt.Errorf("send CONNECT request: %w", err)
	}

	br := bufio.NewReaderSize(conn, 8*1024)
	statusLine, err := readHTTPLine(br)
	if err != nil {
		return nil, fmt.Errorf("read proxy response: %w", err)
	}
	status, err := parseHTTPStatus(statusLine)
	if err != nil {
		return nil, err
	}
	for i := 0; i < 100; i++ {
		line, err := readHTTPLine(br)
		if err != nil {
			return nil, fmt.Errorf("read proxy response headers: %w", err)
		}
		if line == "\r\n" || line == "\n" {
			if status >= 200 && status < 300 {
				return &bufferedConn{Conn: conn, r: br}, nil
			}
			return nil, fmt.Errorf("proxy CONNECT failed with HTTP status %d", status)
		}
	}
	return nil, errors.New("proxy response has too many headers")
}

func readHTTPLine(br *bufio.Reader) (string, error) {
	line, err := br.ReadSlice('\n')
	if errors.Is(err, bufio.ErrBufferFull) {
		return "", errors.New("proxy response line is too long")
	}
	if err != nil {
		return "", err
	}
	return string(line), nil
}

func parseHTTPStatus(line string) (int, error) {
	parts := strings.Fields(strings.TrimSpace(line))
	if len(parts) < 2 || !strings.HasPrefix(parts[0], "HTTP/") {
		return 0, errors.New("malformed proxy status line")
	}
	code, err := strconv.Atoi(parts[1])
	if err != nil || code < 100 || code > 999 {
		return 0, errors.New("malformed proxy status code")
	}
	return code, nil
}
