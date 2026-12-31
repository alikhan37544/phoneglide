/* PhoneGlide native iOS mirror viewer.
 * Connects to the local daemon's WebSocket bridge (server-side VNC/libav
 * decode, scaled JPEG frames) so no browser HEVC/WebCodecs support is required.
 * The server adapts JPEG quality to the measured link and encodes at the
 * resolution requested by the viewer, so Fit, zoom, and 1:1 native stay crisp.
 */
(function () {
  'use strict';

  const params = new URLSearchParams(location.search);
  const hashParams = new URLSearchParams(String(location.hash || '').replace(/^#/, ''));
  const sessionId = params.get('session') || '';
  let token = params.get('token') || hashParams.get('token') || '';
  if (params.has('token') || hashParams.has('token')) {
    if (token) { try { sessionStorage.setItem('pg_token', token); } catch (_) { /* ignore */ } }
    params.delete('token');
    const qs = params.toString();
    history.replaceState(null, '', location.pathname + (qs ? '?' + qs : ''));
  } else {
    try { token = sessionStorage.getItem('pg_token') || ''; } catch (_) { token = ''; }
  }

  const canvas = document.getElementById('screen');
  const ctx = canvas.getContext('2d', { alpha: false });
  const stage = document.getElementById('stage');
  const frameEl = document.getElementById('frame');
  const overlay = document.getElementById('overlay');
  const overlaySpinner = document.getElementById('overlay-spinner');
  const overlayTitle = document.getElementById('overlay-title');
  const overlayText = document.getElementById('overlay-text');
  const statusEl = document.getElementById('status');
  const statusText = document.getElementById('status-text');
  const statusLive = document.getElementById('status-live');
  const deviceSub = document.getElementById('device-sub');
  const homeBtn = document.getElementById('home-btn');
  const fullscreenBtn = document.getElementById('fullscreen-btn');
  const qualitySelect = document.getElementById('quality');
  const zoomOutBtn = document.getElementById('zoom-out-btn');
  const zoomInBtn = document.getElementById('zoom-in-btn');
  const zoomLabel = document.getElementById('zoom-label');
  const fitBtn = document.getElementById('fit-btn');
  const nativeBtn = document.getElementById('native-btn');
  const rotateBtn = document.getElementById('rotate-btn');

  const PROFILE_LABELS = {
    auto: 'Adaptive',
    high_fps: 'High FPS',
    balanced: 'Balanced',
    sharp: 'Sharp',
    data_saver: 'Data saver',
  };

  let ws = null;
  let reconnectTimer = null;
  let openedAt = 0;
  let resizeRaf = 0;
  let pointerRaf = 0;
  let pendingPointer = null;
  let attempts = 0;
  let closedByUser = false;
  let decoding = false;
  let pendingBlob = null;
  let lastButtons = 0;
  let pointerDown = false;
  let lastFrameAt = 0;
  let fps = 0;
  let deviceId = '';
  let orientationTimer = null;
  let statsTimer = null;
  let configTimer = null;
  let bytesInWindow = 0;
  let bwWindowStart = performance.now();
  let kbps = 0;
  let streamInfo = null;
  let lastStatusPaint = 0;

  // View state. Native dimensions are the phone's real framebuffer size.
  let autoRotation = 0;
  let manualRotation = null; // null = follow phone orientation
  let rotation = 0;
  let preRotated = false;
  let nativeW = 1125;
  let nativeH = 2436;
  let viewMode = 'fit'; // fit | zoom | native
  let zoom = 1; // multiplier of Fit when viewMode === 'zoom'
  let currentBitmap = null;
  let lastConfigJSON = '';

  function normRot(value) {
    return ((Math.round(value / 90) * 90) % 360 + 360) % 360;
  }

  function autoBaseRotation() {
    // macOS serve-vnc pre-rotates frames to upright; Linux/Windows send raw
    // framebuffer frames and the viewer applies autoRotation itself.
    return preRotated ? 0 : normRot(autoRotation);
  }

  function effectiveRotation() {
    return manualRotation !== null ? normRot(manualRotation) : autoBaseRotation();
  }

  function rotatedNative() {
    return (rotation === 90 || rotation === 270) ? { w: nativeH, h: nativeW } : { w: nativeW, h: nativeH };
  }

  function setStatus(state, text) {
    const changed = statusEl.dataset.state !== state;
    statusEl.dataset.state = state;
    if (statusText.textContent !== text) statusText.textContent = text;
    if (changed && statusLive) statusLive.textContent = `${state === 'connected' ? 'Connected' : text}`;
  }

  function showOverlay(title, text, spinner) {
    overlayTitle.textContent = title;
    overlayText.textContent = text || '';
    overlaySpinner.style.display = spinner ? '' : 'none';
    overlay.classList.add('show');
    overlay.setAttribute('aria-hidden', 'false');
  }

  function hideOverlay() {
    overlay.classList.remove('show');
    overlay.setAttribute('aria-hidden', 'true');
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

  function applyStreamInfo(info) {
    if (!info) return;
    const dims = info.width && info.height ? `${info.width}×${info.height}` : '';
    const cap = info.fps_cap ? ` · ${info.fps_cap} fps cap` : '';
    const label = PROFILE_LABELS[info.profile] || 'Adaptive';
    deviceSub.textContent = [dims, 'native'].filter(Boolean).join(' · ') + cap;
    deviceSub.title = `${label} · native ${nativeW}×${nativeH} · encoded ${info.width}×${info.height} · JPEG quality ${info.quality}`;
  }
  function paintStreamInfo() {
    applyStreamInfo(streamInfo);
  }

  function wsURL() {
    const scheme = location.protocol === 'https:' ? 'wss:' : 'ws:';
    return `${scheme}//${location.host}/api/ios-viewer/${encodeURIComponent(sessionId)}/ws?token=${encodeURIComponent(token)}`;
  }

  function send(obj) {
    if (!ws || ws.readyState !== WebSocket.OPEN) return;
    try { ws.send(JSON.stringify(obj)); } catch (_) { /* ignore */ }
  }

  function stageAvail() {
    const cs = getComputedStyle(stage);
    const fs = getComputedStyle(frameEl);
    const px = v => parseFloat(v) || 0;
    const padX = px(cs.paddingLeft) + px(cs.paddingRight) + px(fs.paddingLeft) + px(fs.paddingRight) + px(fs.borderLeftWidth) + px(fs.borderRightWidth);
    const padY = px(cs.paddingTop) + px(cs.paddingBottom) + px(fs.paddingTop) + px(fs.paddingBottom) + px(fs.borderTopWidth) + px(fs.borderBottomWidth);
    return {
      availW: Math.max(120, stage.clientWidth - padX),
      availH: Math.max(120, stage.clientHeight - padY),
    };
  }

  function computeLayout() {
    const dpr = Math.min(window.devicePixelRatio || 1, 2);
    const { availW, availH } = stageAvail();
    const rn = rotatedNative();
    const fitScale = Math.min(availW / Math.max(1, rn.w), availH / Math.max(1, rn.h));
    const nativeMax = Math.max(nativeW, nativeH);

    if (viewMode === 'native') {
      return {
        cssW: Math.max(80, rn.w / dpr),
        cssH: Math.max(80, rn.h / dpr),
        requestMax: nativeMax,
        forceMax: nativeMax,
        dpr,
      };
    }
    const factor = viewMode === 'zoom' ? zoom : 1;
    const cssW = Math.max(80, rn.w * fitScale * factor);
    const cssH = Math.max(80, rn.h * fitScale * factor);
    const requestMax = Math.min(nativeMax, Math.max(360, Math.round(Math.max(cssW, cssH) * dpr)));
    return { cssW, cssH, requestMax, forceMax: 0, dpr };
  }

  function updateZoomChrome(layoutOpt) {
    zoomLabel.textContent = viewMode === 'fit' ? 'Fit' : viewMode === 'native' ? '1:1' : `${Math.round(zoom * 100)}%`;
    fitBtn.classList.toggle('active', viewMode === 'fit');
    nativeBtn.classList.toggle('active', viewMode === 'native');
    fitBtn.setAttribute('aria-pressed', viewMode === 'fit' ? 'true' : 'false');
    nativeBtn.setAttribute('aria-pressed', viewMode === 'native' ? 'true' : 'false');
    const layout = layoutOpt || computeLayout();
    zoomLabel.title = `Displayed ${Math.round(layout.cssW)}×${Math.round(layout.cssH)} CSS px · native ${nativeW}×${nativeH}`;
  }

  function sendConfigNow() {
    if (!ws || ws.readyState !== WebSocket.OPEN) return;
    const layout = computeLayout();
    const payload = {
      type: 'config',
      profile: (qualitySelect && qualitySelect.value) || 'auto',
      viewport: layout.forceMax > 0 ? layout.forceMax : layout.requestMax,
      max_dim: layout.forceMax,
    };
    const key = JSON.stringify(payload);
    if (key === lastConfigJSON) return;
    lastConfigJSON = key;
    send(payload);
  }

  function scheduleConfig() {
    if (configTimer) clearTimeout(configTimer);
    configTimer = setTimeout(() => { configTimer = null; sendConfigNow(); }, 120);
  }

  function layoutCanvas(redraw) {
    if (redraw && currentBitmap) drawCurrent();
    const layout = computeLayout();
    const w = `${layout.cssW}px`;
    const h = `${layout.cssH}px`;
    if (canvas.style.width !== w) canvas.style.width = w;
    if (canvas.style.height !== h) canvas.style.height = h;
    updateZoomChrome(layout);
    scheduleConfig();
  }

  function connect() {
    if (!sessionId || !token) {
      setStatus('error', 'Missing session');
      showOverlay('Cannot open viewer', 'The viewer URL is missing its session or access token.', false);
      return;
    }
    if (reconnectTimer) { clearTimeout(reconnectTimer); reconnectTimer = null; }
    if (ws) {
      const old = ws;
      ws = null;
      try { old.close(); } catch (_) { /* ignore */ }
    }
    setStatus('connecting', 'Connecting…');
    showOverlay('Connecting to iPhone…', 'Starting the server-side video decoder and mirror stream.', true);
    let socket;
    try {
      socket = new WebSocket(wsURL());
    } catch (e) {
      scheduleReconnect();
      return;
    }
    ws = socket;
    socket.binaryType = 'blob';

    socket.onopen = () => {
      if (ws !== socket) return;
      openedAt = performance.now();
      setStatus('connecting', 'Waiting for video…');
      lastConfigJSON = '';
      sendConfigNow();
    };
    socket.onmessage = (event) => {
      if (ws !== socket) return;
      if (document.hidden) return;
      if (typeof event.data === 'string') {
        try {
          const msg = JSON.parse(event.data);
          if (msg && msg.type === 'stream') {
            const hadNative = streamInfo && streamInfo.native_width === msg.native_width && streamInfo.native_height === msg.native_height;
            const hadPre = preRotated;
            streamInfo = msg;
            preRotated = Boolean(msg.pre_rotated);
            const nw = Number(msg.native_width) || 0;
            const nh = Number(msg.native_height) || 0;
            const dimsChanged = nw > 0 && nh > 0 && (nw !== nativeW || nh !== nativeH);
            if (dimsChanged) {
              nativeW = nw;
              nativeH = nh;
            }
            if (manualRotation !== null && manualRotation === autoBaseRotation()) manualRotation = null;
            const nextRotation = effectiveRotation();
            if (dimsChanged || preRotated !== hadPre || nextRotation !== rotation) {
              rotation = nextRotation;
              layoutCanvas(true);
            } else if (!hadNative) {
              updateZoomChrome();
            }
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
    socket.onerror = () => { /* onclose handles state */ };
    socket.onclose = () => {
      if (ws !== socket) return;
      ws = null;
      if (closedByUser) return;
      if (openedAt && performance.now() - openedAt > 2500) attempts = 0;
      scheduleReconnect();
    };
  }

  function scheduleReconnect() {
    if (reconnectTimer || closedByUser) return;
    attempts += 1;
    if (attempts > 8) {
      setStatus('error', 'Disconnected');
      showOverlay('Mirror disconnected', 'The stream ended or the phone was disconnected. Close this window and start Mirror again.', false);
      return;
    }
    setStatus('connecting', 'Reconnecting…');
    showOverlay('Reconnecting…', `Attempt ${attempts} of 8`, true);
    reconnectTimer = setTimeout(() => { reconnectTimer = null; if (!document.hidden) connect(); }, Math.min(6000, 900 + attempts * 400));
  }

  // Draw the current decoded bitmap into the canvas using the active rotation.
  // The canvas backing store always holds the upright (rotated) frame; CSS
  // size is controlled separately by layoutCanvas() so the view can scale up,
  // zoom, or show 1:1 native pixels without being tied to the encoded size.
  function drawCurrent() {
    const bitmap = currentBitmap;
    if (!bitmap) return;
    const bw = bitmap.width;
    const bh = bitmap.height;
    const rot = rotation;
    const swap = rot === 90 || rot === 270;
    const outW = swap ? bh : bw;
    const outH = swap ? bw : bh;
    if (canvas.width !== outW || canvas.height !== outH) {
      canvas.width = outW;
      canvas.height = outH;
    }
    ctx.save();
    ctx.setTransform(1, 0, 0, 1, 0, 0);
    if (rot === 90) {
      ctx.translate(outW, 0);
      ctx.rotate(Math.PI / 2);
    } else if (rot === 180) {
      ctx.translate(outW, outH);
      ctx.rotate(Math.PI);
    } else if (rot === 270) {
      ctx.translate(0, outH);
      ctx.rotate(-Math.PI / 2);
    }
    ctx.drawImage(bitmap, 0, 0);
    ctx.restore();
  }

  async function pumpFrames() {
    decoding = true;
    while (pendingBlob && !document.hidden) {
      const blob = pendingBlob;
      pendingBlob = null;
      try {
        const bitmap = await createImageBitmap(blob);
        if (currentBitmap) currentBitmap.close();
        currentBitmap = bitmap;
        const prevW = canvas.width;
        const prevH = canvas.height;
        drawCurrent();
        if (canvas.width !== prevW || canvas.height !== prevH) layoutCanvas(false);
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
    // Display-space coordinates -> upright frame coordinates expected by
    // serve-vnc. Only the manual rotate offset is undone here: serve-vnc
    // itself maps upright frame coordinates to device display coordinates
    // using the phone's orientation (including on Linux where the RFB frame
    // is still raw, which is why sending raw coordinates broke rotated input).
    // Pointer offset between the upright frame and what is on screen. On
    // Linux/Windows the RFB frame is raw, so subtract the phone orientation
    // that serve-vnc will apply itself when converting to touch coordinates.
    const off = preRotated ? rotation : normRot(rotation - autoRotation);
    if (off === 90) return { x: dy, y: 1 - dx };
    if (off === 180) return { x: 1 - dx, y: 1 - dy };
    if (off === 270) return { x: 1 - dy, y: dx };
    return { x: dx, y: dy };
  }

  async function pollOrientation() {
    if (!deviceId || !token || document.hidden) return;
    try {
      const res = await fetch(`/api/devices/${encodeURIComponent(deviceId)}/orientation`, { cache: 'no-store', headers: { 'X-PhoneGlide-Token': token } });
      if (!res.ok) return;
      const data = await res.json();
      const next = normRot(Number(data && data.rotation) || 0);
      if (next !== autoRotation) {
        autoRotation = next;
        if (manualRotation !== null && manualRotation === autoBaseRotation()) manualRotation = null;
        const nextRotation = effectiveRotation();
        if (nextRotation !== rotation) {
          rotation = nextRotation;
          if (currentBitmap) drawCurrent();
          layoutCanvas(false);
        }
      }
    } catch (_) { /* keep previous rotation */ }
  }

  async function startOrientation() {
    try {
      const res = await fetch(`/api/sessions/${encodeURIComponent(sessionId)}`, { cache: 'no-store', headers: { 'X-PhoneGlide-Token': token } });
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
      const res = await fetch('/api/settings', { cache: 'no-store', headers: { 'X-PhoneGlide-Token': token } });
      if (!res.ok) return;
      const settings = await res.json();
      const value = settings && settings.mirror_quality;
      if (value && PROFILE_LABELS[value]) {
        qualitySelect.value = value;
        qualitySelect.dataset.saved = value;
        sendConfigNow();
      }
    } catch (_) { /* default to auto */ }
  }

  async function saveQualitySetting(value) {
    const previous = qualitySelect ? qualitySelect.dataset.saved || 'auto' : 'auto';
    try {
      const res = await fetch('/api/settings', {
        method: 'PATCH',
        headers: { 'Content-Type': 'application/json', 'X-PhoneGlide-Token': token },
        body: JSON.stringify({ mirror_quality: value }),
      });
      if (!res.ok) throw new Error('settings rejected');
      if (qualitySelect) qualitySelect.dataset.saved = value;
    } catch (_) {
      if (qualitySelect) {
        qualitySelect.value = previous;
        sendConfigNow();
      }
    }
  }

  if (qualitySelect) {
    qualitySelect.addEventListener('change', () => {
      const value = qualitySelect.value || 'auto';
      sendConfigNow();
      saveQualitySetting(value);
    });
  }

  function setViewMode(mode) {
    viewMode = mode;
    if (mode !== 'zoom') zoom = 1;
    layoutCanvas(true);
  }

  function zoomStep(direction) {
    const dpr = Math.min(window.devicePixelRatio || 1, 2);
    const rn = rotatedNative();
    const { availW, availH } = stageAvail();
    const fitScale = Math.min(availW / Math.max(1, rn.w), availH / Math.max(1, rn.h));
    let currentZoom = 1;
    if (viewMode === 'zoom') {
      currentZoom = zoom;
    } else if (viewMode === 'native') {
      // Native CSS max is max(rn)/dpr; fit CSS max is max(rn)*fitScale.
      currentZoom = 1 / Math.max(0.05, dpr * fitScale);
    }
    const next = Math.max(0.25, Math.min(4, currentZoom * (direction > 0 ? 1.25 : 0.8)));
    viewMode = 'zoom';
    zoom = next;
    layoutCanvas(true);
  }

  fitBtn.addEventListener('click', () => { setViewMode('fit'); try { canvas.focus({ preventScroll: true }); } catch (_) { /* ignore */ } });
  nativeBtn.addEventListener('click', () => { setViewMode('native'); try { canvas.focus({ preventScroll: true }); } catch (_) { /* ignore */ } });
  zoomInBtn.addEventListener('click', () => { zoomStep(1); try { canvas.focus({ preventScroll: true }); } catch (_) { /* ignore */ } });
  zoomOutBtn.addEventListener('click', () => { zoomStep(-1); try { canvas.focus({ preventScroll: true }); } catch (_) { /* ignore */ } });
  rotateBtn.addEventListener('click', () => {
    const base = autoBaseRotation();
    const next = normRot(rotation + 90);
    // Cycling back to the phone's own orientation resumes auto-rotation.
    manualRotation = next === base ? null : next;
    rotation = next;
    if (currentBitmap) drawCurrent();
    layoutCanvas(false);
    try { canvas.focus({ preventScroll: true }); } catch (_) { /* ignore */ }
  });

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
  function sendPointer(event) {
    const p = normalizedPointer(event);
    const buttons = lastButtons || buttonMask(event);
    send({ type: 'pointer', x: p.x, y: p.y, buttons });
  }
  canvas.addEventListener('pointermove', (event) => {
    if (!pointerDown) return;
    pendingPointer = event;
    if (pointerRaf) return;
    pointerRaf = requestAnimationFrame(() => {
      pointerRaf = 0;
      const latest = pendingPointer;
      pendingPointer = null;
      if (latest && pointerDown) sendPointer(latest);
    });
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
    if ((event.metaKey || event.ctrlKey) && ['q', 'w', 'r', 't', 'n', 'l', 'f', 'p', 's', 'a', 'c', 'v', 'x', 'z', 'y'].includes(String(event.key).toLowerCase())) return false;
    return true;
  }

  function ignoreKeyTarget(target) {
    if (!target) return false;
    const tag = String(target.tagName || '').toUpperCase();
    return tag === 'INPUT' || tag === 'TEXTAREA' || tag === 'SELECT' || tag === 'BUTTON' || tag === 'A' || target.isContentEditable;
  }

  window.addEventListener('keydown', (event) => {
    if (event.key === 'Escape' && window.parent !== window) {
      event.preventDefault();
      event.stopPropagation();
      try { window.parent.postMessage({ type: 'pg-close-overlay' }, location.origin); } catch (_) { /* ignore */ }
      return;
    }
    if (!shouldSendKey(event) || event.key === 'Tab') return;
    if (ignoreKeyTarget(event.target)) return;
    const keysym = keysymFor(event);
    if (!keysym) return;
    event.preventDefault();
    send({ type: 'key', keysym, down: true });
  }, { capture: true });
  window.addEventListener('keyup', (event) => {
    if (!shouldSendKey(event) || event.key === 'Tab') return;
    if (ignoreKeyTarget(event.target)) return;
    const keysym = keysymFor(event);
    if (!keysym) return;
    event.preventDefault();
    send({ type: 'key', keysym, down: false });
  }, { capture: true });

  homeBtn.addEventListener('click', () => { send({ type: 'home' }); try { canvas.focus({ preventScroll: true }); } catch (_) { /* ignore */ } });
  fullscreenBtn.addEventListener('click', () => {
    if (document.fullscreenElement) document.exitFullscreen().catch(() => {});
    else document.documentElement.requestFullscreen().catch(() => {});
    try { canvas.focus({ preventScroll: true }); } catch (_) { /* ignore */ }
  });

  window.addEventListener('resize', () => {
    if (resizeRaf) return;
    resizeRaf = requestAnimationFrame(() => { resizeRaf = 0; layoutCanvas(false); });
  });

  document.addEventListener('visibilitychange', () => {
    if (document.hidden) {
      pendingBlob = null;
      if (reconnectTimer) { clearTimeout(reconnectTimer); reconnectTimer = null; }
      /* Close the socket while hidden so the daemon stops decoding/encoding frames. */
      if (ws) {
        const old = ws;
        ws = null;
        try { old.close(); } catch (_) { /* ignore */ }
      }
      return;
    }
    if (!ws && !reconnectTimer) connect();
    pollOrientation();
    if (ws && ws.readyState === WebSocket.OPEN) { lastConfigJSON = ''; sendConfigNow(); }
  });

  function applyThemePref(pref) {
    let resolved = pref || 'apple';
    if (resolved === 'auto') resolved = window.matchMedia && window.matchMedia('(prefers-color-scheme: dark)').matches ? 'midnight' : 'apple';
    if (['apple', 'midnight', 'aurora', 'ember', 'playful'].indexOf(resolved) === -1) resolved = 'apple';
    document.documentElement.dataset.theme = resolved;
    document.documentElement.dataset.themePref = pref || 'apple';
    const colors = { apple: '#f5f5f2', midnight: '#08090b', aurora: '#060814', ember: '#100807', playful: '#ffd23f' };
    const meta = document.querySelector('meta[name="theme-color"]');
    if (meta) meta.setAttribute('content', colors[resolved] || '#f5f5f2');
  }
  window.addEventListener('storage', (event) => {
    if (event.key === 'pg_theme') applyThemePref(event.newValue || 'apple');
  });
  try {
    const schemeQuery = window.matchMedia('(prefers-color-scheme: dark)');
    const onScheme = () => { try { if ((localStorage.getItem('pg_theme') || 'apple') === 'auto') applyThemePref('auto'); } catch (_) { /* ignore */ } };
    if (schemeQuery.addEventListener) schemeQuery.addEventListener('change', onScheme);
    else if (schemeQuery.addListener) schemeQuery.addListener(onScheme);
  } catch (_) { /* ignore */ }

  statsTimer = setInterval(() => {
    if (document.hidden) return;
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
    if (reconnectTimer) clearTimeout(reconnectTimer);
    if (resizeRaf) cancelAnimationFrame(resizeRaf);
    if (pointerRaf) cancelAnimationFrame(pointerRaf);
    if (orientationTimer) clearInterval(orientationTimer);
    if (statsTimer) clearInterval(statsTimer);
    if (configTimer) clearTimeout(configTimer);
    if (currentBitmap) { try { currentBitmap.close(); } catch (_) { /* ignore */ } }
    if (ws) { try { ws.close(); } catch (_) { /* ignore */ } }
  });

  deviceSub.textContent = 'Server-side decode · works without HEVC';
  rotation = effectiveRotation();
  layoutCanvas(false);
  loadQualitySetting();
  startOrientation();
  connect();
})();
