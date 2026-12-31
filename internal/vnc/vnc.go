// Package vnc implements a minimal RFB 3.8 client for the loopback VNC server
// exposed by pymobiledevice3's CoreDevice `display serve-vnc`. It requests only
// Raw BGRA frames (the server's native output) and sends pointer/key events.
package vnc

import (
	"context"
	"encoding/binary"
	"errors"
	"fmt"
	"io"
	"net"
	"sync"
	"time"
)

type Client struct {
	conn net.Conn
	wmu  sync.Mutex

	smu     sync.RWMutex
	width   int
	height  int
	fb      []byte // RGBA, owned by the ReadFrame goroutine
	scratch []byte // reusable Raw rectangle buffer, ReadFrame goroutine only
}

func Dial(ctx context.Context, addr string) (*Client, error) {
	dialer := net.Dialer{Timeout: 6 * time.Second}
	conn, err := dialer.DialContext(ctx, "tcp", addr)
	if err != nil {
		return nil, fmt.Errorf("connect VNC: %w", err)
	}
	c := &Client{conn: conn}
	if err := c.handshake(); err != nil {
		_ = conn.Close()
		return nil, err
	}
	return c, nil
}

func (c *Client) write(p []byte) error {
	c.wmu.Lock()
	defer c.wmu.Unlock()
	_ = c.conn.SetWriteDeadline(time.Now().Add(5 * time.Second))
	_, err := c.conn.Write(p)
	return err
}

func (c *Client) handshake() error {
	_ = c.conn.SetDeadline(time.Now().Add(12 * time.Second))
	defer c.conn.SetDeadline(time.Time{})

	version := make([]byte, 12)
	if _, err := io.ReadFull(c.conn, version); err != nil {
		return fmt.Errorf("read VNC version: %w", err)
	}
	if _, err := c.conn.Write([]byte("RFB 003.008\n")); err != nil {
		return fmt.Errorf("write VNC version: %w", err)
	}

	var count [1]byte
	if _, err := io.ReadFull(c.conn, count[:]); err != nil {
		return fmt.Errorf("read security types: %w", err)
	}
	if count[0] == 0 {
		return errors.New("VNC server rejected the connection")
	}
	types := make([]byte, int(count[0]))
	if _, err := io.ReadFull(c.conn, types); err != nil {
		return fmt.Errorf("read security type list: %w", err)
	}
	chosen := byte(0)
	for _, t := range types {
		if t == 2 { // VNC Auth (serve-vnc always offers this; loopback accepts any response when no password is set)
			chosen = 2
			break
		}
		if t == 1 && chosen == 0 {
			chosen = 1
		}
	}
	if chosen == 0 {
		return fmt.Errorf("unsupported VNC security types %v", types)
	}
	if _, err := c.conn.Write([]byte{chosen}); err != nil {
		return fmt.Errorf("choose VNC security: %w", err)
	}
	if chosen == 2 {
		challenge := make([]byte, 16)
		if _, err := io.ReadFull(c.conn, challenge); err != nil {
			return fmt.Errorf("read VNC challenge: %w", err)
		}
		// serve-vnc is started loopback-only without a password and accepts any
		// 16-byte response in that mode. Sending zeros avoids needing DES here.
		if _, err := c.conn.Write(make([]byte, 16)); err != nil {
			return fmt.Errorf("write VNC challenge response: %w", err)
		}
	}
	var result [4]byte
	if _, err := io.ReadFull(c.conn, result[:]); err != nil {
		return fmt.Errorf("read VNC security result: %w", err)
	}
	if binary.BigEndian.Uint32(result[:]) != 0 {
		var reasonLen [4]byte
		_, _ = io.ReadFull(c.conn, reasonLen[:])
		n := binary.BigEndian.Uint32(reasonLen[:])
		if n > 4096 {
			n = 4096
		}
		reason := make([]byte, n)
		_, _ = io.ReadFull(c.conn, reason)
		return fmt.Errorf("VNC authentication failed: %s", string(reason))
	}

	// ClientInit: shared session.
	if _, err := c.conn.Write([]byte{1}); err != nil {
		return fmt.Errorf("write ClientInit: %w", err)
	}

	var init [4]byte
	if _, err := io.ReadFull(c.conn, init[:]); err != nil {
		return fmt.Errorf("read ServerInit: %w", err)
	}
	width := int(binary.BigEndian.Uint16(init[0:2]))
	height := int(binary.BigEndian.Uint16(init[2:4]))
	if width <= 0 || height <= 0 || width > 8192 || height > 8192 {
		return fmt.Errorf("invalid VNC framebuffer size %dx%d", width, height)
	}
	pf := make([]byte, 16)
	if _, err := io.ReadFull(c.conn, pf); err != nil {
		return fmt.Errorf("read VNC pixel format: %w", err)
	}
	// serve-vnc advertises 32bpp little-endian true-colour BGRA (R shift 16, G 8, B 0).
	// Layout: bpp, depth, big-endian, true-colour, rmax(2), gmax(2), bmax(2), rshift, gshift, bshift, pad(3).
	if pf[0] != 32 || pf[2] != 0 || pf[3] != 1 ||
		binary.BigEndian.Uint16(pf[4:6]) != 255 || binary.BigEndian.Uint16(pf[6:8]) != 255 || binary.BigEndian.Uint16(pf[8:10]) != 255 ||
		pf[10] != 16 || pf[11] != 8 || pf[12] != 0 {
		return fmt.Errorf("unsupported VNC pixel format (bpp=%d big=%d true=%d shifts=%d/%d/%d)", pf[0], pf[2], pf[3], pf[10], pf[11], pf[12])
	}
	var nameLen [4]byte
	if _, err := io.ReadFull(c.conn, nameLen[:]); err != nil {
		return fmt.Errorf("read VNC server name length: %w", err)
	}
	if n := binary.BigEndian.Uint32(nameLen[:]); n > 0 {
		if n > 4096 {
			return errors.New("VNC server name too long")
		}
		if _, err := io.CopyN(io.Discard, c.conn, int64(n)); err != nil {
			return fmt.Errorf("read VNC server name: %w", err)
		}
	}
	c.smu.Lock()
	c.width, c.height = width, height
	c.fb = make([]byte, width*height*4)
	c.smu.Unlock()

	// SetEncodings: Raw + DesktopSize pseudo-encoding.
	msg := make([]byte, 12)
	msg[0] = 2
	binary.BigEndian.PutUint16(msg[2:4], 2)
	binary.BigEndian.PutUint32(msg[4:8], 0)
	var desktopSize int32 = -223
	binary.BigEndian.PutUint32(msg[8:12], uint32(desktopSize))
	if err := c.write(msg); err != nil {
		return fmt.Errorf("write SetEncodings: %w", err)
	}
	return c.requestUpdate(false)
}

