package server

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"image"
	"image/jpeg"
	"math"
	"net"
	"net/http"
	"runtime"
	"sync"
	"sync/atomic"
	"time"

	"github.com/alikhan37544/phoneglide/internal/model"
	"github.com/alikhan37544/phoneglide/internal/stream"
	"github.com/alikhan37544/phoneglide/internal/vnc"
	"github.com/coder/websocket"
)

// maxConcurrentViewerStreams bounds the number of simultaneous iOS viewer
// WebSocket streams across all sessions. Each stream keeps a VNC connection,
// a frame reader, and JPEG encoders busy, so unbounded upgrades can exhaust
// memory and CPU even after authentication.
const maxConcurrentViewerStreams = 4

type iosStreamControl struct {
	mu          sync.Mutex
	profile     string
	viewport    int
	maxDimForce int
	kbps        int
	fps         float64
}

func (c *iosStreamControl) setConfig(profile string, viewport, maxDim int) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if stream.ValidProfile(profile) {
		c.profile = stream.NormalizeProfile(profile)
	}
	if viewport > 0 {
		if viewport > 4096 {
			viewport = 4096
		}
		c.viewport = viewport
	}
	if maxDim < 0 {
		maxDim = 0
	}
	if maxDim > 4096 {
		maxDim = 4096
	}
	c.maxDimForce = maxDim
}

func (c *iosStreamControl) setStats(kbps, fps float64) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if kbps < 0 {
		kbps = 0
	}
	if kbps > 2000000 {
		kbps = 2000000
	}
	if c.kbps == 0 {
		c.kbps = int(kbps)
	} else {
		c.kbps = int(0.55*float64(c.kbps) + 0.45*kbps)
	}
	c.fps = fps
}

func (c *iosStreamControl) snapshot() (params stream.Params, profile string, viewport, kbps int) {
	c.mu.Lock()
	defer c.mu.Unlock()
	params = stream.ParamsFor(c.profile, c.viewport, c.kbps)
	if c.maxDimForce > 0 {
		// Explicit native-resolution request (viewer 1:1 mode) overrides the
		// profile's resolution cap while keeping its JPEG quality.
		params.MaxDim = c.maxDimForce
	}
	return params, c.profile, c.viewport, c.kbps
}

func (s *Server) acquireViewerSlot() bool {
	if s.viewerSlots == nil {
		return true
	}
	select {
	case s.viewerSlots <- struct{}{}:
		return true
	default:
		return false
	}
}

func (s *Server) releaseViewerSlot() {
	if s.viewerSlots == nil {
		return
	}
	select {
	case <-s.viewerSlots:
	default:
	}
}

func isNetworkTimeout(err error) bool {
	var ne net.Error
	return errors.As(err, &ne) && ne.Timeout()
}

