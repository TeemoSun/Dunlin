package sshtest

import (
	"bufio"
	"crypto/subtle"
	"encoding/base64"
	"encoding/binary"
	"fmt"
	"io"
	"net"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"time"
)

// Proxy is an in-process SOCKS5 or HTTP CONNECT proxy for tests.
type Proxy struct {
	kind     string
	ln       net.Listener
	username string
	password string
	mu       sync.Mutex
	conns    map[net.Conn]struct{}
	closed   bool
	accepted atomic.Int64
}

// NewProxy starts a proxy of kind "socks5" or "http" on 127.0.0.1. When
// username/password are non-empty the proxy requires that authentication.
func NewProxy(kind, username, password string) (*Proxy, error) {
	if kind != "socks5" && kind != "http" {
		return nil, fmt.Errorf("sshtest: unsupported proxy kind %q", kind)
	}
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		return nil, fmt.Errorf("sshtest: listen proxy: %w", err)
	}
	p := &Proxy{kind: kind, ln: ln, username: username, password: password, conns: make(map[net.Conn]struct{})}
	go p.acceptLoop()
	return p, nil
}

// Addr is the proxy's listen address.
func (p *Proxy) Addr() string { return p.ln.Addr().String() }

// Host is the proxy's host part.
func (p *Proxy) Host() string {
	host, _, _ := net.SplitHostPort(p.Addr())
	return host
}

// Port is the proxy's port.
func (p *Proxy) Port() int {
	_, portText, _ := net.SplitHostPort(p.Addr())
	port, _ := strconv.Atoi(portText)
	return port
}

// Connections returns how many client connections the proxy accepted.
func (p *Proxy) Connections() int64 { return p.accepted.Load() }

// Close stops the proxy and closes its connections.
func (p *Proxy) Close() error {
	p.mu.Lock()
	if p.closed {
		p.mu.Unlock()
		return nil
	}
	p.closed = true
	err := p.ln.Close()
	conns := make([]net.Conn, 0, len(p.conns))
	for c := range p.conns {
		conns = append(conns, c)
	}
	p.mu.Unlock()
	for _, c := range conns {
		_ = c.Close()
	}
	return err
}

func (p *Proxy) track(conn net.Conn) bool {
	p.mu.Lock()
	defer p.mu.Unlock()
	if p.closed {
		return false
	}
	p.conns[conn] = struct{}{}
	return true
}

func (p *Proxy) untrack(conn net.Conn) {
	p.mu.Lock()
	delete(p.conns, conn)
	p.mu.Unlock()
}

func (p *Proxy) acceptLoop() {
	for {
		conn, err := p.ln.Accept()
		if err != nil {
			return
		}
		p.accepted.Add(1)
		if !p.track(conn) {
			_ = conn.Close()
			return
		}
		go func() {
			defer p.untrack(conn)
			defer conn.Close()
			if p.kind == "http" {
				p.handleHTTP(conn)
			} else {
				p.handleSOCKS5(conn)
			}
		}()
	}
}

func (p *Proxy) handleHTTP(conn net.Conn) {
	br := bufio.NewReader(conn)
	line, err := br.ReadString('\n')
	if err != nil {
		return
	}
	parts := strings.Fields(strings.TrimSpace(line))
	if len(parts) < 3 || parts[0] != "CONNECT" {
		_, _ = io.WriteString(conn, "HTTP/1.1 405 Method Not Allowed\r\nContent-Length: 0\r\n\r\n")
		return
	}
	target := parts[1]

	authorized := p.username == "" && p.password == ""
	want := "Basic " + base64.StdEncoding.EncodeToString([]byte(p.username+":"+p.password))
	for i := 0; i < 100; i++ {
		header, err := br.ReadString('\n')
		if err != nil {
			return
		}
		if header == "\r\n" || header == "\n" {
			break
		}
		if strings.HasPrefix(strings.ToLower(header), "proxy-authorization:") {
			value := strings.TrimSpace(header[len("proxy-authorization:"):])
			if subtle.ConstantTimeCompare([]byte(value), []byte(want)) == 1 {
				authorized = true
			}
		}
	}
	if !authorized {
		_, _ = io.WriteString(conn, "HTTP/1.1 407 Proxy Authentication Required\r\nProxy-Authenticate: Basic realm=\"test\"\r\nContent-Length: 0\r\n\r\n")
		return
	}
	upstream, err := net.DialTimeout("tcp", target, 3*time.Second)
	if err != nil {
		_, _ = io.WriteString(conn, "HTTP/1.1 502 Bad Gateway\r\nContent-Length: 0\r\n\r\n")
		return
	}
	if !p.track(upstream) {
		_ = upstream.Close()
		return
	}
	defer func() {
		p.untrack(upstream)
		_ = upstream.Close()
	}()
	if _, err := io.WriteString(conn, "HTTP/1.1 200 Connection Established\r\n\r\n"); err != nil {
		return
	}
	done := make(chan struct{}, 2)
	go func() {
		_, _ = io.Copy(upstream, br)
		done <- struct{}{}
	}()
	go func() {
		_, _ = io.Copy(conn, upstream)
		done <- struct{}{}
	}()
	<-done
}