func (c *Client) requestUpdate(incremental bool) error {
	c.smu.RLock()
	w, h := c.width, c.height
	c.smu.RUnlock()
	msg := make([]byte, 10)
	msg[0] = 3
	if incremental {
		msg[1] = 1
	}
	binary.BigEndian.PutUint16(msg[2:4], 0)
	binary.BigEndian.PutUint16(msg[4:6], 0)
	binary.BigEndian.PutUint16(msg[6:8], uint16(w))
	binary.BigEndian.PutUint16(msg[8:10], uint16(h))
	return c.write(msg)
}

func (c *Client) resize(width, height int) {
	if width <= 0 || height <= 0 || width > 8192 || height > 8192 {
		return
	}
	c.smu.Lock()
	c.width, c.height = width, height
	c.fb = make([]byte, width*height*4)
	c.smu.Unlock()
}

func (c *Client) blit(x, y, w, h int, src []byte) {
	c.smu.Lock()
	defer c.smu.Unlock()
	if c.width <= 0 || c.height <= 0 {
		return
	}
	// Fast path: full-frame Raw update, which is what serve-vnc normally sends.
	if x == 0 && y == 0 && w == c.width && h == c.height && len(src) >= w*h*4 {
		fb := c.fb
		n := w * h * 4
		for i := 0; i < n; i += 4 {
			fb[i] = src[i+2]
			fb[i+1] = src[i+1]
			fb[i+2] = src[i]
			fb[i+3] = 255
		}
		return
	}
	for row := 0; row < h; row++ {
		dy := y + row
		if dy < 0 || dy >= c.height {
			continue
		}
		for col := 0; col < w; col++ {
			dx := x + col
			if dx < 0 || dx >= c.width {
				continue
			}
			si := (row*w + col) * 4
			di := (dy*c.width + dx) * 4
			// Server pixel format: little-endian B,G,R,X.
			c.fb[di] = src[si+2]
			c.fb[di+1] = src[si+1]
			c.fb[di+2] = src[si]
			c.fb[di+3] = 255
		}
	}
}

