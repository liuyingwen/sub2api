package main

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net"
	"strconv"
	"time"
)

// socks5Dialer opens TCP connections through a SOCKS5 proxy using remote DNS
// resolution (the destination hostname is sent to the proxy as-is).
type socks5Dialer struct {
	addr    string
	user    string
	pass    string
	timeout time.Duration
}

func (d *socks5Dialer) DialContext(ctx context.Context, network, addr string) (net.Conn, error) {
	if network != "tcp" && network != "tcp4" && network != "tcp6" {
		return nil, fmt.Errorf("unsupported network %q", network)
	}
	host, portStr, err := net.SplitHostPort(addr)
	if err != nil {
		return nil, err
	}
	port, err := strconv.Atoi(portStr)
	if err != nil || port < 1 || port > 65535 {
		return nil, fmt.Errorf("invalid target port")
	}
	nd := &net.Dialer{Timeout: d.timeout}
	conn, err := nd.DialContext(ctx, "tcp", d.addr)
	if err != nil {
		return nil, err
	}
	deadline := time.Now().Add(d.timeout)
	if dl, ok := ctx.Deadline(); ok && dl.Before(deadline) {
		deadline = dl
	}
	_ = conn.SetDeadline(deadline)
	if err := d.handshake(conn, host, port); err != nil {
		conn.Close()
		return nil, err
	}
	_ = conn.SetDeadline(time.Time{})
	return conn, nil
}

func (d *socks5Dialer) handshake(conn net.Conn, host string, port int) error {
	methods := []byte{0x00}
	if d.user != "" {
		methods = []byte{0x02}
	}
	if _, err := conn.Write(append([]byte{0x05, byte(len(methods))}, methods...)); err != nil {
		return err
	}
	var resp [2]byte
	if _, err := io.ReadFull(conn, resp[:]); err != nil {
		return err
	}
	if resp[0] != 0x05 {
		return errors.New("socks5: invalid version")
	}
	switch resp[1] {
	case 0x00:
		// no auth
	case 0x02:
		if d.user == "" {
			return errors.New("socks5: proxy requires authentication")
		}
		if len(d.user) > 255 || len(d.pass) > 255 {
			return errors.New("socks5: credentials too long")
		}
		buf := []byte{0x01, byte(len(d.user))}
		buf = append(buf, d.user...)
		buf = append(buf, byte(len(d.pass)))
		buf = append(buf, d.pass...)
		if _, err := conn.Write(buf); err != nil {
			return err
		}
		var authResp [2]byte
		if _, err := io.ReadFull(conn, authResp[:]); err != nil {
			return err
		}
		if authResp[0] != 0x01 || authResp[1] != 0x00 {
			return errors.New("socks5: authentication failed")
		}
	default:
		return errors.New("socks5: no acceptable authentication method")
	}

	hostBytes := []byte(host)
	if ip := net.ParseIP(host); ip != nil {
		if ip4 := ip.To4(); ip4 != nil {
			hostBytes = ip4
		} else {
			hostBytes = ip.To16()
		}
	}
	if len(hostBytes) > 255 {
		return errors.New("socks5: host too long")
	}
	req := []byte{0x05, 0x01, 0x00}
	if ip := net.ParseIP(host); ip != nil {
		if ip4 := ip.To4(); ip4 != nil {
			req = append(req, 0x01)
			req = append(req, ip4...)
		} else {
			req = append(req, 0x04)
			req = append(req, ip.To16()...)
		}
	} else {
		req = append(req, 0x03, byte(len(hostBytes)))
		req = append(req, hostBytes...)
	}
	req = append(req, byte(port>>8), byte(port&0xff))
	if _, err := conn.Write(req); err != nil {
		return err
	}
	var hdr [4]byte
	if _, err := io.ReadFull(conn, hdr[:]); err != nil {
		return err
	}
	if hdr[0] != 0x05 {
		return errors.New("socks5: invalid reply version")
	}
	if hdr[1] != 0x00 {
		return fmt.Errorf("socks5: connect failed (reply 0x%02x)", hdr[1])
	}
	var addrLen int
	switch hdr[3] {
	case 0x01:
		addrLen = 4
	case 0x03:
		var l [1]byte
		if _, err := io.ReadFull(conn, l[:]); err != nil {
			return err
		}
		addrLen = int(l[0])
	case 0x04:
		addrLen = 16
	default:
		return errors.New("socks5: invalid address type in reply")
	}
	if addrLen > 0 {
		if _, err := io.CopyN(io.Discard, conn, int64(addrLen+2)); err != nil {
			return err
		}
	}
	return nil
}