func (p *Proxy) handleSOCKS5(conn net.Conn) {
	br := bufio.NewReader(conn)
	head := make([]byte, 2)
	if _, err := io.ReadFull(br, head); err != nil || head[0] != 0x05 {
		return
	}
	methods := make([]byte, int(head[1]))
	if _, err := io.ReadFull(br, methods); err != nil {
		return
	}
	needAuth := p.username != "" || p.password != ""
	selected := byte(0xff)
	for _, m := range methods {
		if needAuth && m == 0x02 {
			selected = 0x02
			break
		}
		if !needAuth && m == 0x00 {
			selected = 0x00
			break
		}
	}
	if _, err := conn.Write([]byte{0x05, selected}); err != nil || selected == 0xff {
		return
	}
	if selected == 0x02 {
		var hdr [2]byte
		if _, err := io.ReadFull(br, hdr[:]); err != nil || hdr[0] != 0x01 {
			return
		}
		user := make([]byte, int(hdr[1]))
		if _, err := io.ReadFull(br, user); err != nil {
			return
		}
		var plen [1]byte
		if _, err := io.ReadFull(br, plen[:]); err != nil {
			return
		}
		pass := make([]byte, int(plen[0]))
		if _, err := io.ReadFull(br, pass); err != nil {
			return
		}
		if subtle.ConstantTimeCompare(user, []byte(p.username)) != 1 || subtle.ConstantTimeCompare(pass, []byte(p.password)) != 1 {
			_, _ = conn.Write([]byte{0x01, 0x01})
			return
		}
		if _, err := conn.Write([]byte{0x01, 0x00}); err != nil {
			return
		}
	}

	var req [4]byte
	if _, err := io.ReadFull(br, req[:]); err != nil || req[0] != 0x05 || req[1] != 0x01 {
		_, _ = conn.Write([]byte{0x05, 0x07, 0x00, 0x01, 0, 0, 0, 0, 0, 0})
		return
	}
	var host string
	switch req[3] {
	case 0x01:
		b := make([]byte, 4)
		if _, err := io.ReadFull(br, b); err != nil {
			return
		}
		host = net.IP(b).String()
	case 0x04:
		b := make([]byte, 16)
		if _, err := io.ReadFull(br, b); err != nil {
			return
		}
		host = net.IP(b).String()
	case 0x03:
		var l [1]byte
		if _, err := io.ReadFull(br, l[:]); err != nil {
			return
		}
		b := make([]byte, int(l[0]))
		if _, err := io.ReadFull(br, b); err != nil {
			return
		}
		host = string(b)
	default:
		return
	}
	var portBuf [2]byte
	if _, err := io.ReadFull(br, portBuf[:]); err != nil {
		return
	}
	port := int(binary.BigEndian.Uint16(portBuf[:]))
	upstream, err := net.DialTimeout("tcp", net.JoinHostPort(host, strconv.Itoa(port)), 3*time.Second)
	if err != nil {
		_, _ = conn.Write([]byte{0x05, 0x05, 0x00, 0x01, 0, 0, 0, 0, 0, 0})
		return
	}
	if !p.track(upstream) {
		_ = upstream.Close()
		return
	}
	defer func() {
		p.untrack(upstream)
		_ = upstream.Close()
	}()
	if _, err := conn.Write([]byte{0x05, 0x00, 0x00, 0x01, 0, 0, 0, 0, 0, 0}); err != nil {
		return
	}
	done := make(chan struct{}, 2)
	go func() {
		_, _ = io.Copy(upstream, br)
		done <- struct{}{}
	}()
	go func() {
		_, _ = io.Copy(conn, upstream)
		done <- struct{}{}
	}()
	<-done
}