// ReadFrame blocks until the next framebuffer update has been applied. The
// returned slice is owned by the client and remains valid until the next call.
func (c *Client) ReadFrame() (width, height int, rgba []byte, err error) {
	_ = c.conn.SetReadDeadline(time.Now().Add(20 * time.Second))
	for {
		var kind [1]byte
		if _, err := io.ReadFull(c.conn, kind[:]); err != nil {
			return 0, 0, nil, err
		}
		switch kind[0] {
		case 0: // FramebufferUpdate
			var head [3]byte
			if _, err := io.ReadFull(c.conn, head[:]); err != nil {
				return 0, 0, nil, err
			}
			nrects := int(binary.BigEndian.Uint16(head[1:3]))
			for i := 0; i < nrects; i++ {
				var rect [12]byte
				if _, err := io.ReadFull(c.conn, rect[:]); err != nil {
					return 0, 0, nil, err
				}
				x := int(binary.BigEndian.Uint16(rect[0:2]))
				y := int(binary.BigEndian.Uint16(rect[2:4]))
				w := int(binary.BigEndian.Uint16(rect[4:6]))
				h := int(binary.BigEndian.Uint16(rect[6:8]))
				enc := int32(binary.BigEndian.Uint32(rect[8:12]))
				switch enc {
				case 0: // Raw
					size := w * h * 4
					if size < 0 || size > 64*1024*1024 {
						return 0, 0, nil, fmt.Errorf("invalid VNC rectangle %dx%d", w, h)
					}
					if cap(c.scratch) < size {
						c.scratch = make([]byte, size)
					} else {
						c.scratch = c.scratch[:size]
					}
					if _, err := io.ReadFull(c.conn, c.scratch); err != nil {
						return 0, 0, nil, err
					}
					c.blit(x, y, w, h, c.scratch)
				case -223: // DesktopSize
					c.resize(w, h)
				default:
					return 0, 0, nil, fmt.Errorf("unsupported VNC encoding %d", enc)
				}
			}
			if err := c.requestUpdate(true); err != nil {
				return 0, 0, nil, err
			}
			c.smu.RLock()
			w, h, fb := c.width, c.height, c.fb
			c.smu.RUnlock()
			return w, h, fb, nil
		case 1: // SetColourMapEntries
			var head [5]byte
			if _, err := io.ReadFull(c.conn, head[:]); err != nil {
				return 0, 0, nil, err
			}
			n := int(binary.BigEndian.Uint16(head[3:5]))
			if _, err := io.CopyN(io.Discard, c.conn, int64(n)*6); err != nil {
				return 0, 0, nil, err
			}
		case 2: // Bell
		case 3: // ServerCutText
			var head [7]byte
			if _, err := io.ReadFull(c.conn, head[:]); err != nil {
				return 0, 0, nil, err
			}
			n := int64(binary.BigEndian.Uint32(head[3:7]))
			if _, err := io.CopyN(io.Discard, c.conn, n); err != nil {
				return 0, 0, nil, err
			}
		default:
			return 0, 0, nil, fmt.Errorf("unknown RFB message type %d", kind[0])
		}
	}
}

func (c *Client) Size() (int, int) {
	c.smu.RLock()
	defer c.smu.RUnlock()
	return c.width, c.height
}

func (c *Client) Pointer(x, y, buttonMask int) error {
	w, h := c.Size()
	if x < 0 {
		x = 0
	}
	if y < 0 {
		y = 0
	}
	if x >= w {
		x = w - 1
	}
	if y >= h {
		y = h - 1
	}
	if x < 0 || y < 0 {
		x, y = 0, 0
	}
	msg := make([]byte, 6)
	msg[0] = 5
	msg[1] = byte(buttonMask & 0xff)
	binary.BigEndian.PutUint16(msg[2:4], uint16(x))
	binary.BigEndian.PutUint16(msg[4:6], uint16(y))
	return c.write(msg)
}

func (c *Client) Key(keysym uint32, down bool) error {
	msg := make([]byte, 8)
	msg[0] = 4
	if down {
		msg[1] = 1
	}
	binary.BigEndian.PutUint32(msg[4:8], keysym)
	return c.write(msg)
}

func (c *Client) Close() error {
	return c.conn.Close()
}
