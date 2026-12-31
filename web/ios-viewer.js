/* PhoneGlide native iOS mirror viewer.
 * Connects to the local daemon's WebSocket bridge (server-side VNC/libav
 * decode, scaled JPEG frames) so no browser HEVC/WebCodecs support is required.
 * The server adapts resolution, JPEG quality, and frame rate to the measured
 * link bandwidth when the quality selector is on Adaptive.
 */
(function () {
  'use strict';

  const params = new URLSearchParams(location.search);
  const sessionId = params.get('session') || '';
  const token = params.get('token') || '';
  if (params.has('token')) {
    params.delete('token');
    const qs = params.toString();
    history.replaceState(null, '', location.pathname + (qs ? '?' + qs : '') + location.hash);
  }

  const canvas = document.getElementById('screen');
  const ctx = canvas.getContext('2d', { alpha: false });
  const overlay = document.getElementById('overlay');
  const overlaySpinner = document.getElementById('overlay-spinner');
  const overlayTitle = document.getElementById('overlay-title');
  const overlayText = document.getElementById('overlay-text');
  const statusEl = document.getElementById('status');
  const statusText = document.getElementById('status-text');
  const deviceSub = document.getElementById('device-sub');
  const homeBtn = document.getElementById('home-btn');
  const fullscreenBtn = document.getElementById('fullscreen-btn');
  const qualitySelect = document.getElementById('quality');

  const PROFILE_LABELS = {
    auto: 'Adaptive',
    high_fps: 'High FPS',
    balanced: 'Balanced',
    sharp: 'Sharp',
    data_saver: 'Data saver',
  };

  let ws = null;
  let attempts = 0;
  let closedByUser = false;
  let decoding = false;
  let pendingBlob = null;
  let lastButtons = 0;
  let pointerDown = false;
  let lastFrameAt = 0;
  let fps = 0;
  let rotation = 0;
  let deviceId = '';
  let orientationTimer = null;
  let statsTimer = null;
  let resizeTimer = null;
  let bytesInWindow = 0;
  let bwWindowStart = performance.now();
  let kbps = 0;
  let streamInfo = null;
  let lastStatusPaint = 0;

  function setStatus(state, text) {
    statusEl.dataset.state = state;
    statusText.textContent = text;
  }

  function showOverlay(title, text, spinner) {
    overlayTitle.textContent = title;
    overlayText.textContent = text || '';
    overlaySpinner.style.display = spinner ? '' : 'none';
    overlay.classList.add('show');
  }

  function hideOverlay() {
    overlay.classList.remove('show');
  }

  function formatRate(value) {
    if (!value || value <= 0) return '';
    if (value >= 1000) return `${(value / 1000).toFixed(value >= 10000 ? 0 : 1)} Mbps`;
    return `${Math.round(value)} kbps`;
  }

  function paintStatus(force) {
    const now = performance.now();
    if (!force && now - lastStatusPaint < 200) return;
    lastStatusPaint = now;
    const parts = [];
    if (fps >= 1) parts.push(`${Math.round(fps)} fps`);
    if (kbps > 0) parts.push(formatRate(kbps));
    if (parts.length) setStatus('connected', parts.join(' · '));
  }

  function paintStreamInfo() {
    if (!streamInfo) return;
    const label = PROFILE_LABELS[streamInfo.profile] || 'Adaptive';
    const dims = streamInfo.width && streamInfo.height ? `${streamInfo.width}×${streamInfo.height}` : '';
    const cap = streamInfo.fps_cap ? ` · ${streamInfo.fps_cap} fps cap` : '';
    deviceSub.textContent = [label, dims].filter(Boolean).join(' · ') + cap;
    deviceSub.title = `Server-side decode · JPEG quality ${streamInfo.quality} · longest edge ${streamInfo.max_dim}px`;
  }

  function wsURL() {
    const scheme = location.protocol === 'https:' ? 'wss:' : 'ws:';
    return `${scheme}//${location.host}/api/ios-viewer/${encodeURIComponent(sessionId)}/ws?token=${encodeURIComponent(token)}`;
  }

  function send(obj) {
    if (!ws || ws.readyState !== WebSocket.OPEN) return;
    try { ws.send(JSON.stringify(obj)); } catch (_) { /* ignore */ }
  }

  function viewportPixels() {
    const dpr = Math.min(window.devicePixelRatio || 1, 2);
    const rect = canvas.getBoundingClientRect();
    const cssMax = Math.max(rect.width || 0, rect.height || 0, 360);
    return Math.max(360, Math.min(2200, Math.round(cssMax * dpr)));
  }

  function sendConfig() {
    if (!ws || ws.readyState !== WebSocket.OPEN) return;
    send({
      type: 'config',
      profile: (qualitySelect && qualitySelect.value) || 'auto',
      viewport: viewportPixels(),
    });
  }

  function connect() {
    if (!sessionId || !token) {
      setStatus('error', 'Missing session');
      showOverlay('Cannot open viewer', 'The viewer URL is missing its session or access token.', false);
      return;
    }
    setStatus('connecting', 'Connecting…');
    showOverlay('Connecting to iPhone…', 'Starting the server-side video decoder and mirror stream.', true);
    try {
      ws = new WebSocket(wsURL());
    } catch (e) {
      scheduleReconnect();
      return;
    }
    ws.binaryType = 'blob';

    ws.onopen = () => {
      attempts = 0;
      setStatus('connecting', 'Waiting for video…');
      sendConfig();
    };
    ws.onmessage = (event) => {
      if (typeof event.data === 'string') {
        try {
          const msg = JSON.parse(event.data);
          if (msg && msg.type === 'stream') {
            streamInfo = msg;
            paintStreamInfo();
          }
        } catch (_) { /* ignore malformed status */ }
        return;
      }
      const size = typeof event.data.size === 'number' ? event.data.size : (event.data.byteLength || 0);
      bytesInWindow += size;
      pendingBlob = event.data;
      if (!decoding) pumpFrames();
    };
    ws.onerror = () => { /* onclose handles state */ };
    ws.onclose = () => {
      ws = null;
      if (closedByUser) return;
      scheduleReconnect();
    };
  }

  function scheduleReconnect() {
    attempts += 1;
    if (attempts > 8) {
      setStatus('error', 'Disconnected');
      showOverlay('Mirror disconnected', 'The stream ended or the phone was disconnected. Close this window and start Mirror again.', false);
      return;
    }
    setStatus('connecting', 'Reconnecting…');
    showOverlay('Reconnecting…', `Attempt ${attempts} of 8`, true);
    setTimeout(connect, 1200);
  }

  function drawFrame(bitmap) {
    const bw = bitmap.width;
    const bh = bitmap.height;
    const rot = ((rotation % 360) + 360) % 360;
    if (rot === 90 || rot === 270) {
      if (canvas.width !== bh || canvas.height !== bw) { canvas.width = bh; canvas.height = bw; }
      ctx.save();
      if (rot === 90) {
        ctx.translate(bh, 0);
        ctx.rotate(Math.PI / 2);
      } else {
        ctx.translate(0, bw);
        ctx.rotate(-Math.PI / 2);
      }
      ctx.drawImage(bitmap, 0, 0);
      ctx.restore();
    } else if (rot === 180) {
      if (canvas.width !== bw || canvas.height !== bh) { canvas.width = bw; canvas.height = bh; }
      ctx.save();
      ctx.translate(bw, bh);
      ctx.rotate(Math.PI);
      ctx.drawImage(bitmap, 0, 0);
      ctx.restore();
    } else {
      if (canvas.width !== bw || canvas.height !== bh) { canvas.width = bw; canvas.height = bh; }
      ctx.drawImage(bitmap, 0, 0);
    }
  }

  async function pumpFrames() {
    decoding = true;
    while (pendingBlob) {
      const blob = pendingBlob;
      pendingBlob = null;
      try {
        const bitmap = await createImageBitmap(blob);
        drawFrame(bitmap);
        bitmap.close();
        const now = performance.now();
        if (lastFrameAt) {
          const instant = 1000 / Math.max(1, now - lastFrameAt);
          fps = fps ? fps * 0.85 + instant * 0.15 : instant;
        }
        lastFrameAt = now;
        if (overlay.classList.contains('show')) hideOverlay();
        paintStatus(false);
      } catch (e) {
        console.warn('frame decode failed', e);
      }
    }
    decoding = false;
  }

  function normalizedPointer(event) {
    const rect = canvas.getBoundingClientRect();
    const dx = Math.min(1, Math.max(0, (event.clientX - rect.left) / Math.max(1, rect.width)));
    const dy = Math.min(1, Math.max(0, (event.clientY - rect.top) / Math.max(1, rect.height)));
    const rot = ((rotation % 360) + 360) % 360;
    // Display-space coordinates -> raw framebuffer coordinates expected by serve-vnc.
    if (rot === 90) return { x: dy, y: 1 - dx };
    if (rot === 180) return { x: 1 - dx, y: 1 - dy };
    if (rot === 270) return { x: 1 - dy, y: dx };
    return { x: dx, y: dy };
  }

  async function pollOrientation() {
    if (!deviceId || !token) return;
    try {
      const res = await fetch(`/api/devices/${encodeURIComponent(deviceId)}/orientation?token=${encodeURIComponent(token)}`, { cache: 'no-store' });
      if (!res.ok) return;
      const data = await res.json();
      const next = Number(data && data.rotation) || 0;
      if (next !== rotation) rotation = next;
    } catch (_) { /* keep previous rotation */ }
  }

  async function startOrientation() {
    try {
      const res = await fetch(`/api/sessions/${encodeURIComponent(sessionId)}?token=${encodeURIComponent(token)}`, { cache: 'no-store' });
      if (res.ok) {
        const sess = await res.json();
        deviceId = (sess && sess.device_id) || '';
      }
    } catch (_) { /* ignore */ }
    pollOrientation();
    if (orientationTimer) clearInterval(orientationTimer);
    orientationTimer = setInterval(pollOrientation, 1500);
  }

  async function loadQualitySetting() {
    if (!qualitySelect) return;
    try {
      const res = await fetch(`/api/settings?token=${encodeURIComponent(token)}`, { cache: 'no-store' });
      if (!res.ok) return;
      const settings = await res.json();
      const value = settings && settings.mirror_quality;
      if (value && PROFILE_LABELS[value]) {
        qualitySelect.value = value;
        sendConfig();
      }
    } catch (_) { /* default to auto */ }
  }

  async function saveQualitySetting(value) {
    try {
      await fetch(`/api/settings?token=${encodeURIComponent(token)}`, {
        method: 'PATCH',
        headers: { 'Content-Type': 'application/json' },
        body: JSON.stringify({ mirror_quality: value }),
      });
    } catch (_) { /* session still applies the profile */ }
  }

  if (qualitySelect) {
    qualitySelect.addEventListener('change', () => {
      const value = qualitySelect.value || 'auto';
      sendConfig();
      saveQualitySetting(value);
      try { qualitySelect.blur(); canvas.focus(); } catch (_) { /* ignore */ }
    });
  }

  function buttonMask(event) {
    if (event.buttons !== undefined && event.buttons !== 0) {
      let mask = 0;
      if (event.buttons & 1) mask |= 1;
      if (event.buttons & 4) mask |= 2;
      if (event.buttons & 2) mask |= 4;
      return mask;
    }
    return event.button === 2 ? 4 : event.button === 1 ? 2 : 1;
  }

  canvas.addEventListener('pointerdown', (event) => {
    if (event.button === 2) { event.preventDefault(); return; }
    canvas.focus();
    pointerDown = true;
    lastButtons = buttonMask(event);
    try { canvas.setPointerCapture(event.pointerId); } catch (_) { /* ignore */ }
    const p = normalizedPointer(event);
    send({ type: 'pointer', x: p.x, y: p.y, buttons: lastButtons });
  });
  canvas.addEventListener('pointermove', (event) => {
    if (!pointerDown) return;
    const p = normalizedPointer(event);
    const buttons = lastButtons || buttonMask(event);
    send({ type: 'pointer', x: p.x, y: p.y, buttons });
  });
  function releasePointer(event) {
    if (!pointerDown) return;
    pointerDown = false;
    const p = normalizedPointer(event);
    send({ type: 'pointer', x: p.x, y: p.y, buttons: 0 });
    lastButtons = 0;
  }
  canvas.addEventListener('pointerup', releasePointer);
  canvas.addEventListener('pointercancel', releasePointer);
  canvas.addEventListener('contextmenu', (event) => {
    event.preventDefault();
    // Right-click maps to Home in pymobiledevice3's serve-vnc.
    const p = normalizedPointer(event);
    send({ type: 'pointer', x: p.x, y: p.y, buttons: 4 });
    send({ type: 'pointer', x: p.x, y: p.y, buttons: 0 });
  });

  const KEYSYMS = {
    Enter: 0xff0d, Backspace: 0xff08, Tab: 0xff09, Escape: 0xff1b,
    Delete: 0xffff, ArrowLeft: 0xff51, ArrowUp: 0xff52, ArrowRight: 0xff53, ArrowDown: 0xff54,
    Home: 0xff50, End: 0xff57, PageUp: 0xff55, PageDown: 0xff56,
    Shift: 0xffe1, Control: 0xffe3, Alt: 0xffe9, Meta: 0xffeb, CapsLock: 0xffe5,
    Insert: 0xff63, PrintScreen: 0xff61, Pause: 0xff13, ContextMenu: 0xff67,
  };

  function keysymFor(event) {
    if (KEYSYMS[event.key] !== undefined) return KEYSYMS[event.key];
    if (event.key.length === 1) {
      const cp = event.key.codePointAt(0);
      if (cp <= 0x7e) return cp;
      return 0x01000000 | cp;
    }
    return 0;
  }

  function shouldSendKey(event) {
    if (event.key === 'F11' || event.key === 'F12' || event.key === 'F5') return false;
    if ((event.metaKey || event.ctrlKey) && ['q', 'w', 'r', 't', 'n', 'l'].includes(String(event.key).toLowerCase())) return false;
    return true;
  }

  window.addEventListener('keydown', (event) => {
    if (!shouldSendKey(event)) return;
    if (event.target && (event.target.tagName === 'INPUT' || event.target.tagName === 'TEXTAREA' || event.target.tagName === 'SELECT')) return;
    const keysym = keysymFor(event);
    if (!keysym) return;
    event.preventDefault();
    send({ type: 'key', keysym, down: true });
  }, { capture: true });
  window.addEventListener('keyup', (event) => {
    if (!shouldSendKey(event)) return;
    if (event.target && (event.target.tagName === 'INPUT' || event.target.tagName === 'TEXTAREA' || event.target.tagName === 'SELECT')) return;
    const keysym = keysymFor(event);
    if (!keysym) return;
    event.preventDefault();
    send({ type: 'key', keysym, down: false });
  }, { capture: true });

  homeBtn.addEventListener('click', () => { send({ type: 'home' }); canvas.focus(); });
  fullscreenBtn.addEventListener('click', () => {
    if (document.fullscreenElement) document.exitFullscreen().catch(() => {});
    else document.documentElement.requestFullscreen().catch(() => {});
  });

  window.addEventListener('resize', () => {
    if (resizeTimer) clearTimeout(resizeTimer);
    resizeTimer = setTimeout(sendConfig, 180);
  });

  document.addEventListener('visibilitychange', () => {
    if (!document.hidden && !ws) {
      attempts = 0;
      connect();
    }
  });

  statsTimer = setInterval(() => {
    const now = performance.now();
    const seconds = Math.max(0.25, (now - bwWindowStart) / 1000);
    const measured = Math.round((bytesInWindow * 8) / seconds / 1000);
    bytesInWindow = 0;
    bwWindowStart = now;
    if (measured > 0 || kbps > 0) {
      kbps = measured;
      paintStatus(false);
    }
    if (ws && ws.readyState === WebSocket.OPEN) {
      send({ type: 'stats', kbps: measured, fps: Math.round(fps) });
    }
  }, 1000);

  window.addEventListener('beforeunload', () => {
    closedByUser = true;
    if (orientationTimer) clearInterval(orientationTimer);
    if (statsTimer) clearInterval(statsTimer);
    if (resizeTimer) clearTimeout(resizeTimer);
    if (ws) { try { ws.close(); } catch (_) { /* ignore */ } }
  });

  deviceSub.textContent = 'Server-side decode · works without HEVC';
  loadQualitySetting();
  startOrientation();
  connect();
})();
