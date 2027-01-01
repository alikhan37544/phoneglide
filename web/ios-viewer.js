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
  const sessionId = params.get('session') || hashParams.get('session') || '';
  let token = params.get('token') || hashParams.get('token') || '';
  let bootstrapTicket = hashParams.get('bootstrap') || params.get('bootstrap') || hashParams.get('ticket') || params.get('ticket') || '';
  const hadAuthParams = params.has('token') || hashParams.has('token') ||
    params.has('bootstrap') || hashParams.has('bootstrap') ||
    params.has('ticket') || hashParams.has('ticket');
  if (hadAuthParams) {
    params.delete('token');
    params.delete('bootstrap');
    params.delete('ticket');
    hashParams.delete('token');
    hashParams.delete('bootstrap');
    hashParams.delete('ticket');
    const qs = params.toString();
    const hs = hashParams.toString();
    const cleanURL = location.pathname + (qs ? '?' + qs : '') + (hs ? '#' + hs : '');
    try { history.replaceState(null, '', cleanURL); } catch (_) { /* ignore */ }
  }

  function storeToken(value) {
    token = value || '';
    if (token) {
      try { sessionStorage.setItem('pg_token', token); } catch (_) { /* ignore */ }
    }
  }

  if (token) storeToken(token);
  else if (!bootstrapTicket) {
    try { token = sessionStorage.getItem('pg_token') || ''; } catch (_) { token = ''; }
  }

  const canvas = document.getElementById('screen');
  const ctx = canvas.getContext('2d', { alpha: false });
  const stage = document.getElementById('stage');
  const frameEl = document.getElementById('frame');
  const keyCapture = document.getElementById('key-capture');
  const overlay = document.getElementById('overlay');
  const overlaySpinner = document.getElementById('overlay-spinner');
  const overlayTitle = document.getElementById('overlay-title');
  const overlayText = document.getElementById('overlay-text');
  const overlayActions = document.getElementById('overlay-actions');
  const overlayReconnect = document.getElementById('overlay-reconnect');
  const overlayClose = document.getElementById('overlay-close');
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

  const MAX_RECONNECT_ATTEMPTS = 8;
  const BASE_RETRY_MS = 600;
  const MAX_RETRY_MS = 15000;
  const FETCH_TIMEOUT_MS = 5000;
  const PROBE_TIMEOUT_MS = 4000;

  let ws = null;
  let reconnectTimer = null;
  let attempts = 0;
  let closedByUser = false;
  let fatalError = false;
  let initialized = false;
  let connectSeq = 0;
  let connectPendingSeq = 0;
  let ticketAbort = null;
  let probeAbort = null;
  let ticketEndpointSupported = null; // null unknown, true supported, false 404
  let bootstrapPromise = null;
  let resizeRaf = 0;
  let pointerRaf = 0;
  let pendingPointer = null;
  let decoding = false;
  let pendingBlob = null;
  let lastButtons = 0;
  let pointerDown = false;
  let activePointerId = null;
  let lastPointer = { x: 0.5, y: 0.5 };
  let lastFrameAt = 0;
  let fps = 0;
  let deviceId = '';
  let orientationTimer = null;
  let orientationInFlight = false;
  let orientationSeq = 0;
  let orientationAbort = null;
  let orientationStarted = false;
  let statsTimer = null;
  let configTimer = null;
  let resizeObserver = null;
  let dprMedia = null;
  let watchedDpr = 0;
  let bytesInWindow = 0;
  let bwWindowStart = performance.now();
  let kbps = 0;
  let streamInfo = null;
  let lastStatusPaint = 0;

  const heldKeys = new Set();
  let composing = false;
  let deadPending = false;
  let lastCompositionAt = 0;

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

  function getDpr() {
    return window.devicePixelRatio || 1;
  }

  function setStatus(state, text) {
    const changed = statusEl.dataset.state !== state;
    statusEl.dataset.state = state;
    if (statusText.textContent !== text) statusText.textContent = text;
    if (changed && statusLive) statusLive.textContent = `${state === 'connected' ? 'Connected' : text}`;
  }

  function showOverlay(title, text, spinner, opts) {
    const options = opts || {};
    overlayTitle.textContent = title;
    overlayText.textContent = text || '';
    overlaySpinner.style.display = spinner ? '' : 'none';
    const isAlert = Boolean(options.alert);
    overlay.setAttribute('role', isAlert ? 'alert' : 'status');
    overlay.setAttribute('aria-live', isAlert ? 'assertive' : 'polite');
    overlay.setAttribute('aria-busy', spinner ? 'true' : 'false');
    const showActions = Boolean(options.actions);
    if (overlayActions) {
      overlayActions.hidden = !showActions;
      if (overlayReconnect) overlayReconnect.hidden = !showActions || options.reconnect === false;
      if (overlayClose) overlayClose.hidden = !showActions || options.close === false;
    }
    overlay.classList.add('show');
    overlay.setAttribute('aria-hidden', 'false');
  }

  function hideOverlay() {
    overlay.classList.remove('show');
    overlay.setAttribute('aria-hidden', 'true');
    overlay.setAttribute('aria-busy', 'false');
    if (overlayActions) overlayActions.hidden = true;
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

  function wsURLBase() {
    const scheme = location.protocol === 'https:' ? 'wss:' : 'ws:';
    return `${scheme}//${location.host}/api/ios-viewer/${encodeURIComponent(sessionId)}/ws`;
  }

  function wsURLWithToken() {
    return `${wsURLBase()}?token=${encodeURIComponent(token)}`;
  }

  function wsURLWithTicket(ticket) {
    return `${wsURLBase()}?ticket=${encodeURIComponent(ticket)}`;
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
    const dpr = getDpr();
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
    zoomLabel.title = `Displayed ${Math.round(layout.cssW)}×${Math.round(layout.cssH)} CSS px · native ${nativeW}×${nativeH} · ${layout.dpr}x DPR`;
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

  function scheduleRelayout() {
    if (resizeRaf) return;
    resizeRaf = requestAnimationFrame(() => {
      resizeRaf = 0;
      layoutCanvas(false);
    });
  }

  function removeDprWatcher() {
    if (!dprMedia) return;
    if (dprMedia.removeEventListener) dprMedia.removeEventListener('change', handleDprChange);
    else if (dprMedia.removeListener) dprMedia.removeListener(handleDprChange);
    dprMedia = null;
  }

  function handleDprChange() {
    watchDpr();
    scheduleRelayout();
  }

  function watchDpr() {
    removeDprWatcher();
    if (!window.matchMedia) return;
    const dpr = getDpr();
    watchedDpr = dpr;
    try { dprMedia = window.matchMedia(`(resolution: ${dpr}dppx)`); } catch (_) { dprMedia = null; return; }
    if (!dprMedia) return;
    if (dprMedia.addEventListener) dprMedia.addEventListener('change', handleDprChange);
    else if (dprMedia.addListener) dprMedia.addListener(handleDprChange);
  }

  function maybeWatchDpr() {
    if (Math.abs(getDpr() - watchedDpr) > 0.001) {
      watchDpr();
      scheduleRelayout();
    }
  }

  // ---------------------------------------------------------------------------
  // Auth bootstrap (fragment/query token or one-time bootstrap ticket)
  // ---------------------------------------------------------------------------

  function acquireToken() {
    if (token) return Promise.resolve(true);
    if (bootstrapPromise) return bootstrapPromise;
    bootstrapPromise = (async () => {
      if (bootstrapTicket) {
        try {
          const res = await fetch('/api/bootstrap', {
            method: 'POST',
            cache: 'no-store',
            headers: { 'Content-Type': 'application/json' },
            body: JSON.stringify({ ticket: bootstrapTicket }),
          });
          if (res.ok) {
            const data = await res.json();
            if (data && typeof data.token === 'string' && data.token) {
              bootstrapTicket = '';
              storeToken(data.token);
              return true;
            }
          }
        } catch (_) { /* fall back to an existing session token */ }
      }
      if (!token) {
        try { token = sessionStorage.getItem('pg_token') || ''; } catch (_) { token = ''; }
      }
      return Boolean(token);
    })().finally(() => { bootstrapPromise = null; });
    return bootstrapPromise;
  }

  // ---------------------------------------------------------------------------
  // Connection lifecycle, retries, and error classification
  // ---------------------------------------------------------------------------

  function clearReconnectTimer() {
    if (reconnectTimer) {
      clearTimeout(reconnectTimer);
      reconnectTimer = null;
    }
  }

  function abortInFlightRequests() {
    if (ticketAbort) {
      try { ticketAbort.abort(); } catch (_) { /* ignore */ }
      ticketAbort = null;
    }
    if (probeAbort) {
      try { probeAbort.abort(); } catch (_) { /* ignore */ }
      probeAbort = null;
    }
  }

  async function requestWsTicket() {
    const ctrl = new AbortController();
    ticketAbort = ctrl;
    const timer = setTimeout(() => { try { ctrl.abort(); } catch (_) { /* ignore */ } }, FETCH_TIMEOUT_MS);
    try {
      const res = await fetch('/api/tickets', {
        method: 'POST',
        cache: 'no-store',
        signal: ctrl.signal,
        headers: { 'Content-Type': 'application/json', 'X-PhoneGlide-Token': token },
        body: JSON.stringify({
          kind: 'ios-viewer',
          purpose: 'ios-viewer',
          scope: 'ios-viewer',
          session: sessionId,
          session_id: sessionId,
          id: sessionId,
        }),
      });
      if (res.status === 404) return { kind: 'unsupported' };
      if (res.status === 401 || res.status === 403) return { kind: 'auth' };
      if (!res.ok) return { kind: 'error' };
      let data = null;
      try { data = await res.json(); } catch (_) { data = null; }
      const ticket = data && (typeof data.ticket === 'string' ? data.ticket
        : (typeof data.id === 'string' ? data.id : ''));
      if (!ticket) return { kind: 'error' };
      return { kind: 'ticket', ticket };
    } catch (_) {
      return { kind: 'error' };
    } finally {
      clearTimeout(timer);
      if (ticketAbort === ctrl) ticketAbort = null;
    }
  }

  async function probeSession() {
    const ctrl = new AbortController();
    probeAbort = ctrl;
    const timer = setTimeout(() => { try { ctrl.abort(); } catch (_) { /* ignore */ } }, PROBE_TIMEOUT_MS);
    try {
      const res = await fetch(`/api/sessions/${encodeURIComponent(sessionId)}`, {
        cache: 'no-store',
        signal: ctrl.signal,
        headers: { 'X-PhoneGlide-Token': token },
      });
      if (res.status === 401) return { kind: 'auth' };
      if (res.status === 404) return { kind: 'session' };
      if (!res.ok) return { kind: 'unknown' };
      let sess = null;
      try { sess = await res.json(); } catch (_) { sess = null; }
      if (sess && (sess.state === 'exited' || sess.state === 'error')) {
        return { kind: 'ended', session: sess };
      }
      return { kind: 'ok' };
    } catch (_) {
      return { kind: 'unknown' };
    } finally {
      clearTimeout(timer);
      if (probeAbort === ctrl) probeAbort = null;
    }
  }

  function showTerminalError(title, text, statusLabel, opts) {
    const options = opts || {};
    fatalError = true;
    clearReconnectTimer();
    setStatus('error', statusLabel || 'Disconnected');
    showOverlay(title, text, false, {
      actions: true,
      alert: true,
      reconnect: options.reconnect !== false,
      close: options.close !== false,
    });
  }

  function showTokenRequired() {
    showTerminalError(
      'Access token required',
      'The viewer could not obtain a valid PhoneGlide access token. Reopen iPhone Mirror from PhoneGlide, or choose Reconnect to try again.',
      'Token required',
      { close: true }
    );
  }

  async function handleSocketClosed(seq) {
    if (closedByUser || fatalError || document.hidden) return;
    setStatus('connecting', 'Reconnecting…');
    showOverlay('Reconnecting…', 'Checking the mirror session…', true);
    const result = await probeSession();
    if (seq !== connectSeq || closedByUser || fatalError || document.hidden) return;
    if (result.kind === 'auth') {
      showTerminalError(
        'Access token rejected',
        'The daemon rejected this viewer token (HTTP 401). Reopen the viewer from PhoneGlide with a fresh token, then choose Reconnect.',
        'Auth error',
        { close: true }
      );
      return;
    }
    if (result.kind === 'session') {
      showTerminalError(
        'Mirror session not found',
        'This mirror session ended or was not found (HTTP 404). Start iPhone Mirror again from PhoneGlide, then choose Reconnect if needed.',
        'Session ended',
        { close: true }
      );
      return;
    }
    if (result.kind === 'ended') {
      const detail = result.session && result.session.error ? `: ${result.session.error}` : '.';
      showTerminalError(
        'Mirror ended',
        `The phone stream has ended${detail} Start Mirror again from PhoneGlide, or choose Reconnect if the session is still running.`,
        'Ended',
        { close: true }
      );
      return;
    }
    scheduleReconnect();
  }

  function scheduleReconnect() {
    if (reconnectTimer || closedByUser || fatalError || document.hidden) return;
    attempts += 1;
    if (attempts > MAX_RECONNECT_ATTEMPTS) {
      showTerminalError(
        'Mirror disconnected',
        'The stream could not be reconnected automatically. Check that the phone and daemon are still available, then choose Reconnect.',
        'Disconnected',
        { close: true }
      );
      return;
    }
    const base = Math.min(MAX_RETRY_MS, BASE_RETRY_MS * Math.pow(2, attempts - 1));
    const delay = Math.min(MAX_RETRY_MS, Math.round(base + Math.random() * Math.min(350, base * 0.2)));
    setStatus('connecting', 'Reconnecting…');
    showOverlay('Reconnecting…', `Attempt ${attempts} of ${MAX_RECONNECT_ATTEMPTS}`, true);
    reconnectTimer = setTimeout(() => {
      reconnectTimer = null;
      if (document.hidden || closedByUser || fatalError) return;
      connect();
    }, delay);
  }

  async function connect() {
    if (closedByUser || document.hidden) return;
    if (connectPendingSeq) return;
    if (!sessionId) {
      initialized = true;
      showTerminalError(
        'Cannot open viewer',
        'The viewer URL is missing its session id. Reopen iPhone Mirror from PhoneGlide.',
        'No session',
        { reconnect: false }
      );
      return;
    }
    clearReconnectTimer();
    const seq = ++connectSeq;
    connectPendingSeq = seq;
    releaseAllInputs();
    if (ws) {
      const old = ws;
      ws = null;
      clearInputStateLocal();
      try { old.close(); } catch (_) { /* ignore */ }
    }
    setStatus('connecting', 'Connecting…');
    showOverlay('Connecting to iPhone…', 'Starting the server-side video decoder and mirror stream.', true);
    try {
      if (!token) {
        const ok = await acquireToken();
        if (seq !== connectSeq || closedByUser || document.hidden) return;
        if (!ok) {
          showTokenRequired();
          return;
        }
      }
      let url = '';
      if (ticketEndpointSupported !== false) {
        const ticketResult = await requestWsTicket();
        if (seq !== connectSeq || closedByUser || document.hidden) return;
        if (ticketResult.kind === 'ticket') {
          ticketEndpointSupported = true;
          url = wsURLWithTicket(ticketResult.ticket);
        } else if (ticketResult.kind === 'unsupported') {
          ticketEndpointSupported = false;
        } else if (ticketResult.kind === 'auth') {
          showTerminalError(
            'Access token rejected',
            'The daemon rejected this viewer token (HTTP 401). Reopen the viewer from PhoneGlide with a fresh token, then choose Reconnect.',
            'Auth error',
            { close: true }
          );
          return;
        } else {
          scheduleReconnect();
          return;
        }
      }
      if (!url) url = wsURLWithToken();
      if (seq !== connectSeq || closedByUser || document.hidden) return;
      let socket;
      try {
        socket = new WebSocket(url);
      } catch (_) {
        scheduleReconnect();
        return;
      }
      ws = socket;
      socket.binaryType = 'blob';
      // Per-socket timestamp: reset on every connect so a stale value from a
      // previous socket cannot reset the retry budget for a fast failure.
      let openedAt = 0;

      socket.onopen = () => {
        if (ws !== socket || seq !== connectSeq) return;
        openedAt = performance.now();
        setStatus('connecting', 'Waiting for video…');
        lastConfigJSON = '';
        sendConfigNow();
      };
      socket.onmessage = (event) => {
        if (ws !== socket || seq !== connectSeq) return;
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
        pendingBlob = null;
        clearInputStateLocal();
        if (closedByUser) return;
        if (openedAt && performance.now() - openedAt > 2500) attempts = 0;
        openedAt = 0;
        if (seq !== connectSeq) return;
        void handleSocketClosed(seq);
      };
    } catch (_) {
      if (seq === connectSeq && !closedByUser && !fatalError && !document.hidden) scheduleReconnect();
    } finally {
      if (connectPendingSeq === seq) connectPendingSeq = 0;
    }
  }

  function manualReconnect() {
    closedByUser = false;
    fatalError = false;
    attempts = 0;
    clearReconnectTimer();
    connectSeq += 1;
    connectPendingSeq = 0;
    abortInFlightRequests();
    try {
      const stored = sessionStorage.getItem('pg_token') || '';
      if (stored) token = stored;
    } catch (_) { /* ignore */ }
    if (!document.hidden) {
      if (initialized) resumeOrientation();
      connect();
      focusScreen();
    }
  }

  function closeViewer() {
    closedByUser = true;
    clearReconnectTimer();
    connectSeq += 1;
    connectPendingSeq = 0;
    abortInFlightRequests();
    releaseAllInputs();
    if (ws) {
      const old = ws;
      ws = null;
      clearInputStateLocal();
      try { old.close(); } catch (_) { /* ignore */ }
    }
    stopOrientationPolling();
    abortOrientation();
    setStatus('error', 'Closed');
    try {
      if (window.parent && window.parent !== window) {
        window.parent.postMessage({ type: 'pg-close-overlay' }, location.origin);
      }
    } catch (_) { /* ignore */ }
    try { window.close(); } catch (_) { /* ignore */ }
    setTimeout(() => {
      if (!closedByUser) return;
      showOverlay('Viewer closed', 'You can close this tab, or choose Reconnect to start viewing again.', false, {
        actions: true,
        close: true,
      });
    }, 150);
  }

  // ---------------------------------------------------------------------------
  // Frame decoding and drawing
  // ---------------------------------------------------------------------------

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
        if (!fatalError && ws && ws.readyState === WebSocket.OPEN && overlay.classList.contains('show')) hideOverlay();
        paintStatus(false);
      } catch (e) {
        console.warn('frame decode failed', e);
      }
    }
    decoding = false;
  }

  // ---------------------------------------------------------------------------
  // Pointer, keyboard, IME, and wheel input
  // ---------------------------------------------------------------------------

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

  function focusScreen() {
    const el = keyCapture || canvas;
    if (!el) return;
    try { el.focus({ preventScroll: true }); } catch (_) {
      try { el.focus(); } catch (_) { /* ignore */ }
    }
  }

  function cancelPendingPointer() {
    if (pointerRaf) {
      cancelAnimationFrame(pointerRaf);
      pointerRaf = 0;
    }
    pendingPointer = null;
  }

  function clearPointerLocal() {
    cancelPendingPointer();
    const pid = activePointerId;
    activePointerId = null;
    pointerDown = false;
    lastButtons = 0;
    if (pid !== null) {
      try {
        if (canvas.hasPointerCapture && canvas.hasPointerCapture(pid)) canvas.releasePointerCapture(pid);
      } catch (_) { /* ignore */ }
    }
  }

  function clearInputStateLocal() {
    heldKeys.clear();
    clearPointerLocal();
  }

  function releaseAllKeys() {
    if (!heldKeys.size) return;
    const keys = Array.from(heldKeys);
    heldKeys.clear();
    for (const keysym of keys) send({ type: 'key', keysym, down: false });
  }

  function releasePointerAt(p) {
    const had = activePointerId !== null || pointerDown || lastButtons !== 0;
    clearPointerLocal();
    if (had && p) send({ type: 'pointer', x: p.x, y: p.y, buttons: 0 });
  }

  function releaseAllInputs() {
    releaseAllKeys();
    cancelPendingPointer();
    if (activePointerId !== null || pointerDown || lastButtons !== 0) {
      const p = lastPointer;
      clearPointerLocal();
      send({ type: 'pointer', x: p.x, y: p.y, buttons: 0 });
    }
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
    if (activePointerId !== null) return;
    focusScreen();
    activePointerId = event.pointerId;
    pointerDown = true;
    lastButtons = buttonMask(event);
    try { canvas.setPointerCapture(event.pointerId); } catch (_) { /* ignore */ }
    const p = normalizedPointer(event);
    lastPointer = p;
    send({ type: 'pointer', x: p.x, y: p.y, buttons: lastButtons });
  });

  function sendPointer(event) {
    const p = normalizedPointer(event);
    lastPointer = p;
    const buttons = lastButtons || buttonMask(event);
    send({ type: 'pointer', x: p.x, y: p.y, buttons });
  }

  canvas.addEventListener('pointermove', (event) => {
    if (activePointerId === null || event.pointerId !== activePointerId) return;
    pendingPointer = event;
    if (pointerRaf) return;
    pointerRaf = requestAnimationFrame(() => {
      pointerRaf = 0;
      const latest = pendingPointer;
      pendingPointer = null;
      if (!latest || activePointerId === null || latest.pointerId !== activePointerId) return;
      sendPointer(latest);
    });
  });

  canvas.addEventListener('pointerup', (event) => {
    if (activePointerId === null || event.pointerId !== activePointerId) return;
    const p = normalizedPointer(event);
    lastPointer = p;
    releasePointerAt(p);
  });

  canvas.addEventListener('pointercancel', (event) => {
    if (activePointerId === null || event.pointerId !== activePointerId) return;
    releasePointerAt(lastPointer);
  });

  canvas.addEventListener('lostpointercapture', (event) => {
    if (activePointerId === null || event.pointerId !== activePointerId) return;
    releasePointerAt(lastPointer);
  });

  canvas.addEventListener('contextmenu', (event) => {
    event.preventDefault();
    // Right-click maps to Home in pymobiledevice3's serve-vnc.
    const p = normalizedPointer(event);
    send({ type: 'pointer', x: p.x, y: p.y, buttons: 4 });
    send({ type: 'pointer', x: p.x, y: p.y, buttons: 0 });
  });

  // Wheel scrolls the stage when the zoomed/native phone is larger than the
  // viewport. Ctrl+wheel is left to the browser (page zoom).
  stage.addEventListener('wheel', (event) => {
    if (event.ctrlKey) return;
    if (event.target && event.target.closest && event.target.closest('select')) return;
    const maxY = Math.max(0, stage.scrollHeight - stage.clientHeight);
    const maxX = Math.max(0, stage.scrollWidth - stage.clientWidth);
    if (!maxY && !maxX) return;
    let dx = event.deltaX || 0;
    let dy = event.deltaY || 0;
    if (event.deltaMode === 1) { dx *= 16; dy *= 16; }
    else if (event.deltaMode === 2) { dx *= stage.clientWidth; dy *= stage.clientHeight; }
    let handled = false;
    if (maxY > 0 && dy !== 0) {
      const before = stage.scrollTop;
      const next = Math.max(0, Math.min(maxY, before + dy));
      if (next !== before) { stage.scrollTop = next; handled = true; }
    } else if (maxX > 0 && dy !== 0) {
      const before = stage.scrollLeft;
      const next = Math.max(0, Math.min(maxX, before + dy));
      if (next !== before) { stage.scrollLeft = next; handled = true; }
    }
    if (maxX > 0 && dx !== 0) {
      const before = stage.scrollLeft;
      const next = Math.max(0, Math.min(maxX, before + dx));
      if (next !== before) { stage.scrollLeft = next; handled = true; }
    }
    if (handled) event.preventDefault();
  }, { passive: false });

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

  const BROWSER_SHORTCUT_KEYS = ['q', 'w', 'r', 't', 'n', 'l', 'f', 'p', 's'];
  const BROWSER_DEVTOOLS_KEYS = ['i', 'j', 'c', 'k'];

  function shouldSendKey(event) {
    if (event.key === 'F11' || event.key === 'F12' || event.key === 'F5') return false;
    if (event.ctrlKey || event.metaKey) {
      const k = String(event.key).toLowerCase();
      // Leave browser/tab management shortcuts alone, but pass editing
      // shortcuts (copy/cut/paste/select-all/undo/redo) through to the phone.
      if (BROWSER_SHORTCUT_KEYS.includes(k)) return false;
      if (event.shiftKey && BROWSER_DEVTOOLS_KEYS.includes(k)) return false;
    }
    if (event.altKey && (event.key === 'ArrowLeft' || event.key === 'ArrowRight')) return false;
    return true;
  }

  function ignoreKeyTarget(target) {
    if (!target) return false;
    if (keyCapture && target === keyCapture) return false;
    if (target.id === 'key-capture') return false;
    const tag = String(target.tagName || '').toUpperCase();
    return tag === 'INPUT' || tag === 'TEXTAREA' || tag === 'SELECT' || tag === 'BUTTON' || tag === 'A' || target.isContentEditable;
  }

  function sendCommittedText(text) {
    if (!text) return;
    for (const ch of Array.from(text)) {
      let keysym;
      if (ch === '\n' || ch === '\r') {
        keysym = KEYSYMS.Enter;
      } else {
        const cp = ch.codePointAt(0);
        if (!cp) continue;
        keysym = cp <= 0x7e ? cp : (0x01000000 | cp);
      }
      send({ type: 'key', keysym, down: true });
      send({ type: 'key', keysym, down: false });
    }
  }

  if (keyCapture) {
    keyCapture.addEventListener('compositionstart', () => {
      composing = true;
      deadPending = false;
    });
    keyCapture.addEventListener('compositionupdate', () => {
      composing = true;
    });
    keyCapture.addEventListener('compositionend', (event) => {
      composing = false;
      deadPending = false;
      lastCompositionAt = performance.now();
      const text = event.data || keyCapture.value || '';
      keyCapture.value = '';
      sendCommittedText(text);
    });
    keyCapture.addEventListener('input', (event) => {
      if (composing) return;
      const text = keyCapture.value;
      if (!text) return;
      keyCapture.value = '';
      const inputType = String(event.inputType || '');
      if (/composition/i.test(inputType)) return;
      if (performance.now() - lastCompositionAt < 80) return;
      deadPending = false;
      sendCommittedText(text);
    });
    keyCapture.addEventListener('blur', () => {
      composing = false;
      deadPending = false;
    });
  }

  if (keyCapture) {
    canvas.addEventListener('focus', () => {
      if (document.activeElement === canvas) focusScreen();
    });
  }

  window.addEventListener('keydown', (event) => {
    if (event.key === 'Escape' && window.parent !== window) {
      event.preventDefault();
      event.stopPropagation();
      try { window.parent.postMessage({ type: 'pg-close-overlay' }, location.origin); } catch (_) { /* ignore */ }
      return;
    }
    if (event.isComposing || composing || event.key === 'Process' || event.keyCode === 229) return;
    if (ignoreKeyTarget(event.target)) return;
    if (!shouldSendKey(event) || event.key === 'Tab') return;
    if (event.key === 'Dead') {
      deadPending = true;
      return;
    }
    if (deadPending) {
      const plainChar = event.key.length === 1 && !event.ctrlKey && !event.metaKey && !event.altKey;
      deadPending = false;
      // The hidden input receives the composed character and commits it.
      if (plainChar) return;
    }
    const keysym = keysymFor(event);
    if (!keysym) return;
    event.preventDefault();
    heldKeys.add(keysym);
    send({ type: 'key', keysym, down: true });
  }, { capture: true });

  window.addEventListener('keyup', (event) => {
    const keysym = keysymFor(event);
    if (keysym && heldKeys.has(keysym)) {
      event.preventDefault();
      heldKeys.delete(keysym);
      send({ type: 'key', keysym, down: false });
      return;
    }
    if (composing || event.isComposing) return;
    if (ignoreKeyTarget(event.target)) return;
    if (!shouldSendKey(event) || event.key === 'Tab') return;
    if (!keysym) return;
    event.preventDefault();
    send({ type: 'key', keysym, down: false });
  }, { capture: true });

  window.addEventListener('blur', () => {
    releaseAllInputs();
  });
  window.addEventListener('pagehide', () => {
    releaseAllInputs();
  });

  // ---------------------------------------------------------------------------
  // Orientation polling (single-flight, abortable, paused while hidden)
  // ---------------------------------------------------------------------------

  function abortOrientation() {
    orientationSeq += 1;
    if (orientationAbort) {
      try { orientationAbort.abort(); } catch (_) { /* ignore */ }
      orientationAbort = null;
    }
    orientationInFlight = false;
  }

  function stopOrientationPolling() {
    if (orientationTimer) {
      clearInterval(orientationTimer);
      orientationTimer = null;
    }
  }

  async function pollOrientation() {
    if (!deviceId || !token || document.hidden) return;
    if (orientationInFlight) return;
    orientationInFlight = true;
    const seq = ++orientationSeq;
    const ctrl = new AbortController();
    orientationAbort = ctrl;
    const timer = setTimeout(() => { try { ctrl.abort(); } catch (_) { /* ignore */ } }, FETCH_TIMEOUT_MS);
    try {
      const res = await fetch(`/api/devices/${encodeURIComponent(deviceId)}/orientation`, {
        cache: 'no-store',
        signal: ctrl.signal,
        headers: { 'X-PhoneGlide-Token': token },
      });
      if (!res.ok) return;
      const data = await res.json();
      if (seq !== orientationSeq || document.hidden) return;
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
    } catch (_) {
      /* keep previous rotation; aborted polls are ignored */
    } finally {
      clearTimeout(timer);
      if (orientationAbort === ctrl) {
        orientationAbort = null;
        orientationInFlight = false;
      }
    }
  }

  function resumeOrientation() {
    if (!initialized || !token || document.hidden) return;
    if (orientationTimer) clearInterval(orientationTimer);
    orientationTimer = setInterval(pollOrientation, 1500);
    pollOrientation();
  }

  async function startOrientation() {
    orientationStarted = true;
    try {
      const res = await fetch(`/api/sessions/${encodeURIComponent(sessionId)}`, {
        cache: 'no-store',
        headers: { 'X-PhoneGlide-Token': token },
      });
      if (res.ok) {
        const sess = await res.json();
        deviceId = (sess && sess.device_id) || '';
      }
    } catch (_) { /* ignore */ }
    if (document.hidden) return;
    resumeOrientation();
  }

  // ---------------------------------------------------------------------------
  // Settings, view controls, and chrome
  // ---------------------------------------------------------------------------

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
    const dpr = getDpr();
    const rn = rotatedNative();
    const { availW, availH } = stageAvail();
    const fitScale = Math.min(availW / Math.max(1, rn.w), availH / Math.max(1, rn.h));
    let currentZoom = 1;
    if (viewMode === 'zoom') {
      currentZoom = zoom;
    } else if (viewMode === 'native') {
      // Native CSS max is max(rn)/dpr; fit CSS max is max(rn)*fitScale.
      currentZoom = 1 / Math.max(0.01, dpr * fitScale);
    }
    const factor = direction > 0 ? 1.25 : 0.8;
    // Never clamp a zoom-in down when the current zoom is already > 4x fit
    // (possible in 1:1 native mode on small stages / high-DPR displays).
    const maxZoom = Math.max(4, currentZoom * (direction > 0 ? 1.25 : 1));
    const next = Math.max(0.25, Math.min(maxZoom, currentZoom * factor));
    viewMode = 'zoom';
    zoom = next;
    layoutCanvas(true);
  }

  fitBtn.addEventListener('click', () => { setViewMode('fit'); focusScreen(); });
  nativeBtn.addEventListener('click', () => { setViewMode('native'); focusScreen(); });
  zoomInBtn.addEventListener('click', () => { zoomStep(1); focusScreen(); });
  zoomOutBtn.addEventListener('click', () => { zoomStep(-1); focusScreen(); });
  rotateBtn.addEventListener('click', () => {
    const base = autoBaseRotation();
    const next = normRot(rotation + 90);
    // Cycling back to the phone's own orientation resumes auto-rotation.
    manualRotation = next === base ? null : next;
    rotation = next;
    if (currentBitmap) drawCurrent();
    layoutCanvas(false);
    focusScreen();
  });

  homeBtn.addEventListener('click', () => { send({ type: 'home' }); focusScreen(); });
  fullscreenBtn.addEventListener('click', () => {
    if (document.fullscreenElement) document.exitFullscreen().catch(() => {});
    else document.documentElement.requestFullscreen().catch(() => {});
    focusScreen();
  });

  if (overlayReconnect) overlayReconnect.addEventListener('click', manualReconnect);
  if (overlayClose) overlayClose.addEventListener('click', closeViewer);

  // ---------------------------------------------------------------------------
  // Layout / visibility / theme / stats listeners
  // ---------------------------------------------------------------------------

  window.addEventListener('resize', () => {
    maybeWatchDpr();
    scheduleRelayout();
  });

  if (typeof ResizeObserver !== 'undefined') {
    resizeObserver = new ResizeObserver(() => {
      maybeWatchDpr();
      scheduleRelayout();
    });
    resizeObserver.observe(stage);
    const header = document.querySelector('header');
    if (header) resizeObserver.observe(header);
  }

  function suspendForHidden() {
    releaseAllInputs();
    pendingBlob = null;
    clearReconnectTimer();
    connectSeq += 1;
    connectPendingSeq = 0;
    abortInFlightRequests();
    if (ws) {
      const old = ws;
      ws = null;
      clearInputStateLocal();
      try { old.close(); } catch (_) { /* ignore */ }
    }
    stopOrientationPolling();
    abortOrientation();
  }

  function resumeFromVisible() {
    attempts = 0;
    if (!initialized) return;
    if (!orientationStarted) startOrientation();
    else resumeOrientation();
    if (closedByUser || fatalError) return;
    if (ws && (ws.readyState === WebSocket.OPEN || ws.readyState === WebSocket.CONNECTING)) {
      if (ws.readyState === WebSocket.OPEN) {
        lastConfigJSON = '';
        sendConfigNow();
      }
      return;
    }
    clearReconnectTimer();
    if (!connectPendingSeq) connect();
  }

  document.addEventListener('visibilitychange', () => {
    if (document.hidden) suspendForHidden();
    else resumeFromVisible();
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
    releaseAllInputs();
    closedByUser = true;
    clearReconnectTimer();
    connectSeq += 1;
    connectPendingSeq = 0;
    abortInFlightRequests();
    if (resizeRaf) cancelAnimationFrame(resizeRaf);
    if (pointerRaf) cancelAnimationFrame(pointerRaf);
    stopOrientationPolling();
    abortOrientation();
    if (statsTimer) clearInterval(statsTimer);
    if (configTimer) clearTimeout(configTimer);
    removeDprWatcher();
    if (resizeObserver) resizeObserver.disconnect();
    if (currentBitmap) { try { currentBitmap.close(); } catch (_) { /* ignore */ } }
    if (ws) { try { ws.close(); } catch (_) { /* ignore */ } }
  });

  deviceSub.textContent = 'Server-side decode · works without HEVC';
  rotation = effectiveRotation();
  watchDpr();
  layoutCanvas(false);

  async function initViewer() {
    if (!sessionId) {
      initialized = true;
      showTerminalError(
        'Cannot open viewer',
        'The viewer URL is missing its session id. Reopen iPhone Mirror from PhoneGlide.',
        'No session',
        { reconnect: false }
      );
      return;
    }
    const ok = await acquireToken();
    initialized = true;
    if (!ok) {
      if (!document.hidden) showTokenRequired();
      return;
    }
    loadQualitySetting();
    if (!document.hidden) {
      startOrientation();
      connect();
    }
  }
  initViewer();
})();