// serveIOSViewer streams JPEG frames from the loopback VNC server over a
// WebSocket. Frames are scaled and JPEG-encoded server-side according to the
// selected quality profile and measured link bandwidth. A single-slot writer
// drops stale frames instead of building latency when the link is slow.
func (s *Server) serveIOSViewer(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	sess, ok := s.core.GetSession(id)
	if !ok {
		writeError(w, http.StatusNotFound, errors.New("session not found"))
		return
	}
	if sess.Kind != model.KindIOSNative || sess.Port <= 0 || (sess.State != model.SessionStarting && sess.State != model.SessionRunning) {
		writeError(w, http.StatusBadRequest, errors.New("session is not a running native iOS viewer"))
		return
	}
	if err := s.validateOrigin(r, false); err != nil {
		writeError(w, http.StatusForbidden, err)
		return
	}
	// Reserve a viewer slot before upgrading so excess clients get a clean 429
	// JSON response instead of an opened-then-closed WebSocket.
	if !s.acquireViewerSlot() {
		writeError(w, http.StatusTooManyRequests, errors.New("too many concurrent iOS viewer streams"))
		return
	}
	defer s.releaseViewerSlot()

	// Validate the WebSocket upgrade and Origin (coder/websocket enforces
	// same-origin unless explicitly configured otherwise) before touching the
	// loopback VNC server. Rejected upgrades must not dial VNC.
	conn, err := websocket.Accept(w, r, nil)
	if err != nil {
		return
	}
	defer conn.CloseNow()
	conn.SetReadLimit(1 << 20)

	client, err := vnc.Dial(r.Context(), net.JoinHostPort("127.0.0.1", fmt.Sprintf("%d", sess.Port)))
	if err != nil {
		_ = conn.Close(websocket.StatusInternalError, "cannot connect to iOS viewer")
		return
	}
	defer client.Close()

	ctx, cancel := context.WithCancel(r.Context())
	defer cancel()
	stopClose := context.AfterFunc(ctx, func() { _ = client.Close() })
	defer stopClose()

	ctrl := &iosStreamControl{profile: stream.NormalizeProfile(s.core.Settings().MirrorQuality)}

	// Input/config reader.
	go func() {
		defer cancel()
		defer client.Close()
		for {
			typ, data, err := conn.Read(ctx)
			if err != nil {
				return
			}
			if typ != websocket.MessageText {
				continue
			}
			var msg struct {
				Type     string  `json:"type"`
				X        float64 `json:"x"`
				Y        float64 `json:"y"`
				Buttons  int     `json:"buttons"`
				KeySym   uint32  `json:"keysym"`
				Down     bool    `json:"down"`
				Profile  string  `json:"profile"`
				Viewport int     `json:"viewport"`
				MaxDim   int     `json:"max_dim"`
				Kbps     float64 `json:"kbps"`
				FPS      float64 `json:"fps"`
			}
			if json.Unmarshal(data, &msg) != nil {
				continue
			}
			switch msg.Type {
			case "pointer":
				if !s.core.Settings().Features.Control {
					continue
				}
				width, height := client.Size()
				x := int(math.Round(clamp01(msg.X) * float64(maxInt(width-1, 0))))
				y := int(math.Round(clamp01(msg.Y) * float64(maxInt(height-1, 0))))
				_ = client.Pointer(x, y, msg.Buttons)
			case "key":
				if !s.core.Settings().Features.Control {
					continue
				}
				if msg.KeySym != 0 {
					_ = client.Key(msg.KeySym, msg.Down)
				}
			case "home":
				if !s.core.Settings().Features.Control {
					continue
				}
				width, height := client.Size()
				_ = client.Pointer(width/2, height/2, 4)
				_ = client.Pointer(width/2, height/2, 0)
			case "config":
				ctrl.setConfig(msg.Profile, msg.Viewport, msg.MaxDim)
			case "stats":
				ctrl.setStats(msg.Kbps, msg.FPS)
			}
		}
	}()

	frames := make(chan []byte, 1)
	statuses := make(chan []byte, 1)
	var writing atomic.Bool

	// Single writer: all WebSocket writes happen here, so frame and status
	// messages never race and a slow link cannot queue stale frames.
	go func() {
		defer cancel()
		for {
			select {
			case <-ctx.Done():
				return
			case data := <-statuses:
				writing.Store(true)
				wctx, wcancel := context.WithTimeout(ctx, 3*time.Second)
				err := conn.Write(wctx, websocket.MessageText, data)
				wcancel()
				writing.Store(false)
				if err != nil {
					return
				}
			case frame := <-frames:
				writing.Store(true)
				wctx, wcancel := context.WithTimeout(ctx, 5*time.Second)
				err := conn.Write(wctx, websocket.MessageBinary, frame)
				wcancel()
				writing.Store(false)
				if err != nil {
					return
				}
			}
		}
	}()

	replace := func(ch chan []byte, data []byte) {
		select {
		case ch <- data:
			return
		default:
		}
		select {
		case <-ch:
		default:
		}
		select {
		case ch <- data:
		default:
		}
	}

	lastEncode := time.Time{}
	lastStatus := time.Time{}
	lastSig := ""
	for {
		width, height, rgba, err := client.ReadFrame()
		if err != nil {
			// vnc.ReadFrame applies a 20s read deadline per frame. A static
			// phone screen can legitimately produce no updates for longer than
			// that; treat an idle timeout as non-fatal and keep the stream open
			// (a desynchronized mid-frame timeout will fail on the next read).
			if isNetworkTimeout(err) {
				select {
				case <-ctx.Done():
					return
				default:
					continue
				}
			}
			return
		}
		params, profile, viewport, kbps := ctrl.snapshot()
		now := time.Now()
		if params.MaxFPS > 0 && !lastEncode.IsZero() && now.Sub(lastEncode) < time.Second/time.Duration(params.MaxFPS) {
			continue
		}
		// Drop this frame instead of encoding when the link is still busy.
		if writing.Load() || len(frames) > 0 {
			continue
		}
		outW, outH := stream.Dimensions(width, height, params.MaxDim)
		pix := stream.ScaleRGBA(rgba, width, height, outW, outH)
		img := &image.RGBA{Pix: pix, Stride: outW * 4, Rect: image.Rect(0, 0, outW, outH)}
		var buf bytes.Buffer
		buf.Grow(outW * outH / 4)
		if err := jpeg.Encode(&buf, img, &jpeg.Options{Quality: params.Quality}); err != nil {
			continue
		}
		lastEncode = now
		frame := buf.Bytes()
		replace(frames, frame)

		sig := fmt.Sprintf("%s|%d|%d|%d|%d|%d", profile, params.MaxDim, params.Quality, params.MaxFPS, outW, outH)
		if sig != lastSig || now.Sub(lastStatus) > time.Second {
			lastSig, lastStatus = sig, now
			status, _ := json.Marshal(map[string]any{
				"type":          "stream",
				"profile":       profile,
				"width":         outW,
				"height":        outH,
				"native_width":  width,
				"native_height": height,
				"pre_rotated":   runtime.GOOS == "darwin",
				"max_dim":       params.MaxDim,
				"quality":       params.Quality,
				"fps_cap":       params.MaxFPS,
				"viewport":      viewport,
				"kbps":          kbps,
				"bytes":         len(frame),
			})
			replace(statuses, status)
		}
	}
}
