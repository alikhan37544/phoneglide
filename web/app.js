'use strict';

/*
 * PhoneGlide web UI — dependency-free vanilla JS.
 * Talks only to the local daemon at the same origin (/api/*).
 * All API/device strings are inserted with textContent / DOM APIs.
 */

/* ------------------------------------------------------------------ */
/* Constants                                                           */
/* ------------------------------------------------------------------ */

const CAP_LABELS = {
  mirror: 'Mirror',
  control: 'Control',
  multi_window: 'Multi-window',
  virtual_display: 'Virtual display',
  apps: 'Apps',
  files: 'Files',
  clipboard: 'Clipboard',
  audio: 'Audio',
  wireless: 'Wireless',
  bluetooth: 'Bluetooth',
  screenshot: 'Screenshot',
};

const TOOL_LABELS = {
  adb: 'adb',
  scrcpy: 'scrcpy',
  pymobiledevice3: 'pymobiledevice3',
  usbmuxd: 'usbmuxd',
  idevice_id: 'idevice_id',
  ideviceinfo: 'ideviceinfo',
  uxplay: 'uxplay',
  bluetoothctl: 'bluetoothctl',
  nmcli: 'nmcli',
  qrencode: 'qrencode',
  ifuse: 'ifuse',
};

const KIND_LABELS = {
  mirror: 'Phone mirror',
  app: 'App window',
  desktop: 'Desktop',
  'ios-mirror': 'iPhone mirror',
  'ios-native': 'iPhone mirror',
  airplay: 'AirPlay',
};

const KIND_ICONS = {
  mirror: 'cast',
  app: 'grid',
  desktop: 'monitor',
  'ios-mirror': 'phone',
  'ios-native': 'phone',
  airplay: 'cast',
};

const KIND_TONES = {
  mirror: 'coral',
  app: 'cobalt',
  desktop: 'yellow',
  'ios-mirror': 'pink',
  'ios-native': 'pink',
  airplay: 'orange',
};

const APP_TONES = ['coral', 'yellow', 'cobalt', 'lime', 'sky', 'pink', 'orange', 'violet'];
const DARK_TONES = new Set(['cobalt', 'violet']);

const TRANSPORT_LABELS = { usb: 'USB', wifi: 'Wi-Fi', bluetooth: 'Bluetooth', unknown: 'Unknown' };
const TRANSPORT_ICONS = { usb: 'usb', wifi: 'wifi', bluetooth: 'bluetooth', unknown: 'link' };
const MIRROR_QUALITY_LABELS = { auto: 'Adaptive', high_fps: 'High FPS', balanced: 'Balanced', sharp: 'Sharp', data_saver: 'Data saver' };
const MIRROR_QUALITY_OPTIONS = [
  ['auto', 'Adaptive'],
  ['high_fps', 'High FPS'],
  ['balanced', 'Balanced'],
  ['sharp', 'Sharp'],
  ['data_saver', 'Data saver'],
];
function androidMirrorSpec(profile, transport) {
  const key = MIRROR_QUALITY_LABELS[profile] ? profile : 'auto';
  const wireless = transport === 'wifi' || transport === 'bluetooth';
  switch (key) {
    case 'high_fps': return 'High FPS · 1600 px · 12 Mbps · 120 fps';
    case 'balanced': return 'Balanced · 1280 px · 4 Mbps · 60 fps';
    case 'sharp': return 'Sharp · 1920 px · 12 Mbps · 60 fps';
    case 'data_saver': return 'Data saver · 720 px · 800 kbps · 30 fps';
    default: return wireless ? 'Adaptive · 1280 px · 4 Mbps · 60 fps' : 'Adaptive · full size · 8 Mbps · 60 fps';
  }
}
const STATE_LABELS = { online: 'Online', offline: 'Offline', unauthorized: 'Unauthorized', pairing: 'Pairing', error: 'Error' };

const MARQUEE_ITEMS = ['Mirror', 'Multi-window', 'App drawer', 'Files', 'Wi-Fi', 'USB', 'Bluetooth', 'Desktop mode', 'Pair wireless', 'One desktop, every phone'];

/* Static, trusted icon markup (24x24 stroke/fill icons). */
const ICONS = {
  phone: '<rect x="6.5" y="2.5" width="11" height="19" rx="2.8"/><path d="M10.4 18.4h3.2"/>',
  monitor: '<rect x="2.5" y="4" width="19" height="12.5" rx="2.4"/><path d="M8 20.5h8M12 16.5v4"/>',
  grid: '<rect x="3.5" y="3.5" width="7" height="7" rx="1.9"/><rect x="13.5" y="3.5" width="7" height="7" rx="1.9"/><rect x="3.5" y="13.5" width="7" height="7" rx="1.9"/><rect x="13.5" y="13.5" width="7" height="7" rx="1.9"/>',
  folder: '<path d="M3 7.5a2 2 0 0 1 2-2h3.6l2 2.2H19a2 2 0 0 1 2 2V17a2 2 0 0 1-2 2H5a2 2 0 0 1-2-2Z"/>',
  file: '<path d="M6.5 2.5h7l5 5v14h-12Z"/><path d="M13.5 2.5v5h5"/>',
  refresh: '<path d="M20 11.5A8 8 0 0 0 5.7 6.6L4 8.2"/><path d="M4 4v4.2h4.2"/><path d="M4 12.5a8 8 0 0 0 14.3 4.9l1.7-1.6"/><path d="M20 20v-4.2h-4.2"/>',
  bluetooth: '<path d="M7 7.5 17 16.5 12 21V3l5 4.5L7 16.5"/>',
  wifi: '<path d="M2.5 9a14 14 0 0 1 19 0"/><path d="M5.5 12.5a9.5 9.5 0 0 1 13 0"/><path d="M8.5 16a5 5 0 0 1 7 0"/><circle cx="12" cy="19.2" r="1.1" fill="currentColor" stroke="none"/>',
  usb: '<path d="M9 2.5v5M15 2.5v5"/><path d="M6 7.5h12v3a6 6 0 0 1-6 6 6 6 0 0 1-6-6Z"/><path d="M12 16.5v5"/>',
  link: '<path d="M10 13.5a4 4 0 0 0 5.7 0l3-3a4 4 0 0 0-5.7-5.7l-1.5 1.5"/><path d="M14 10.5a4 4 0 0 0-5.7 0l-3 3a4 4 0 0 0 5.7 5.7l1.5-1.5"/>',
  cast: '<path d="M3 8V6a2 2 0 0 1 2-2h14a2 2 0 0 1 2 2v12a2 2 0 0 1-2 2h-6"/><path d="M3 12a9 9 0 0 1 9 9"/><path d="M3 16a5 5 0 0 1 5 5"/><circle cx="4" cy="20" r="1" fill="currentColor" stroke="none"/>',
  x: '<path d="M6 6l12 12M18 6 6 18"/>',
  search: '<circle cx="11" cy="11" r="6.5"/><path d="m16 16 4.5 4.5"/>',
  upload: '<path d="M12 16V4"/><path d="m7 9 5-5 5 5"/><path d="M4 16v2.5A1.5 1.5 0 0 0 5.5 20h13a1.5 1.5 0 0 0 1.5-1.5V16"/>',
  download: '<path d="M12 4v12"/><path d="m7 11 5 5 5-5"/><path d="M4 16v2.5A1.5 1.5 0 0 0 5.5 20h13a1.5 1.5 0 0 0 1.5-1.5V16"/>',
  trash: '<path d="M4 7h16"/><path d="M9.5 7V4.5h5V7"/><path d="M6.5 7l.8 12a1.8 1.8 0 0 0 1.8 1.7h5.8a1.8 1.8 0 0 0 1.8-1.7L18.5 7"/><path d="M10 11v5.5M14 11v5.5"/>',
  'chevron-right': '<path d="m9 5.5 6.5 6.5L9 18.5"/>',
  'chevron-up': '<path d="m5.5 15 6.5-6.5L18.5 15"/>',
  'arrow-up': '<path d="M12 20V5"/><path d="m6 11 6-6 6 6"/>',
  plus: '<path d="M12 5v14M5 12h14"/>',
  info: '<circle cx="12" cy="12" r="9"/><path d="M12 11v5.5"/><circle cx="12" cy="7.8" r="1" fill="currentColor" stroke="none"/>',
  external: '<path d="M14 4h6v6"/><path d="M20 4 11 13"/><path d="M18 14v4.5a1.5 1.5 0 0 1-1.5 1.5h-11A1.5 1.5 0 0 1 4 18.5v-11A1.5 1.5 0 0 1 5.5 6H10"/>',
  stop: '<rect x="6" y="6" width="12" height="12" rx="2.4"/>',
  check: '<path d="m5 12.5 4.5 4.5L19 7.5"/>',
  alert: '<path d="M12 3.5 21.5 20h-19Z"/><path d="M12 10v4.5"/><circle cx="12" cy="17.2" r="1" fill="currentColor" stroke="none"/>',
  battery: '<rect x="2.5" y="8" width="16" height="8" rx="2"/><path d="M21.5 11v2"/><rect x="5" y="10.2" width="5.5" height="3.6" rx="0.8" fill="currentColor" stroke="none"/>',
  key: '<rect x="5" y="10.5" width="14" height="10" rx="2"/><path d="M8.5 10.5V8a3.5 3.5 0 0 1 7 0v2.5"/><circle cx="12" cy="15.5" r="1.3" fill="currentColor" stroke="none"/>',
  tools: '<rect x="3" y="8" width="18" height="11" rx="2.2"/><path d="M8.5 8V6a2 2 0 0 1 2-2h3a2 2 0 0 1 2 2v2"/><path d="M3 13h18"/><path d="M10.5 13v2h3v-2"/>',
  bolt: '<path d="M13 2.5 4.5 13.5H11l-1 8 8.5-11H12Z"/>',
  'arrow-left': '<path d="M19 12H5"/><path d="m11 6-6 6 6 6"/>',
  dot: '<circle cx="12" cy="12" r="4" fill="currentColor" stroke="none"/>',
  power: '<path d="M12 3v8"/><path d="M6.3 6.8a8 8 0 1 0 11.4 0"/>',
  exit: '<path d="M10 4H6a2 2 0 0 0-2 2v12a2 2 0 0 0 2 2h4"/><path d="M15 8l4 4-4 4"/><path d="M19 12H9"/>',
  star: '<path d="M12 2.2l2.7 6.3 6.8.6-5.1 4.5 1.5 6.7L12 16.9 6.1 20.3l1.5-6.7L2.5 9.1l6.8-.6Z" fill="currentColor" stroke="currentColor" stroke-width="1.6" stroke-linejoin="round"/>',
  sparkle: '<path d="M12 1.5c1.7 5.6 4.9 8.8 10.5 10.5-5.6 1.7-8.8 4.9-10.5 10.5C10.3 16.9 7.1 13.7 1.5 12 7.1 10.3 10.3 7.1 12 1.5Z" fill="currentColor" stroke="none"/>',
  sun: '<circle cx="12" cy="12" r="4"/><path d="M12 2.5v2.2M12 19.3v2.2M2.5 12h2.2M19.3 12h2.2M5.3 5.3l1.6 1.6M17.1 17.1l1.6 1.6M18.7 5.3l-1.6 1.6M6.9 17.1l-1.6 1.6"/>',
  moon: '<path d="M20.5 14.2A8.5 8.5 0 0 1 9.8 3.5a8.5 8.5 0 1 0 10.7 10.7Z"/>',
  auto: '<circle cx="12" cy="12" r="9"/><path d="M12 3a9 9 0 0 1 0 18Z" fill="currentColor" stroke="none"/>',
  sliders: '<path d="M4 7h9M17 7h3M4 17h3M11 17h9"/><circle cx="15" cy="7" r="2"/><circle cx="9" cy="17" r="2"/>',
};

/* Sticker-badge glider logo (static, trusted markup). */
const LOGO_INNER = `
  <rect x="2" y="2" width="60" height="60" rx="17" fill="#2563EB" stroke="#171717" stroke-width="4"/>
  <path d="M11.5 32.5 53 12.5 42.5 52 31.2 38.4 Z" fill="#FFD23F" stroke="#171717" stroke-width="3.4" stroke-linejoin="round"/>
  <path d="M31.2 38.4 53 12.5" stroke="#171717" stroke-width="3" stroke-linecap="round"/>
  <path d="M31.2 38.4 31.2 50.2 36.4 43.6" fill="#FF5A5F" stroke="#171717" stroke-width="3" stroke-linejoin="round"/>
  <circle cx="48" cy="47" r="4.2" fill="#FF9EC4" stroke="#171717" stroke-width="2.6"/>
  <path d="M9 17.5h7M7 23h5" stroke="#9BE7FF" stroke-width="3" stroke-linecap="round"/>
`;

/* Calm-theme logo mark: monochrome glider in a rounded tile (currentColor). */
const CLEAN_LOGO_INNER = `
  <rect x="2" y="2" width="60" height="60" rx="15" fill="currentColor"/>
  <path d="M12.5 33 52 13 39.5 51.5 30 37.5 Z" fill="#fff"/>
  <path d="M30 37.5 52 13" stroke="currentColor" stroke-width="3.4" stroke-linecap="round"/>
  <path d="M30 37.5v11l5.4-6.4" fill="#fff" opacity="0.82"/>
`;

/* Empty-state illustration: glider, phone, desktop window and clouds (static). */
const EMPTY_ILLUSTRATION = `
  <path d="M36 228 C 150 78, 286 252, 404 150 S 566 96, 648 42" fill="none" stroke="#171717" stroke-width="4" stroke-linecap="round" stroke-dasharray="1 14"/>
  <g transform="translate(54 44)">
    <circle r="26" fill="#FFD23F" stroke="#171717" stroke-width="4"/>
    <g stroke="#171717" stroke-width="4" stroke-linecap="round">
      <path d="M0-40v-10M0 40v10M-40 0h-10M40 0h10M-28-28l-7-7M28 28l7 7M28-28l7-7M-28 28l-7 7"/>
    </g>
  </g>
  <g transform="translate(178 78)">
    <path d="M-42 18a20 20 0 0 1 6-39 28 28 0 0 1 53-6 22 22 0 0 1 25 27 18 18 0 0 1-12 18Z" fill="#FFFDF7" stroke="#171717" stroke-width="4" stroke-linejoin="round"/>
  </g>
  <g transform="translate(618 198)">
    <path d="M-34 14a16 16 0 0 1 5-31 22 22 0 0 1 42-5 17 17 0 0 1 20 21 14 14 0 0 1-10 15Z" fill="#FF9EC4" stroke="#171717" stroke-width="4" stroke-linejoin="round"/>
  </g>
  <g transform="translate(96 138) rotate(-8)">
    <rect x="0" y="0" width="84" height="142" rx="18" fill="#9BE7FF" stroke="#171717" stroke-width="4"/>
    <rect x="10" y="14" width="64" height="100" rx="10" fill="#FFFDF7" stroke="#171717" stroke-width="3.5"/>
    <rect x="20" y="28" width="22" height="22" rx="6" fill="#FF5A5F" stroke="#171717" stroke-width="3"/>
    <rect x="48" y="28" width="16" height="22" rx="6" fill="#B9F34B" stroke="#171717" stroke-width="3"/>
    <rect x="20" y="58" width="44" height="10" rx="5" fill="#FFD23F" stroke="#171717" stroke-width="3"/>
    <rect x="20" y="76" width="30" height="10" rx="5" fill="#FF9EC4" stroke="#171717" stroke-width="3"/>
    <circle cx="42" cy="127" r="5" fill="#171717"/>
  </g>
  <g transform="translate(540 108) rotate(6)">
    <rect x="0" y="0" width="172" height="112" rx="14" fill="#FFFDF7" stroke="#171717" stroke-width="4"/>
    <path d="M0 30h172" stroke="#171717" stroke-width="4"/>
    <rect x="0" y="0" width="172" height="30" rx="14" fill="#2563EB" stroke="#171717" stroke-width="4"/>
    <circle cx="20" cy="15" r="5" fill="#FF5A5F" stroke="#171717" stroke-width="2.5"/>
    <circle cx="36" cy="15" r="5" fill="#FFD23F" stroke="#171717" stroke-width="2.5"/>
    <circle cx="52" cy="15" r="5" fill="#B9F34B" stroke="#171717" stroke-width="2.5"/>
    <rect x="16" y="46" width="64" height="48" rx="10" fill="#FF5A5F" stroke="#171717" stroke-width="3.5"/>
    <rect x="92" y="46" width="64" height="20" rx="7" fill="#FFD23F" stroke="#171717" stroke-width="3.5"/>
    <rect x="92" y="74" width="42" height="20" rx="7" fill="#B9F34B" stroke="#171717" stroke-width="3.5"/>
  </g>
  <g transform="translate(306 34) rotate(-6)">
    <path d="M2 84 168 6 124 126 78 86 Z" fill="#FFD23F" stroke="#171717" stroke-width="5" stroke-linejoin="round"/>
    <path d="M78 86 168 6" stroke="#171717" stroke-width="4.5" stroke-linecap="round"/>
    <path d="M78 86 78 118 92 98" fill="#FF5A5F" stroke="#171717" stroke-width="4.5" stroke-linejoin="round"/>
    <path d="M-28 46h34M-38 66h28M-22 86h26" stroke="#171717" stroke-width="4.5" stroke-linecap="round"/>
  </g>
  <g fill="#FF5A5F"><path d="M292 196c2 14 9 21 23 23-14 2-21 9-23 23-2-14-9-21-23-23 14-2 21-9 23-23Z"/></g>
  <g fill="#2563EB" transform="translate(452 108)"><path d="M0-16c1.6 10 6.4 14.8 16.4 16.4C6.4 2 1.6 6.8 0 16.8-1.6 6.8-6.4 2-16.4.4-6.4-1.2-1.6-6 0-16Z"/></g>
  <g fill="#B9F34B" stroke="#171717" stroke-width="3" transform="translate(712 92)"><path d="M0-18c1.8 11.2 7.2 16.6 18.4 18.4C7.2 2.2 1.8 7.6 0 18.8-1.8 7.6-7.2 2.2-18.4.4-7.2-1.4-1.8-6.8 0-18Z"/></g>
  <g fill="#FFD23F" stroke="#171717" stroke-width="3" transform="translate(250 34)"><path d="M0-14c1.4 8.7 5.6 12.9 14.3 14.3C5.6 1.7 1.4 5.9 0 14.6-1.4 5.9-5.6 1.7-14.3.3-5.6-1.1-1.4-5.3 0-14Z"/></g>
`;

const HERO_TRACK = `<path d="M14 196 C 140 24, 342 214, 590 26" fill="none" stroke="#171717" stroke-width="3.5" stroke-linecap="round" stroke-dasharray="1 14"/><path d="M552 52 592 22 578 68Z" fill="#171717"/>`;

/* ------------------------------------------------------------------ */
/* App state                                                           */
/* ------------------------------------------------------------------ */

const state = {
  token: '',
  panel: '',
  panelDeviceId: '',
  data: null,
  selectedId: null,
  mirrorQuality: 'auto',
  pollTimer: null,
  panelTimers: [],
  polling: false,
  daemonError: '',
  modalCleanup: null,
  lastFocus: null,
  resetScroll: false,
};

const pending = {
  launches: new Set(),
  stops: new Set(),
  disconnects: new Set(),
  connect: false,
  refresh: false,
};

/* ------------------------------------------------------------------ */
/* Small utilities                                                     */
/* ------------------------------------------------------------------ */

function storageGet(key) { try { return sessionStorage.getItem(key); } catch (_) { return null; } }
function storageSet(key, value) {
  try {
    if (value === null || value === undefined) sessionStorage.removeItem(key);
    else sessionStorage.setItem(key, value);
  } catch (_) { /* ignore */ }
}
function localGet(key) { try { return localStorage.getItem(key); } catch (_) { return null; } }
function localSet(key, value) { try { localStorage.setItem(key, value); } catch (_) { /* ignore */ } }

const THEMES = [
  { id: 'auto', label: 'Auto', icon: 'auto', title: 'Auto — follow the system appearance' },
  { id: 'apple', label: 'Light', icon: 'sun', title: 'Light — calm, native-feeling appearance' },
  { id: 'midnight', label: 'Dark', icon: 'moon', title: 'Dark — native-feeling dark appearance' },
  { id: 'playful', label: 'Sticker', icon: 'sparkle', title: 'Sticker Book — colorful poster theme' },
];
const THEME_IDS = ['auto', 'apple', 'midnight', 'playful'];
const RESOLVED_THEMES = ['apple', 'midnight', 'playful'];
const THEME_META_COLORS = { apple: '#f5f5f7', midnight: '#000000', playful: '#ffd23f' };

function themePreference() {
  const stored = localGet('pg_theme');
  return THEME_IDS.includes(stored) ? stored : 'apple';
}

function resolveTheme(pref) {
  if (pref === 'auto') {
    try { return window.matchMedia('(prefers-color-scheme: dark)').matches ? 'midnight' : 'apple'; } catch (_) { return 'apple'; }
  }
  return RESOLVED_THEMES.includes(pref) ? pref : 'apple';
}

function currentTheme() {
  const value = document.documentElement.dataset.theme;
  return RESOLVED_THEMES.includes(value) ? value : 'apple';
}

function isCalmTheme() {
  return currentTheme() !== 'playful';
}

/* Theme-aware copy: literal, calm wording in Light/Dark; playful wording in Sticker Book. */
function copy(calmText, playfulText) {
  return isCalmTheme() ? calmText : playfulText;
}

function applyTheme(pref, rerender) {
  const nextPref = THEME_IDS.includes(pref) ? pref : 'apple';
  const resolved = resolveTheme(nextPref);
  const root = document.getElementById('app');
  const main = root ? root.querySelector('.main') : null;
  const scrollTop = main ? main.scrollTop : 0;
  document.documentElement.dataset.theme = resolved;
  document.documentElement.dataset.themePref = nextPref;
  localSet('pg_theme', nextPref);
  const meta = document.querySelector('meta[name="theme-color"]');
  if (meta) meta.setAttribute('content', THEME_META_COLORS[resolved] || '#f5f5f7');
  if (rerender === false) return;
  /* Re-render in place (no boot screen, no refetch); keep scroll and focus on the switcher. */
  if (state.data && !state.panel) {
    renderMain();
    const newMain = root ? root.querySelector('.main') : null;
    if (newMain) newMain.scrollTop = scrollTop;
    const activeBtn = root ? root.querySelector(`[data-theme-choice="${nextPref}"]`) : null;
    if (activeBtn) { try { activeBtn.focus(); } catch (_) { /* ignore */ } }
  } else if (state.token) {
    startView();
  } else {
    renderAuth('');
  }
}

function buildThemeSwitcher() {
  const active = themePreference();
  return h('div', { class: 'theme-switch', role: 'group', 'aria-label': 'Appearance' },
    h('div', { class: 'theme-switch-label' }, 'Appearance'),
    h('div', { class: 'theme-switch-options' }, THEMES.map(t => h('button', {
      type: 'button',
      class: `theme-option${active === t.id ? ' is-active' : ''}`,
      'aria-pressed': active === t.id ? 'true' : 'false',
      'data-theme-choice': t.id,
      title: t.title,
      onclick: () => { if (themePreference() !== t.id) applyTheme(t.id, true); },
    }, icon(t.icon), h('span', null, t.label))))
  );
}

function staticSvg(className, viewBox, inner, extraAttrs) {
  const svg = document.createElementNS('http://www.w3.org/2000/svg', 'svg');
  svg.setAttribute('viewBox', viewBox);
  svg.setAttribute('class', className);
  svg.setAttribute('aria-hidden', 'true');
  svg.setAttribute('focusable', 'false');
  if (extraAttrs) {
    for (const [k, v] of Object.entries(extraAttrs)) svg.setAttribute(k, v);
  }
  /* Static, trusted markup only. */
  svg.innerHTML = inner;
  return svg;
}

function icon(name, extraClass) {
  const svg = document.createElementNS('http://www.w3.org/2000/svg', 'svg');
  svg.setAttribute('viewBox', '0 0 24 24');
  svg.setAttribute('class', 'icon' + (extraClass ? ' ' + extraClass : ''));
  svg.setAttribute('fill', 'none');
  svg.setAttribute('stroke', 'currentColor');
  svg.setAttribute('stroke-width', '2');
  svg.setAttribute('stroke-linecap', 'round');
  svg.setAttribute('stroke-linejoin', 'round');
  svg.setAttribute('aria-hidden', 'true');
  svg.setAttribute('focusable', 'false');
  /* Static, trusted markup only. */
  svg.innerHTML = ICONS[name] || ICONS.dot;
  return svg;
}

function logoSvg(size, className) {
  const svg = document.createElementNS('http://www.w3.org/2000/svg', 'svg');
  svg.setAttribute('viewBox', '0 0 64 64');
  svg.setAttribute('width', String(size));
  svg.setAttribute('height', String(size));
  svg.setAttribute('class', 'logo-svg' + (className ? ' ' + className : ''));
  svg.setAttribute('aria-hidden', 'true');
  svg.setAttribute('focusable', 'false');
  /* Static, trusted markup only. */
  svg.innerHTML = isCalmTheme() ? CLEAN_LOGO_INNER : LOGO_INNER;
  return svg;
}

function spinner(extraClass) {
  return h('span', { class: 'spinner' + (extraClass ? ' ' + extraClass : ''), 'aria-hidden': 'true' });
}

function appendChildren(node, children) {
  for (const child of children.flat(Infinity)) {
    if (child === null || child === undefined || child === false || child === true) continue;
    node.appendChild(child instanceof Node ? child : document.createTextNode(String(child)));
  }
}

/*
 * Minimal DOM builder. `props` keys:
 *   class, text, icon (icon name), dataset (object), on<event> (listener),
 *   boolean props (disabled, checked, hidden, required, multiple, selected, ...),
 *   value -> property, anything else -> attribute (true becomes empty attr).
 */
function h(tag, props, ...children) {
  const node = document.createElement(tag);
  if (props) {
    for (const [key, value] of Object.entries(props)) {
      if (value === null || value === undefined || value === false) continue;
      if (key === 'class') node.className = value;
      else if (key === 'text') node.textContent = value;
      else if (key === 'icon') node.appendChild(icon(value));
      else if (key === 'dataset') Object.assign(node.dataset, value);
      else if (key.startsWith('on') && typeof value === 'function') node.addEventListener(key.slice(2).toLowerCase(), value);
      else if (key === 'value') node.value = value;
      else if (key === 'disabled' || key === 'checked' || key === 'hidden' || key === 'required' || key === 'multiple' || key === 'selected' || key === 'readOnly') node[key] = Boolean(value);
      else node.setAttribute(key, value === true ? '' : String(value));
    }
  }
  appendChildren(node, children);
  return node;
}

function formatBytes(n) {
  const num = Number(n);
  if (!Number.isFinite(num) || num < 0) return '—';
  if (num < 1024) return `${num} B`;
  const units = ['KB', 'MB', 'GB', 'TB'];
  let value = num / 1024;
  let i = 0;
  while (value >= 1024 && i < units.length - 1) { value /= 1024; i++; }
  return `${value >= 10 ? value.toFixed(0) : value.toFixed(1)} ${units[i]}`;
}

function formatModifiedDate(raw) {
  const text = String(raw || '').trim();
  if (!text) return '';
  if (!isCalmTheme()) return text;
  const d = new Date(text.replace(' ', 'T'));
  if (Number.isNaN(d.getTime())) return text;
  try {
    return d.toLocaleString([], { month: 'short', day: 'numeric', year: 'numeric', hour: 'numeric', minute: '2-digit' });
  } catch (_) { return text; }
}

function formatWhen(iso) {
  if (!iso || typeof iso !== 'string') return '';
  if (iso.indexOf('0001-01-01') === 0) return '';
  const d = new Date(iso);
  if (Number.isNaN(d.getTime()) || d.getUTCFullYear() <= 1) return '';
  try { return d.toLocaleTimeString([], { hour: '2-digit', minute: '2-digit' }); } catch (_) { return ''; }
}

function deviceName(dev) {
  if (!dev) return 'Device';
  return dev.name || dev.model || dev.serial || dev.id || 'Device';
}

function humanizePackage(pkg) {
  const segments = String(pkg || '').split('.').filter(Boolean);
  const generic = new Set(['com', 'org', 'net', 'io', 'app', 'apps', 'application', 'android', 'mobile', 'client', 'gms', 'hrx', 'flutter', 'standby', 'ios', 'www', 'co', 'in', 'me', 'dev', 'tv', 'pro', 'plus', 'free', 'lite', 'ai', 'br', 'uk', 'de', 'fr', 'jp', 'cn', 'ru', 'us', 'au', 'ca', 'sg', 'id', 'pk', 'ch']);
  const meaningful = segments.filter(seg => !generic.has(seg.toLowerCase()));
  const raw = meaningful[0] || segments[segments.length - 1] || String(pkg || 'App');
  const words = raw.replace(/[_\-.]+/g, ' ').trim();
  return words.replace(/\b[a-z]/g, c => c.toUpperCase()) || 'App';
}

function appTitle(app) {
  const label = app && app.label ? String(app.label) : '';
  const pkg = app && app.package ? String(app.package) : '';
  if (isCalmTheme() && (!label || label === pkg)) return humanizePackage(pkg);
  return label || pkg || 'App';
}

function deviceOnline(dev) {
  return !!dev && dev.state === 'online';
}

function toneForPackage(pkg) {
  let hash = 0;
  const s = String(pkg || '');
  for (let i = 0; i < s.length; i++) hash = (hash * 31 + s.charCodeAt(i)) >>> 0;
  return APP_TONES[hash % APP_TONES.length];
}

function buildMarquee(slim) {
  const accents = ['mq-yellow', 'mq-sky', 'mq-lime', 'mq-coral', 'mq-pink'];
  const makeGroup = (hidden) => {
    const g = h('div', { class: 'marquee-group', 'aria-hidden': hidden ? 'true' : null });
    MARQUEE_ITEMS.forEach((text, i) => {
      g.appendChild(h('span', { class: 'marquee-item ' + accents[i % accents.length] }, text));
      g.appendChild(icon('star', 'marquee-star'));
    });
    return g;
  };
  return h('div', { class: 'marquee' + (slim ? ' marquee-slim' : ''), 'aria-hidden': 'true' },
    h('div', { class: 'marquee-track' }, makeGroup(false), makeGroup(true))
  );
}

function heroIllustration() {
  const svg = staticSvg('empty-illo', '0 0 760 270', EMPTY_ILLUSTRATION, {
    role: 'img',
    'aria-label': 'A yellow paper glider soaring past a phone and a desktop window',
  });
  svg.removeAttribute('aria-hidden');
  return svg;
}

function batteryGauge(level) {
  const pct = Math.max(0, Math.min(100, Number(level)));
  const gauge = h('div', { class: `battery-gauge${pct <= 20 ? ' low' : ''}`, title: `Battery ${level}%` },
    h('span', { class: 'battery-shell' }, h('span', { class: 'battery-fill' })),
    h('span', { class: 'battery-tip', 'aria-hidden': 'true' }),
    h('span', { class: 'battery-label' }, `${level}%`)
  );
  const fill = gauge.querySelector('.battery-fill');
  if (fill) fill.style.width = pct + '%';
  return gauge;
}

function toast(message, type) {
  const host = document.getElementById('toasts');
  if (!host) return;
  const kind = type === 'success' || type === 'error' ? type : 'info';
  const iconName = kind === 'success' ? 'check' : kind === 'error' ? 'alert' : 'info';
  const el = h('div', { class: `toast toast-${kind}`, role: kind === 'error' ? 'alert' : 'status' },
    h('span', { class: 'toast-icon' }, icon(iconName)),
    h('div', { class: 'toast-msg' }, String(message === undefined || message === null ? '' : message)),
    h('button', { type: 'button', class: 'toast-close', 'aria-label': 'Dismiss notification', onclick: () => removeToast(el) }, icon('x'))
  );
  host.appendChild(el);
  while (host.children.length > 4) host.removeChild(host.firstElementChild);
  setTimeout(() => removeToast(el), kind === 'error' ? 6500 : 4200);
}

function removeToast(el) {
  if (!el || !el.parentNode) return;
  el.classList.add('toast-out');
  setTimeout(() => { if (el.parentNode) el.parentNode.removeChild(el); }, 190);
}

/* ------------------------------------------------------------------ */
/* API layer                                                           */
/* ------------------------------------------------------------------ */

class ApiError extends Error {
  constructor(message, status) {
    super(message || 'Request failed');
    this.name = 'ApiError';
    this.status = status || 0;
  }
}

async function api(path, opts) {
  opts = opts || {};
  const method = opts.method || 'GET';
  const headers = new Headers(opts.headers || {});
  if (state.token) headers.set('X-PhoneGlide-Token', state.token);
  let body = opts.body;
  if (body !== undefined && body !== null && typeof body !== 'string' && !(body instanceof Blob) && !(body instanceof ArrayBuffer) && !(body instanceof FormData)) {
    body = JSON.stringify(body);
    headers.set('Content-Type', 'application/json');
  }
  let res;
  try {
    res = await fetch(path, { method, headers, body, cache: 'no-store' });
  } catch (_) {
    throw new ApiError('Cannot reach the PhoneGlide daemon. Is it still running?', 0);
  }
  if (res.status === 401) {
    handleUnauthorized();
    throw new ApiError('Access token rejected.', 401);
  }
  if (!res.ok) {
    let message = `Request failed (${res.status})`;
    try {
      const ct = (res.headers.get('content-type') || '').toLowerCase();
      if (ct.indexOf('json') !== -1) {
        const j = await res.json();
        if (j && typeof j.error === 'string' && j.error.trim()) message = j.error;
      } else {
        const t = await res.text();
        if (t && t.trim()) message = t.trim().slice(0, 300);
      }
    } catch (_) { /* keep default */ }
    throw new ApiError(message, res.status);
  }
  if (opts.raw) return res;
  const ct = (res.headers.get('content-type') || '').toLowerCase();
  if (ct.indexOf('json') !== -1) {
    try { return await res.json(); } catch (_) { return {}; }
  }
  const text = await res.text();
  if (!text) return {};
  try { return JSON.parse(text); } catch (_) { return text; }
}

/* ------------------------------------------------------------------ */
/* Auth + boot                                                         */
/* ------------------------------------------------------------------ */

function stopTimers() {
  if (state.pollTimer) { clearInterval(state.pollTimer); state.pollTimer = null; }
  for (const t of state.panelTimers) clearInterval(t);
  state.panelTimers = [];
}

function handleUnauthorized() {
  state.token = '';
  storageSet('pg_token', null);
  if (document.querySelector('.auth-screen')) return;
  showAuth('Your access token was rejected. Enter the current token to continue.');
}

function showAuth(message) {
  stopTimers();
  closeModal(true);
  state.data = null;
  renderAuth(message || '');
}

function renderAuth(message) {
  const root = document.getElementById('app');
  if (!root) return;
  document.body.classList.remove('modal-open');
  const input = h('input', {
    class: 'input', id: 'auth-token', type: 'password', placeholder: 'Paste access token',
    autocomplete: 'off', spellcheck: 'false', required: true, 'aria-label': 'Access token',
  });
  const errEl = h('div', { class: 'form-error', role: 'alert' }, message || '');
  const submit = h('button', { type: 'submit', class: 'btn btn-cobalt btn-block btn-lg' }, icon('key'), h('span', null, 'Unlock PhoneGlide'));
  const form = h('form', {
    class: 'auth-form',
    onsubmit: (e) => {
      e.preventDefault();
      const token = input.value.trim();
      if (!token) {
        errEl.textContent = 'Enter the access token to continue.';
        input.focus();
        return;
      }
      state.token = token;
      storageSet('pg_token', token);
      state.daemonError = '';
      errEl.textContent = '';
      submit.disabled = true;
      submit.replaceChildren(spinner(), h('span', null, 'Connecting…'));
      if (['apps', 'files', 'device'].includes(state.panel) && state.panelDeviceId) startPanel();
      else startMain();
    },
  },
    h('label', { class: 'field-label', for: 'auth-token' }, 'Access token'),
    input,
    errEl,
    submit
  );

  root.replaceChildren(h('div', { class: 'auth-screen' },
    h('div', { class: 'auth-card' },
      h('div', { class: 'auth-poster' },
        h('span', { class: 'auth-sparkle sp1' }, icon('sparkle')),
        h('span', { class: 'auth-sparkle sp2' }, icon('star')),
        h('div', { class: 'auth-logo' }, logoSvg(78)),
        h('h1', { class: 'auth-title' }, 'PhoneGlide'),
        h('p', { class: 'auth-tag' }, 'One desktop, every phone.')
      ),
      h('div', { class: 'auth-body' },
        h('p', { class: 'auth-text' }, 'This local daemon is protected by a per-user token. Paste it below to unlock the workspace.'),
        form,
        h('div', { class: 'auth-hint' },
          icon('info'),
          h('span', null, 'Find the token in ', h('code', null, '<config>/phoneglide/token'), ' or open the tokenized URL printed by ', h('code', null, 'phoneglide serve --open'), '.')
        )
      )
    )
  ));
  setTimeout(() => { try { input.focus(); } catch (_) { /* ignore */ } }, 0);
}

function init() {
  const params = new URLSearchParams(location.search);
  const urlToken = params.get('token');
  if (urlToken) {
    state.token = urlToken;
    storageSet('pg_token', urlToken);
  } else {
    state.token = storageGet('pg_token') || '';
  }
  state.panel = params.get('panel') || '';
  state.panelDeviceId = params.get('device') || '';
  if (params.get('embed') === '1') document.documentElement.classList.add('embedded');
  if (urlToken !== null) {
    params.delete('token');
    const qs = params.toString();
    history.replaceState(null, '', location.pathname + (qs ? '?' + qs : '') + location.hash);
  }
  state.selectedId = localGet('pg_selected_device') || null;

  document.addEventListener('keydown', (e) => {
    if (e.key === 'Escape' && document.querySelector('.modal-overlay')) { closeModal(); return; }
    const target = e.target;
    const typing = target && (target.tagName === 'INPUT' || target.tagName === 'TEXTAREA' || target.tagName === 'SELECT' || target.isContentEditable);
    if (e.key === '/' && !typing && !document.querySelector('.modal-overlay')) {
      const search = document.getElementById('apps-search');
      if (search) { e.preventDefault(); search.focus(); search.select(); }
    } else if (e.key === 'Escape' && target && target.id === 'apps-search') {
      target.value = '';
      target.dispatchEvent(new Event('input', { bubbles: true }));
      target.blur();
    }
  });
  try {
    const scheme = window.matchMedia('(prefers-color-scheme: dark)');
    const onSchemeChange = () => { if (themePreference() === 'auto') applyTheme('auto', true); };
    if (scheme.addEventListener) scheme.addEventListener('change', onSchemeChange);
  } catch (_) { /* matchMedia unavailable */ }
  window.addEventListener('beforeunload', stopTimers);

  if (!state.token) { renderAuth(''); return; }
  startView();
}

function startView() {
  stopTimers();
  if (['apps', 'files', 'device'].includes(state.panel) && state.panelDeviceId) startPanel();
  else startMain();
}

/* ------------------------------------------------------------------ */
/* Main app: loading + polling                                         */
/* ------------------------------------------------------------------ */

function renderBoot(text) {
  const root = document.getElementById('app');
  if (!root) return;
  root.replaceChildren(h('div', { class: 'boot-screen' },
    h('div', { class: 'boot-logo' }, logoSvg(88)),
    h('div', { class: 'boot-title' }, 'PhoneGlide'),
    h('div', { class: 'boot-row' }, spinner(), h('span', null, text || copy('Starting PhoneGlide…', 'Warming up the glider…')))
  ));
}

async function startMain() {
  stopTimers();
  renderBoot();
  loadMirrorQuality();
  try {
    await refreshState();
  } catch (e) {
    if (e && e.status === 401) return;
    state.daemonError = (e && e.message) || 'Cannot reach the PhoneGlide daemon.';
    renderMain();
  }
  if (state.token && !state.pollTimer) state.pollTimer = setInterval(pollState, 2000);
}

async function refreshState() {
  const data = await api('/api/state');
  state.data = normalizeState(data);
  state.daemonError = '';
  renderMain();
  return state.data;
}

async function pollState() {
  if (state.polling || !state.token) return;
  state.polling = true;
  try {
    const data = normalizeState(await api('/api/state'));
    const changed = JSON.stringify(data) !== JSON.stringify(state.data);
    const hadError = Boolean(state.daemonError);
    state.data = data;
    state.daemonError = '';
    if (changed || hadError) renderMain();
  } catch (e) {
    if (!e || e.status === 401) return;
    const message = e.message || 'Cannot reach the PhoneGlide daemon.';
    if (state.daemonError !== message) {
      state.daemonError = message;
      if (document.querySelector('.app-shell')) renderMain();
      else if (!state.data) renderMain();
    }
  } finally {
    state.polling = false;
  }
}

function normalizeState(data) {
  const d = (data && typeof data === 'object') ? data : {};
  return {
    devices: Array.isArray(d.devices) ? d.devices.filter(x => x && typeof x === 'object' && x.id) : [],
    sessions: Array.isArray(d.sessions) ? d.sessions.filter(x => x && typeof x === 'object' && x.id) : [],
    platform: typeof d.platform === 'string' ? d.platform : '',
    version: typeof d.version === 'string' ? d.version : '',
    tools: (d.tools && typeof d.tools === 'object' && !Array.isArray(d.tools)) ? d.tools : {},
    discovery: {
      mdns: (d.discovery && Array.isArray(d.discovery.mdns)) ? d.discovery.mdns.filter(x => x && typeof x === 'object') : [],
      mdns_error: (d.discovery && typeof d.discovery.mdns_error === 'string') ? d.discovery.mdns_error : '',
    },
  };
}

async function refreshAfterMutation() {
  try {
    await refreshState();
  } catch (e) {
    if (e && e.status !== 401) {
      state.daemonError = e.message || 'Refresh failed.';
      renderMain();
    }
  }
}

async function forceRefresh(showToast) {
  if (pending.refresh) return null;
  pending.refresh = true;
  if (showToast) renderMain();
  let result = null;
  try {
    const data = normalizeState(await api('/api/refresh', { method: 'POST' }));
    state.data = data;
    state.daemonError = '';
    result = data;
    if (showToast) toast('Devices refreshed', 'success');
  } catch (e) {
    if (e && e.status !== 401) {
      if (showToast) toast(`Refresh failed: ${e.message}`, 'error');
      if (!state.data) state.daemonError = e.message || 'Refresh failed.';
    }
  } finally {
    pending.refresh = false;
    if (state.token && !['apps', 'files', 'device'].includes(state.panel)) renderMain();
  }
  return result;
}

async function loadMirrorQuality() {
  try {
    const res = await api('/api/settings');
    const value = res && res.mirror_quality;
    if (value && MIRROR_QUALITY_LABELS[value] && value !== state.mirrorQuality) {
      state.mirrorQuality = value;
      if (state.data) renderMain();
    }
  } catch (_) { /* keep default */ }
}

async function setMirrorQuality(value) {
  if (!MIRROR_QUALITY_LABELS[value] || value === state.mirrorQuality) return;
  const prev = state.mirrorQuality;
  state.mirrorQuality = value;
  renderMain();
  try {
    await api('/api/settings', { method: 'PATCH', body: { mirror_quality: value } });
    toast(`Mirror quality: ${MIRROR_QUALITY_LABELS[value]} (applies to new mirror windows)`, 'success');
  } catch (e) {
    state.mirrorQuality = prev;
    renderMain();
    if (e && e.status !== 401) toast(`Could not change mirror quality: ${(e && e.message) || 'unknown error'}`, 'error');
  }
}

/* ------------------------------------------------------------------ */
/* Main app: rendering                                                 */
/* ------------------------------------------------------------------ */

function pickDefaultDevice(devices) {
  const stored = state.selectedId || localGet('pg_selected_device');
  if (stored && devices.some(d => d.id === stored)) return stored;
  const online = devices.find(d => d.state === 'online');
  if (online) return online.id;
  return devices.length ? devices[0].id : null;
}

function selectDevice(id) {
  state.selectedId = id;
  localSet('pg_selected_device', id);
  state.resetScroll = true;
  renderMain();
}

function renderMain() {
  const root = document.getElementById('app');
  if (!root) return;
  if (!state.token) return;
  /* Standalone panel windows render only their panel; never overwrite them with the main app. */
  if (['apps', 'files', 'device'].includes(state.panel) && state.panelDeviceId && root.querySelector('.panel-root')) return;

  if (!state.data) {
    if (state.daemonError) {
      root.replaceChildren(h('div', { class: 'app-shell app-shell-solo' },
        h('main', { class: 'main' },
          h('div', { class: 'empty-state error-state' },
            h('div', { class: 'empty-art' }, heroIllustration()),
            h('div', { class: 'eyebrow' }, 'DAEMON OFFLINE'),
            h('h1', { class: 'empty-title' }, ['Lost the ', h('span', { class: 'hl hl-coral' }, 'signal')]),
            h('p', { class: 'empty-lead' }, state.daemonError),
            h('div', { class: 'empty-actions' },
              h('button', { type: 'button', class: 'btn btn-cobalt btn-lg', onclick: () => startMain() }, icon('refresh'), h('span', null, 'Try again')),
              h('button', { type: 'button', class: 'btn btn-paper btn-lg', onclick: () => { state.token = ''; storageSet('pg_token', null); renderAuth(''); } }, icon('key'), h('span', null, 'Change token'))
            )
          )
        )
      ));
    } else {
      renderBoot();
    }
    return;
  }

  const previousMain = root.querySelector('.main');
  const scrollTop = previousMain ? previousMain.scrollTop : 0;
  const focusInfo = captureFocus(root);
  const data = state.data;
  const devices = data.devices;
  const sessions = data.sessions;

  if (!state.selectedId || !devices.some(d => d.id === state.selectedId)) {
    state.selectedId = pickDefaultDevice(devices);
  }
  const selected = devices.find(d => d.id === state.selectedId) || null;

  root.replaceChildren(h('div', { class: 'app-frame' },
    buildMarquee(false),
    h('div', { class: 'app-shell' },
      buildSidebar(devices, selected),
      buildMain(selected, devices, sessions, data)
    )
  ));

  const newMain = root.querySelector('.main');
  if (newMain) newMain.scrollTop = state.resetScroll ? 0 : scrollTop;
  state.resetScroll = false;
  restoreFocus(root, focusInfo);
}

function captureFocus(root) {
  const el = document.activeElement;
  if (!el || el === document.body || !root || !root.contains(el)) return null;
  const tag = el.tagName.toLowerCase();
  const cls = typeof el.className === 'string' ? el.className : '';
  const label = (el.getAttribute('aria-label') || el.textContent || '').trim().replace(/\s+/g, ' ').slice(0, 90);
  const same = Array.from(root.querySelectorAll(tag)).filter(x => (typeof x.className === 'string' ? x.className : '') === cls);
  return { tag, cls, id: el.id || '', label, index: Math.max(0, same.indexOf(el)) };
}

function restoreFocus(root, info) {
  if (!info || !root) return;
  let target = null;
  if (info.id) { try { target = root.querySelector('#' + CSS.escape(info.id)); } catch (_) { target = null; } }
  const same = Array.from(root.querySelectorAll(info.tag)).filter(x => (typeof x.className === 'string' ? x.className : '') === info.cls);
  if (!target) {
    target = same.find(x => (x.getAttribute('aria-label') || x.textContent || '').trim().replace(/\s+/g, ' ').slice(0, 90) === info.label) || same[info.index] || null;
  }
  if (target && typeof target.focus === 'function' && !target.disabled) {
    try { target.focus({ preventScroll: true }); } catch (_) { try { target.focus(); } catch (__) { /* ignore */ } }
  }
}

function buildSidebar(devices, selected) {
  const onlineCount = devices.filter(d => d.state === 'online').length;
  const data = state.data || {};
  const mdns = (data.discovery && data.discovery.mdns) || [];

  const brand = h('div', { class: 'brand' },
    h('div', { class: 'brand-logo' }, logoSvg(58)),
    h('div', { class: 'brand-text' },
      h('div', { class: 'brand-name' }, 'Phone', h('span', { class: 'brand-name-accent' }, 'Glide')),
      h('div', { class: 'brand-tag' }, 'One desktop, every phone')
    )
  );

  const refreshBtn = pending.refresh
    ? h('button', { type: 'button', class: 'btn btn-paper', disabled: true }, spinner(), h('span', null, 'Refreshing…'))
    : h('button', { type: 'button', class: 'btn btn-paper', onclick: () => forceRefresh(true), title: 'Refresh devices and sessions' }, icon('refresh'), h('span', null, 'Refresh'));
  const featuresBtn = h('button', { type: 'button', class: 'btn btn-violet', onclick: openFeaturesModal, title: 'Turn features on or off' }, icon('sliders'), h('span', null, 'Features'));

  const actions = h('div', { class: 'side-actions' },
    h('button', { type: 'button', class: 'btn btn-coral btn-block btn-lg side-main-btn', onclick: () => openWirelessModal('pair') }, icon('link'), h('span', null, 'Pair wireless')),
    h('div', { class: 'side-actions-row' },
      h('button', { type: 'button', class: 'btn btn-cobalt', onclick: () => openWirelessModal('direct') }, icon('plus'), h('span', null, 'Add device')),
      h('button', { type: 'button', class: 'btn btn-sky', onclick: openBluetoothModal }, icon('bluetooth'), h('span', null, 'Bluetooth'))
    ),
    h('div', { class: 'side-actions-row' }, refreshBtn, featuresBtn),
    buildThemeSwitcher()
  );

  const list = h('div', { class: 'device-list' });
  if (!devices.length) {
    list.appendChild(h('div', { class: 'device-list-empty' },
      h('div', { class: 'device-list-empty-title' }, copy('No devices connected', 'No phones on the radar')),
      h('div', { class: 'device-list-empty-text' }, 'Plug in over USB, or pair over Wi-Fi with a 6-digit code.')
    ));
  } else {
    for (const dev of devices) {
      list.appendChild(buildDeviceItem(dev, selected));
    }
  }

  let nearby = null;
  if (mdns.length) {
    nearby = [
      h('div', { class: 'side-section-title' },
        h('span', null, copy('Nearby', 'On the radar')),
        h('span', { class: 'count-sticker' }, `${mdns.length} mDNS`)
      ),
      h('div', { class: 'nearby-list' }, mdns.slice(0, 6).map(s => {
        const address = typeof s.address === 'string' ? s.address : '';
        const label = (typeof s.name === 'string' && s.name) || address || 'Wireless debugging service';
        return h('div', { class: 'nearby-item' },
          h('div', { class: 'nearby-info' },
            h('div', { class: 'nearby-name', title: label }, label),
            h('div', { class: 'nearby-addr' }, address || (typeof s.type === 'string' ? s.type : ''))
          ),
          h('button', {
            type: 'button', class: 'btn btn-paper btn-xs', disabled: pending.connect || !address,
            title: address ? `Connect to ${address}` : 'No address advertised',
            onclick: (e) => connectAddress(address, e.currentTarget),
          }, icon('link'), h('span', null, 'Connect'))
        );
      }))
    ];
  }

  const tools = data.tools || {};
  const toolKeys = Object.keys(tools).filter(k => typeof tools[k] === 'boolean');
  const known = Object.keys(TOOL_LABELS);
  toolKeys.sort((a, b) => {
    const ia = known.indexOf(a); const ib = known.indexOf(b);
    return (ia === -1 ? 99 : ia) - (ib === -1 ? 99 : ib) || a.localeCompare(b);
  });
  const scrcpyVersion = typeof tools.scrcpy_version === 'string' ? tools.scrcpy_version.split(/\s+/).slice(0, 2).join(' ') : '';
  const metaBits = [data.platform, data.version ? 'v' + data.version : ''].filter(Boolean).join(' · ');
  const missingTools = toolKeys.filter(k => !tools[k]);
  const toolSummary = h('div', { class: 'tool-summary', title: missingTools.length ? `Missing: ${missingTools.map(k => TOOL_LABELS[k] || k).join(', ')}` : '' },
    missingTools.length ? `${missingTools.length} tool${missingTools.length === 1 ? '' : 's'} missing` : 'All tools ready');
  const toolsCard = h('section', { class: 'side-card tools-card', 'aria-label': 'Tool status' },
    h('div', { class: 'side-card-head' },
      h('span', { class: 'side-card-title' }, h('span', { class: 'icon-block yellow' }, icon('tools')), h('span', null, copy('System status', 'Toolbox'))),
      metaBits ? h('span', { class: 'side-card-meta' }, metaBits) : null
    ),
    toolSummary,
    toolKeys.length
      ? h('div', { class: 'tool-grid' }, toolKeys.map(k => {
        const ok = Boolean(tools[k]);
        const name = TOOL_LABELS[k] || k;
        const tip = `${name}: ${ok ? 'ready' : 'missing from PATH'}${k === 'scrcpy' && scrcpyVersion ? ' · ' + scrcpyVersion : ''}`;
        return h('span', {
          class: `tool-chip ${ok ? 'ok' : 'missing'}`,
          title: tip,
        }, h('span', { class: 'tool-mark' }, icon(ok ? 'check' : 'x')), h('span', null, name));
      }))
      : h('div', { class: 'side-card-text' }, 'No tool status reported.')
  );

  const howCard = h('details', { class: 'side-card how-card' },
    h('summary', { class: 'side-card-title' }, h('span', { class: 'icon-block sky' }, icon('info')), h('span', null, 'How it works'), icon('chevron-right', 'summary-chevron')),
    h('ul', { class: 'how-list' },
      h('li', null, h('strong', null, 'Android USB: '), 'enable Developer options → USB debugging, then accept the RSA prompt on the phone.'),
      h('li', null, h('strong', null, 'Wireless: '), 'enable Wireless debugging, then pair with the IP, port, and 6-digit code (Android 11+).'),
      h('li', null, h('strong', null, 'iPhone: '), 'iOS 27+ with Developer Mode, a mounted Developer Disk Image, and pymobiledevice3. Older iOS can try the uxplay AirPlay fallback.'),
      h('li', null, h('strong', null, 'Windows: '), 'app windows and virtual displays need Android 10+ and scrcpy 5.x. Some OEMs need extra input/security toggles.'),
      h('li', null, h('strong', null, 'Bluetooth setup: '), 'Linux hosts with BlueZ and NetworkManager can pair a phone and join its Bluetooth PAN to bootstrap wireless ADB.')
    )
  );

  const side = h('aside', { class: 'sidebar', 'aria-label': 'Devices and tools' },
    brand,
    actions,
    h('div', { class: 'side-section-title' },
      h('span', null, 'Devices'),
      h('span', { class: 'count-sticker' }, devices.length ? `${onlineCount}/${devices.length} online` : '0')
    ),
    list,
    nearby,
    h('div', { class: 'side-footer' }, toolsCard, howCard)
  );
  return side;
}

function buildDeviceItem(dev, selected) {
  const online = deviceOnline(dev);
  const isSelected = !!selected && selected.id === dev.id;
  const batteryKnown = typeof dev.battery === 'number' && dev.battery >= 0;
  const batteryLow = batteryKnown && dev.battery <= 20;
  const transport = dev.transport || 'unknown';
  const sub = [dev.model, dev.os].filter(Boolean).join(' · ') || dev.serial || '—';
  const platform = dev.driver === 'ios' ? 'ios' : 'android';

  return h('button', {
    type: 'button',
    class: `device-item dev-${platform}${isSelected ? ' selected' : ''}${online ? '' : ' is-offline'}`,
    'aria-pressed': isSelected ? 'true' : 'false',
    title: deviceName(dev),
    onclick: () => selectDevice(dev.id),
  },
    h('span', { class: `device-avatar${online ? '' : ' offline'}` }, icon('phone')),
    h('span', { class: 'device-item-body' },
      h('span', { class: 'device-item-top' },
        h('span', { class: 'device-name' }, deviceName(dev)),
        batteryKnown
          ? h('span', { class: `battery-pill${batteryLow ? ' low' : ''}`, title: `Battery ${dev.battery}%` }, icon('battery'), h('span', null, `${dev.battery}%`))
          : null
      ),
      h('span', { class: 'device-item-sub' }, sub),
      h('span', { class: 'device-item-meta' },
        h('span', { class: `sticker transport-chip transport-${transport}` }, icon(TRANSPORT_ICONS[transport] || 'link'), h('span', null, TRANSPORT_LABELS[transport] || transport)),
        h('span', { class: `sticker state-pill state-${dev.state || 'offline'}` }, h('span', { class: 'dot' }), h('span', null, STATE_LABELS[dev.state] || dev.state || 'Offline'))
      )
    )
  );
}

function buildMain(selected, devices, sessions, data) {
  const top = h('header', { class: 'main-top' },
    h('div', { class: 'main-top-title' }, icon('bolt'), h('span', null, selected ? copy('Device', 'Departures board') : copy('Devices', 'Welcome aboard'))),
    h('div', { class: 'main-top-meta' },
      state.daemonError
        ? h('span', { class: 'daemon-pill err' }, icon('alert'), h('span', null, 'Daemon unreachable'))
        : h('span', { class: 'daemon-pill ok' }, h('span', { class: 'dot' }), h('span', null, `Daemon online${data.version ? ' · v' + data.version : ''}`)),
      data.platform ? h('span', { class: 'meta-text' }, data.platform) : null
    )
  );

  const children = [top];
  if (state.daemonError) {
    children.push(h('div', { class: 'conn-banner', role: 'alert' },
      icon('alert'),
      h('span', { class: 'conn-banner-text' }, `${state.daemonError} Showing the last known state.`),
      h('button', { type: 'button', class: 'btn btn-paper btn-xs', onclick: () => startMain() }, icon('refresh'), h('span', null, 'Retry'))
    ));
  }

  if (!selected) {
    children.push(buildEmptyState(devices, data));
  } else {
    children.push(buildDeviceHeader(selected));
    children.push(buildSessionsSection(selected, sessions, devices));
  }
  return h('main', { class: 'main', id: 'main', tabindex: '-1' }, children);
}

function buildEmptyState(devices, data) {
  const mdns = (data.discovery && data.discovery.mdns) || [];
  const mdnsError = (data.discovery && data.discovery.mdns_error) || '';
  const hasDevices = devices.length > 0;
  return h('div', { class: 'empty-state' },
    h('div', { class: 'empty-art' }, heroIllustration()),
    h('div', { class: 'eyebrow' }, hasDevices ? 'SELECT A DEVICE' : 'LOCAL-FIRST PHONE COMPANION'),
    h('h1', { class: 'empty-title' },
      hasDevices
        ? ['Pick a ', h('span', { class: 'hl hl-coral' }, 'phone'), ' to fly']
        : ['One desktop,', h('br'), h('span', { class: 'hl hl-yellow' }, 'every phone.')]
    ),
    h('p', { class: 'empty-lead' },
      hasDevices
        ? 'Choose a phone from the sidebar to mirror it, open apps in their own windows, browse files, and inspect capabilities.'
        : 'Mirror Android and iPhone screens, open each Android app in its own desktop window, transfer files, and connect over USB, Wi-Fi, or Bluetooth-assisted setup. Nothing leaves your machine.'
    ),
    h('div', { class: 'empty-actions' },
      h('button', { type: 'button', class: 'btn btn-coral btn-lg', onclick: () => openWirelessModal('pair') }, icon('link'), h('span', null, 'Pair wireless')),
      h('button', { type: 'button', class: 'btn btn-cobalt btn-lg', onclick: () => openWirelessModal('direct') }, icon('wifi'), h('span', null, 'Connect by address')),
      h('button', { type: 'button', class: 'btn btn-sky btn-lg', onclick: openBluetoothModal }, icon('bluetooth'), h('span', null, 'Bluetooth setup')),
      h('button', { type: 'button', class: 'btn btn-paper btn-lg', disabled: pending.refresh, onclick: () => forceRefresh(true) }, pending.refresh ? spinner() : icon('refresh'), h('span', null, pending.refresh ? 'Refreshing…' : 'Refresh'))
    ),
    mdns.length
      ? h('div', { class: 'discovered card' },
        h('div', { class: 'discovered-head' },
          h('span', { class: 'icon-block sky' }, icon('wifi')),
          h('div', null,
            h('div', { class: 'discovered-title' }, 'Found on your network'),
            h('div', { class: 'discovered-sub' }, 'Wireless debugging services advertising themselves nearby (mDNS).')
          )
        ),
        h('div', { class: 'discovered-list' }, mdns.map(s => {
          const address = typeof s.address === 'string' ? s.address : '';
          const name = (typeof s.name === 'string' && s.name) || address || 'Wireless debugging service';
          const type = typeof s.type === 'string' ? s.type : '';
          return h('div', { class: 'discovered-item' },
            h('div', { class: 'discovered-item-info' },
              h('div', { class: 'discovered-name' }, name),
              h('div', { class: 'discovered-meta' }, [address, type].filter(Boolean).join(' · '))
            ),
            h('button', {
              type: 'button', class: 'btn btn-cobalt btn-sm', disabled: pending.connect || !address,
              onclick: (e) => connectAddress(address, e.currentTarget),
            }, icon('link'), h('span', null, 'Connect'))
          );
        }))
      )
      : null,
    mdnsError ? h('div', { class: 'notice notice-warn empty-mdns-error' }, icon('alert'), h('div', { class: 'notice-body' }, h('div', { class: 'notice-text' }, `mDNS discovery warning: ${mdnsError}`))) : null,
    !hasDevices ? h('div', { class: 'setup-grid' },
      h('div', { class: 'setup-card setup-lime' },
        h('span', { class: 'setup-step' }, '01'),
        h('div', { class: 'setup-icon' }, icon('usb')),
        h('div', { class: 'setup-title' }, 'Android over USB'),
        h('div', { class: 'setup-text' }, 'Enable Developer options → USB debugging, plug in, and accept the RSA prompt. Then hit Refresh.')
      ),
      h('div', { class: 'setup-card setup-yellow' },
        h('span', { class: 'setup-step' }, '02'),
        h('div', { class: 'setup-icon' }, icon('wifi')),
        h('div', { class: 'setup-title' }, 'Wireless debugging'),
        h('div', { class: 'setup-text' }, 'Enable Wireless debugging on Android 11+. Pair with the IP, port, and 6-digit code, or connect to an mDNS address.')
      ),
      h('div', { class: 'setup-card setup-pink' },
        h('span', { class: 'setup-step' }, '03'),
        h('div', { class: 'setup-icon' }, icon('phone')),
        h('div', { class: 'setup-title' }, 'iPhone (iOS 27+)'),
        h('div', { class: 'setup-text' }, 'CoreDevice mirroring needs Developer Mode, a mounted Developer Disk Image, and pymobiledevice3. Older iPhones can try AirPlay.')
      )
    ) : null,
    h('div', { class: 'empty-hint' },
      icon('info'),
      h('span', null, 'Native mirror and app windows are real OS windows opened by scrcpy (Android) or the web viewer (iOS). Closing this tab does not stop them — use Stop on a ticket.')
    )
  );
}

function buildCapChips(caps) {
  const keys = Object.keys(CAP_LABELS).filter(k => k in caps)
    .concat(Object.keys(caps).filter(k => k !== 'notes' && !(k in CAP_LABELS)));
  return keys.map(k => {
    const on = Boolean(caps[k]);
    const label = CAP_LABELS[k] || k;
    return h('span', {
      class: `cap-chip ${on ? 'on' : 'off'}`,
      title: `${label}: ${on ? 'supported' : 'not supported'}`,
    }, h('span', { class: 'cap-dot', 'aria-hidden': 'true' }), h('span', null, label));
  });
}

function notice(type, iconName, title, text) {
  return h('div', { class: `notice notice-${type}` },
    h('span', { class: 'notice-icon' }, icon(iconName)),
    h('div', { class: 'notice-body' },
      title ? h('div', { class: 'notice-title' }, title) : null,
      h('div', { class: 'notice-text' }, text)
    )
  );
}

function buildDeviceHeader(dev) {
  const caps = (dev.capabilities && typeof dev.capabilities === 'object') ? dev.capabilities : {};
  const isIOS = dev.driver === 'ios';
  const online = deviceOnline(dev);
  const launchKey = (kind) => `${dev.id}:${kind}`;
  const mirroring = pending.launches.has(launchKey('mirror'));
  const desktoping = pending.launches.has(launchKey('desktop'));
  const disconnectBusy = pending.disconnects.has(dev.id);
  const canMirror = caps.mirror !== false;
  const canDesktop = !isIOS && caps.virtual_display !== false;
  const canApps = isIOS ? true : caps.apps !== false;
  const canFiles = caps.files === true;
  const isWireless = dev.transport === 'wifi' || dev.transport === 'bluetooth';
  const batteryKnown = typeof dev.battery === 'number' && dev.battery >= 0;
  const transport = dev.transport || 'unknown';
  const modelPart = dev.model && dev.model !== dev.name ? dev.model : '';
  const subtitle = [modelPart, dev.os, isCalmTheme() ? '' : (dev.driver ? `${dev.driver} driver` : '')].filter(Boolean).join(' · ');
  const notes = Array.isArray(caps.notes) ? caps.notes.filter(n => typeof n === 'string' && n.trim()) : [];

  const mirrorBtn = h('button', {
    type: 'button', class: 'btn btn-coral btn-lg',
    disabled: mirroring || !canMirror || !online,
    title: !canMirror ? 'Mirroring is not supported on this device' : !online ? 'Device is not online' : isIOS ? 'Start iOS 27+ CoreDevice mirror' : 'Mirror the phone in its own window',
    onclick: () => launchSession(dev, { kind: 'mirror' }, { pendingKey: 'mirror', preopenUrl: isIOS && online }),
  }, mirroring ? spinner() : icon('cast'), h('span', null, mirroring ? 'Starting…' : copy('Mirror', 'Mirror phone')));

  const desktopBtn = isIOS ? null : h('button', {
    type: 'button', class: 'btn btn-cobalt btn-lg',
    disabled: desktoping || !canDesktop || !online,
    title: !online ? 'Device is not online' : !canDesktop ? 'Virtual displays are not supported on this device' : 'Open a new Android desktop-mode virtual display window',
    onclick: () => launchSession(dev, { kind: 'desktop' }, { pendingKey: 'desktop' }),
  }, desktoping ? spinner() : icon('monitor'), h('span', null, desktoping ? 'Starting…' : 'Desktop'));

  const appsBtn = h('button', {
    type: 'button', class: 'btn btn-yellow btn-lg',
    disabled: !canApps,
    title: canApps ? 'Open the App drawer panel' : 'App listing is not available on this device',
    onclick: () => openPanel('apps', dev.id),
  }, icon('grid'), h('span', null, copy('Apps', 'App drawer')));

  const filesBtn = h('button', {
    type: 'button', class: 'btn btn-lime btn-lg',
    disabled: !canFiles,
    title: canFiles ? 'Browse device files in a new panel' : 'File browsing is not supported on this device',
    onclick: () => openPanel('files', dev.id),
  }, icon('folder'), h('span', null, 'Files'));

  const detailsBtn = h('button', {
    type: 'button', class: 'btn btn-violet btn-lg',
    title: 'Open device details in a new panel',
    onclick: () => openPanel('device', dev.id),
  }, icon('info'), h('span', null, 'Details'));

  let connBtn;
  if (isWireless && online && !isIOS) {
    connBtn = h('button', {
      type: 'button', class: 'btn btn-paper btn-lg',
      disabled: disconnectBusy,
      title: 'Disconnect this wireless device (does not stop open sessions)',
      onclick: () => disconnectDevice(dev),
    }, disconnectBusy ? spinner() : icon('exit'), h('span', null, disconnectBusy ? 'Disconnecting…' : 'Disconnect'));
  } else if (!online && !isIOS && dev.address) {
    connBtn = h('button', {
      type: 'button', class: 'btn btn-paper btn-lg',
      title: `Connect to ${dev.address}`,
      onclick: () => openWirelessModal('direct', dev.address),
    }, icon('link'), h('span', null, 'Connect'));
  } else {
    connBtn = h('button', {
      type: 'button', class: 'btn btn-paper btn-lg',
      title: 'View connection information',
      onclick: () => openPanel('device', dev.id),
    }, icon('power'), h('span', null, 'Connection info'));
  }

  const header = h('section', { class: `device-header hero driver-${isIOS ? 'ios' : (dev.driver || 'android')}${online ? '' : ' is-offline'}` },
    h('div', { class: 'hero-top' },
      staticSvg('hero-track', '0 0 600 220', HERO_TRACK),
      h('span', { class: 'hero-sparkle s1', 'aria-hidden': 'true' }, icon('sparkle')),
      h('span', { class: 'hero-sparkle s2', 'aria-hidden': 'true' }, icon('star')),
      h('div', { class: 'hero-top-row' },
        h('span', { class: 'hero-kicker' }, icon('bolt'), h('span', null, `${isIOS ? 'iPhone' : 'Android'} · selected device`)),
        h('div', { class: 'hero-stickers' },
          h('span', { class: `sticker transport-chip transport-${transport}` }, icon(TRANSPORT_ICONS[transport] || 'link'), h('span', null, TRANSPORT_LABELS[transport] || transport)),
          h('span', { class: `sticker state-pill state-${dev.state || 'offline'}` }, h('span', { class: 'dot' }), h('span', null, STATE_LABELS[dev.state] || dev.state || 'Offline'))
        )
      ),
      h('div', { class: 'device-title-row' },
        h('h1', { class: 'device-title hero-name' }, deviceName(dev))
      ),
      h('div', { class: 'device-subtitle hero-sub' },
        subtitle || String(dev.id)
      ),
      h('div', { class: 'hero-meta' },
        batteryKnown ? batteryGauge(dev.battery) : null,
        dev.address ? h('span', { class: 'hero-chip mono', title: 'Address' }, icon('link'), h('span', null, String(dev.address))) : null,
        (dev.serial && !(isCalmTheme() && dev.serial === dev.address)) ? h('span', { class: 'hero-chip mono', title: 'Serial' }, icon('phone'), h('span', null, `serial ${dev.serial}`)) : null
      )
    ),
    h('div', { class: 'hero-bottom' },
      isIOS ? h('div', { class: 'notice notice-ios' },
        h('span', { class: 'notice-icon' }, icon('phone')),
        h('div', { class: 'notice-body' },
          h('div', { class: 'notice-title' }, 'iOS 27+ CoreDevice'),
          h('div', { class: 'notice-text' }, 'Mirroring and control use pymobiledevice3 CoreDevice (native server-side decode by default, works in every browser). Enable Developer Mode and mount a matching Developer Disk Image. Use Enable Wi-Fi in Device details to keep the iPhone reachable after unplugging.')
        )
      ) : null,
      !isIOS ? h('div', { class: 'mirror-quality-bar' },
        h('label', { class: 'mirror-quality-label', for: `mirror-quality-${dev.id}` }, 'Mirror quality'),
        h('select', {
          class: 'mirror-quality-select', id: `mirror-quality-${dev.id}`,
          title: 'Quality and bandwidth for new Android mirror windows',
          onchange: (event) => setMirrorQuality(event.target.value),
        }, MIRROR_QUALITY_OPTIONS.map(([value, label]) => h('option', { value, selected: value === state.mirrorQuality }, label))),
        h('span', { class: 'mirror-quality-spec' }, androidMirrorSpec(state.mirrorQuality, transport))
      ) : null,
      h('div', { class: 'device-header-actions' }, mirrorBtn, desktopBtn, appsBtn, filesBtn, detailsBtn, connBtn),
      h('div', { class: 'device-caps' },
        h('div', { class: 'cap-row' }, buildCapChips(caps)),
        notes.length
          ? h('div', { class: 'cap-notes' }, notes.map(n => h('div', { class: 'cap-note' }, icon('info'), h('span', null, n))))
          : null
      )
    )
  );
  return header;
}

function sessionTitle(s) {
  if (s.title !== undefined && s.title !== null && String(s.title).trim()) return String(s.title);
  const kind = KIND_LABELS[s.kind] || 'Session';
  return s.package ? `${kind} — ${s.package}` : kind;
}

function buildSessionsSection(dev, sessions, devices) {
  const activeStates = new Set(['starting', 'running']);
  const selectedId = dev.id;
  const sortForDevice = (a, b) => {
    const sa = a.device_id === selectedId ? 0 : 1;
    const sb = b.device_id === selectedId ? 0 : 1;
    if (sa !== sb) return sa - sb;
    return String(a.created_at || '').localeCompare(String(b.created_at || ''));
  };
  const active = sessions.filter(s => activeStates.has(s.state)).sort(sortForDevice);
  const ended = sessions.filter(s => !activeStates.has(s.state)).sort(sortForDevice);
  const nameFor = (id) => {
    const d = devices.find(x => x.id === id);
    return d ? deviceName(d) : String(id || 'Unknown device');
  };

  const section = h('section', { class: 'sessions-section', 'aria-label': 'Windows and sessions' },
    h('div', { class: 'section-head' },
      h('div', null,
        h('div', { class: 'section-kicker' }, copy('SESSIONS', 'ON SCREEN NOW')),
        h('h2', { class: 'section-title' }, copy('Active sessions', ['Windows ', h('span', { class: 'wavy' }, 'in flight')])),
        h('p', { class: 'section-sub' }, copy(
          'Android mirrors and app windows open as native scrcpy windows. iPhone and web viewers open inside PhoneGlide. Stop closes a session.',
          'Android mirrors and app windows are native scrcpy windows; iPhone viewers open right here in PhoneGlide. Stop closes a session.'
        ))
      ),
      h('span', { class: 'count-sticker' }, `${active.length} active${ended.length ? ` · ${ended.length} ended` : ''}`)
    )
  );

  if (!active.length) {
    section.appendChild(h('div', { class: 'session-empty' },
      h('span', { class: 'session-empty-icon' }, icon('monitor')),
      h('div', null,
        h('div', { class: 'session-empty-title' }, copy('No open windows', 'No tickets punched yet')),
        h('div', { class: 'session-empty-text' }, copy(
          `Use Mirror Phone, Desktop, or Apps for ${deviceName(dev)} to open a window. Each Android app opens on its own virtual display.`,
          `Use Mirror phone, Desktop, or the App drawer for ${deviceName(dev)}. Each Android app opens on its own virtual display in its own window.`
        ))
      )
    ));
  } else {
    section.appendChild(h('div', { class: 'session-grid' }, active.map(s => buildSessionCard(s, nameFor(s.device_id)))));
  }

  if (ended.length) {
    section.appendChild(h('div', { class: 'subsection-head' },
      h('h3', { class: 'subsection-title' }, copy('Ended sessions', 'Ended flights')),
      h('span', { class: 'subsection-sub' }, copy('Exited or failed — dismiss to clear them from the list.', 'Exited or failed — dismiss to clear them from the board.'))
    ));
    section.appendChild(h('div', { class: 'session-grid' }, ended.map(s => buildSessionCard(s, nameFor(s.device_id)))));
  }
  return section;
}

function buildSessionCard(s, devName) {
  const kind = s.kind || 'mirror';
  const active = s.state === 'starting' || s.state === 'running';
  const isUrl = typeof s.url === 'string' && s.url.trim() !== '';
  const stopping = pending.stops.has(s.id);
  const kindLabel = KIND_LABELS[kind] || kind;
  const stateLabel = STATE_LABELS[s.state] || s.state || 'unknown';
  const pid = typeof s.pid === 'number' && s.pid > 0 ? s.pid : 0;
  const port = typeof s.port === 'number' && s.port > 0 ? s.port : 0;
  const created = formatWhen(s.created_at);
  const endedAt = formatWhen(s.ended_at);
  const tone = KIND_TONES[kind] || 'sky';
  const dark = DARK_TONES.has(tone);

  let note;
  if (kind === 'ios-native') {
    note = 'Native viewer — server-side decode, works in any browser. Stop ends the stream.';
  } else if (kind === 'ios-mirror' || (isUrl && s.driver === 'ios')) {
    note = 'Web viewer — opens in its own browser window. Stop ends the stream.';
  } else if (kind === 'airplay') {
    note = 'Native window — AirPlay fallback opened by uxplay (passive). Stop closes it.';
  } else if (isUrl) {
    note = 'Web viewer — opens in its own browser window. Stop ends it.';
  } else if (kind === 'mirror' || kind === 'app' || kind === 'desktop') {
    note = 'Native window — owned by scrcpy and shown as its own OS window. Stop closes it.';
  } else {
    note = 'Session managed by the PhoneGlide daemon. Stop ends it.';
  }

  const metaItems = [];
  const sessionDev = ((state.data && state.data.devices) || []).find(d => d.id === s.device_id);
  if (sessionDev && sessionDev.driver === 'android' && (kind === 'mirror' || kind === 'app' || kind === 'desktop')) {
    metaItems.push(h('span', { class: 'meta-item' }, icon('sliders'), h('span', null, androidMirrorSpec(s.quality || state.mirrorQuality, sessionDev.transport))));
  }
  if (pid) metaItems.push(h('span', { class: 'meta-item' }, icon('bolt'), h('span', null, `PID ${pid}`)));
  if (port) metaItems.push(h('span', { class: 'meta-item' }, h('span', null, `port ${port}`)));
  if (isUrl) metaItems.push(h('span', { class: 'meta-item meta-url', title: s.url }, icon('link'), h('span', null, String(s.url))));
  if (created) metaItems.push(h('span', { class: 'meta-item' }, h('span', null, `started ${created}${active ? '' : endedAt ? ' · ended ' + endedAt : ''}`)));

  const actions = h('div', { class: 'session-actions ticket-actions' });
  if (isUrl && active) {
    actions.appendChild(h('button', {
      type: 'button', class: 'btn btn-yellow btn-sm',
      title: 'Open the web viewer in a popup window',
      onclick: () => openSessionUrl(s.url),
    }, icon('external'), h('span', null, 'Open viewer')));
  }
  actions.appendChild(h('button', {
    type: 'button', class: `btn btn-sm ${active ? 'btn-stop' : 'btn-paper'}`,
    disabled: stopping,
    title: active ? 'Stop this session and close its window' : 'Dismiss this ended session',
    onclick: () => stopSession(s),
  }, stopping ? spinner() : icon(active ? 'stop' : 'x'), h('span', null, stopping ? 'Stopping…' : active ? 'Stop' : 'Dismiss')));

  return h('article', { class: `session-card ticket tone-${tone}${dark ? ' tone-dark' : ''} state-${s.state || 'unknown'}${active ? '' : ' is-ended'} kind-${kind}` },
    h('div', { class: 'session-top ticket-head' },
      h('span', { class: `kind-badge kind-${kind}` }, icon(KIND_ICONS[kind] || 'cast'), h('span', null, kindLabel)),
      h('span', { class: `state-pill state-${s.state || 'unknown'}` }, h('span', { class: 'dot' }), h('span', null, stateLabel))
    ),
    h('h3', { class: 'session-title', title: sessionTitle(s) }, sessionTitle(s)),
    h('div', { class: 'session-device' }, h('span', { class: 'session-device-icon' }, icon('phone')), h('span', null, devName)),
    metaItems.length ? h('div', { class: 'session-meta' }, metaItems) : null,
    h('p', { class: 'session-note' }, note),
    s.error ? h('div', { class: 'session-error', role: 'alert' }, icon('alert'), h('span', null, String(s.error))) : null,
    h('div', { class: 'ticket-stub' }, actions)
  );
}

/* ------------------------------------------------------------------ */
/* Main app: actions                                                   */
/* ------------------------------------------------------------------ */

/* Native Tauri shell bridge: when running inside desktop/, ask Rust to open
 * real native windows instead of browser pop-ups. Falls back silently in a browser. */
function tauriCore() {
  const tauri = window.__TAURI__;
  return tauri && tauri.core && typeof tauri.core.invoke === 'function' ? tauri.core : null;
}

async function nativeInvoke(command, args) {
  const core = tauriCore();
  if (!core) return false;
  try {
    await core.invoke(command, args || {});
    return true;
  } catch (e) {
    console.warn('PhoneGlide native bridge call failed:', command, e);
    return false;
  }
}

function absoluteViewerURL(url) {
  if (!url) return url;
  try {
    const u = new URL(url, location.href);
    if (state.token && !u.searchParams.has('token')) u.searchParams.set('token', state.token);
    return u.toString();
  } catch (_) { return url; }
}

let inAppOverlayCleanup = null;

function openExternalWindow(target, title) {
  if (tauriCore()) {
    nativeInvoke('open_viewer', { url: target, title: title || 'PhoneGlide Viewer' }).then((ok) => {
      if (!ok) {
        const win = window.open(target, '_blank', 'popup,width=1100,height=860');
        if (!win) toast('Pop-up blocked. Allow pop-ups for PhoneGlide to open the viewer window.', 'error');
      }
    });
    return;
  }
  const win = window.open(target, '_blank', 'popup,width=1100,height=860');
  if (!win) toast('Pop-up blocked. Allow pop-ups for PhoneGlide to open the viewer window.', 'error');
}

/* Open viewers and workspace panels inside the main window instead of spawning
 * new OS windows/popups. A separate window is still available from the bar. */
function openInAppOverlay(url, title, opts) {
  opts = opts || {};
  const target = absoluteViewerURL(url);
  if (inAppOverlayCleanup) inAppOverlayCleanup();
  const prevFocus = document.activeElement;
  const closeBtn = h('button', { type: 'button', class: 'btn btn-paper btn-sm', onclick: () => cleanup() }, icon('x'), h('span', null, 'Close'));
  const popBtn = h('button', {
    type: 'button', class: 'btn btn-paper btn-sm', title: 'Open in a separate window',
    onclick: () => openExternalWindow(target, title),
  }, icon('external'), h('span', null, 'Window'));
  const bar = h('div', { class: 'inapp-bar' },
    h('div', { class: 'inapp-title' }, icon(opts.icon || 'cast'), h('span', null, title || 'PhoneGlide')),
    h('div', { class: 'inapp-actions' }, popBtn, closeBtn)
  );
  const frame = h('iframe', {
    class: 'inapp-frame', src: target, title: title || 'PhoneGlide',
    allow: 'fullscreen; clipboard-read; clipboard-write; autoplay',
  });
  const root = h('div', { class: 'inapp-overlay', role: 'dialog', 'aria-modal': 'true', 'aria-label': title || 'PhoneGlide viewer' }, bar, frame);
  const onKey = (event) => {
    if (event.key === 'Escape') {
      event.preventDefault();
      cleanup();
    }
  };
  function cleanup() {
    window.removeEventListener('keydown', onKey, true);
    if (root.parentNode) root.parentNode.removeChild(root);
    if (inAppOverlayCleanup === cleanup) inAppOverlayCleanup = null;
    try { if (prevFocus && prevFocus.focus) prevFocus.focus(); } catch (_) { /* ignore */ }
  }
  window.addEventListener('keydown', onKey, true);
  inAppOverlayCleanup = cleanup;
  document.body.appendChild(root);
  setTimeout(() => { try { closeBtn.focus(); } catch (_) { /* ignore */ } }, 0);
}

async function openSessionUrl(url, title) {
  openInAppOverlay(url, title || 'PhoneGlide Viewer', { icon: 'phone' });
  return true;
}

function openPanelUrl(name, deviceId) {
  const params = new URLSearchParams();
  params.set('panel', name);
  params.set('device', deviceId);
  params.set('embed', '1');
  if (state.token) params.set('token', state.token);
  return `${location.pathname}?${params.toString()}`;
}

function openPanel(name, deviceId) {
  const titles = { apps: 'Apps', files: 'Files', device: 'Device details' };
  const icons = { apps: 'grid', files: 'folder', device: 'info' };
  openInAppOverlay(openPanelUrl(name, deviceId), titles[name] || 'PhoneGlide', { icon: icons[name] || 'grid' });
}

async function launchSession(dev, body, opts) {
  opts = opts || {};
  const key = `${dev.id}:${opts.pendingKey || body.kind}`;
  if (pending.launches.has(key)) return;
  pending.launches.add(key);
  renderMain();

  try {
    const session = await api('/api/sessions', { method: 'POST', body: Object.assign({ device_id: dev.id }, body) });
    toast(`Started ${session && session.title ? session.title : (KIND_LABELS[body.kind] || 'session')}`, 'success');
    if (session && session.state === 'error') {
      toast(`Could not start ${KIND_LABELS[body.kind] || 'session'}: ${session.error || 'viewer failed to start'}`, 'error');
    } else if (session && typeof session.url === 'string' && session.url) {
      openSessionUrl(session.url, session.title || 'PhoneGlide Viewer');
    }
  } catch (e) {
    if (e && e.status !== 401) toast(`Could not start ${KIND_LABELS[body.kind] || 'session'}: ${e.message}`, 'error');
  } finally {
    pending.launches.delete(key);
    await refreshAfterMutation();
  }
}

async function stopSession(s) {
  if (pending.stops.has(s.id)) return;
  pending.stops.add(s.id);
  renderMain();
  const wasActive = s.state === 'running' || s.state === 'starting';
  try {
    await api(`/api/sessions/${encodeURIComponent(s.id)}`, { method: 'DELETE' });
    toast(wasActive ? 'Session stopped' : 'Session dismissed', 'success');
  } catch (e) {
    if (e && e.status !== 401) toast(`Could not stop session: ${e.message}`, 'error');
  } finally {
    pending.stops.delete(s.id);
    await refreshAfterMutation();
  }
}

async function disconnectDevice(dev) {
  const ok = await confirmAction({
    title: `Disconnect ${deviceName(dev)}?`,
    message: 'Open mirror windows are not closed automatically. You can reconnect later from Add device or Refresh.',
    confirmLabel: 'Disconnect',
    danger: true,
  });
  if (!ok) return;
  pending.disconnects.add(dev.id);
  renderMain();
  try {
    await api('/api/disconnect', { method: 'POST', body: { device_id: dev.id } });
    toast(`Disconnected ${deviceName(dev)}`, 'success');
  } catch (e) {
    if (e && e.status !== 401) toast(`Disconnect failed: ${e.message}`, 'error');
  } finally {
    pending.disconnects.delete(dev.id);
    await refreshAfterMutation();
  }
}

async function connectAddress(address, btnEl) {
  const raw = String(address || '').trim();
  if (!raw) { toast('Enter an address like 192.168.1.8:43965.', 'error'); return; }
  if (pending.connect) return;
  const target = raw.indexOf(':') === -1 ? `${raw}:5555` : raw;
  pending.connect = true;
  if (btnEl) {
    btnEl.disabled = true;
    btnEl.replaceChildren(spinner(), h('span', null, 'Connecting…'));
  } else {
    renderMain();
  }
  try {
    const res = await api('/api/connect', { method: 'POST', body: { driver: 'android', address: target } });
    toast((res && res.message) || `Connected to ${target}`, 'success');
  } catch (e) {
    if (e && e.status !== 401) toast(`Connect failed: ${e.message}`, 'error');
  } finally {
    pending.connect = false;
    await refreshAfterMutation();
  }
}

/* ------------------------------------------------------------------ */
/* Modals                                                              */
/* ------------------------------------------------------------------ */

function openModal(opts) {
  closeModal(true);
  const root = document.getElementById('modal-root');
  if (!root) return null;
  const titleId = 'modal-title';
  const bodyEl = h('div', { class: 'modal-body' });
  const closeBtn = h('button', { type: 'button', class: 'icon-btn modal-close', 'aria-label': 'Close dialog', onclick: () => closeModal() }, icon('x'));
  const dialog = h('div', {
    class: `modal${opts.className ? ' ' + opts.className : ''}`,
    role: 'dialog',
    'aria-modal': 'true',
    'aria-labelledby': titleId,
  },
    h('div', { class: 'modal-head' },
      h('div', { class: 'modal-head-text' },
        h('h2', { class: 'modal-title', id: titleId }, opts.title || ''),
        opts.subtitle ? h('p', { class: 'modal-sub' }, opts.subtitle) : null
      ),
      closeBtn
    ),
    bodyEl
  );
  const dismissOnBackdrop = opts.dismissOnBackdrop !== false;
  const overlay = h('div', {
    class: 'modal-overlay',
    onmousedown: (e) => { if (dismissOnBackdrop && e.target === overlay) closeModal(); },
  }, dialog);
  overlay.addEventListener('keydown', (e) => {
    if (e.key !== 'Tab') return;
    const focusables = Array.from(dialog.querySelectorAll('button:not([disabled]), [href], input:not([disabled]), select:not([disabled]), textarea:not([disabled]), [tabindex]:not([tabindex="-1"])'))
      .filter(el => el.offsetParent !== null);
    if (!focusables.length) return;
    const first = focusables[0];
    const last = focusables[focusables.length - 1];
    if (e.shiftKey && document.activeElement === first) { e.preventDefault(); last.focus(); }
    else if (!e.shiftKey && document.activeElement === last) { e.preventDefault(); first.focus(); }
  });

  state.lastFocus = document.activeElement;
  state.modalCleanup = typeof opts.onClose === 'function' ? opts.onClose : null;
  root.replaceChildren(overlay);
  const appRoot = document.getElementById('app');
  if (appRoot && 'inert' in appRoot) appRoot.inert = true;
  document.body.classList.add('modal-open');
  setTimeout(() => {
    if (!dialog.isConnected) return;
    const focusable = dialog.querySelector('.modal-body input, .modal-body select, .modal-body textarea, .modal-body button, .modal-close');
    if (focusable) { try { focusable.focus(); } catch (_) { /* ignore */ } }
  }, 0);
  return { bodyEl, dialog, closeBtn, close: closeModal };
}

function closeModal(immediate) {
  const root = document.getElementById('modal-root');
  if (!root) return;
  const cleanup = state.modalCleanup;
  state.modalCleanup = null;
  if (cleanup) { try { cleanup(); } catch (_) { /* ignore */ } }
  const overlay = root.firstElementChild;
  document.body.classList.remove('modal-open');
  const appRoot = document.getElementById('app');
  if (appRoot && 'inert' in appRoot) appRoot.inert = false;
  if (!overlay) { state.lastFocus = null; return; }
  const focusTarget = state.lastFocus;
  state.lastFocus = null;
  if (immediate) {
    root.replaceChildren();
  } else {
    overlay.classList.add('closing');
    setTimeout(() => { if (overlay.parentNode === root) root.replaceChildren(); }, 160);
  }
  if (focusTarget && typeof focusTarget.focus === 'function' && document.contains(focusTarget)) {
    try { focusTarget.focus(); } catch (_) { /* ignore */ }
  }
}

/* In-app confirmation sheet (replaces window.confirm; focus-trapped and themed). */
function confirmAction(opts) {
  return new Promise((resolve) => {
    let settled = false;
    const finish = (value) => {
      if (settled) return;
      settled = true;
      resolve(value);
      closeModal();
    };
    const modal = openModal({
      title: opts.title || 'Confirm',
      subtitle: opts.message || '',
      className: 'confirm-modal',
      dismissOnBackdrop: false,
      onClose: () => { if (!settled) { settled = true; resolve(false); } },
    });
    if (!modal) { settled = true; resolve(false); return; }
    const cancelBtn = h('button', { type: 'button', class: 'btn btn-paper', onclick: () => finish(false) }, h('span', null, opts.cancelLabel || 'Cancel'));
    const okBtn = h('button', { type: 'button', class: `btn ${opts.danger ? 'btn-danger-soft' : 'btn-coral'}`, onclick: () => finish(true) }, h('span', null, opts.confirmLabel || 'Continue'));
    modal.bodyEl.replaceChildren(h('div', { class: 'confirm-actions' }, cancelBtn, okBtn));
    setTimeout(() => {
      try { (opts.danger ? cancelBtn : okBtn).focus(); } catch (_) { /* ignore */ }
    }, 0);
  });
}

function setButtonBusy(btn, text) {
  if (!btn) return;
  btn.disabled = true;
  btn.replaceChildren(spinner(), h('span', null, text));
}

function resetButton(btn, iconName, text) {
  if (!btn) return;
  btn.disabled = false;
  btn.replaceChildren(icon(iconName), h('span', null, text));
}

/* ---------------------------- Add device --------------------------- */

function openWirelessModal(initialTab, prefillAddress) {
  let activeTab = initialTab === 'direct' ? 'direct' : 'pair';
  let busy = false;
  let closed = false;
  let netInfo = null;
  let netPromise = null;
  const tabsBar = h('div', { class: 'tabs', role: 'tablist', 'aria-label': 'Connection method' });
  const content = h('div', { class: 'tab-content' });
  const tabs = [
    { id: 'pair', label: 'Pair with code', icon: 'link' },
    { id: 'direct', label: 'Direct connect', icon: 'wifi' },
    { id: 'iphone', label: 'Enable Wi-Fi', icon: 'wifi' },
  ];

  function loadNetwork() {
    if (!netPromise) {
      netPromise = api('/api/network')
        .then((res) => { netInfo = res && typeof res === 'object' ? res : {}; })
        .catch(() => { netInfo = { hotspot_candidates: [] }; });
    }
    return netPromise;
  }

  function networkBox(mode, onPick) {
    const slot = h('div', { class: 'network-box' });
    const paint = () => {
      if (closed) return;
      const cands = Array.isArray(netInfo && netInfo.hotspot_candidates) ? netInfo.hotspot_candidates : [];
      if (!cands.length) { slot.replaceChildren(); return; }
      const title = netInfo.tethering ? 'Phone hotspot / tethering detected' : 'On a phone hotspot or Wi-Fi Direct?';
      const gw = netInfo.gateway ? `Default gateway ${netInfo.gateway}${netInfo.interface ? ' via ' + netInfo.interface : ''}. ` : '';
      const rows = cands.slice(0, 6).map(c => h('div', { class: 'suggestion-row' },
        h('div', { class: 'suggestion-info' },
          h('div', { class: 'suggestion-name' }, c.label || 'Phone address'),
          h('div', { class: 'suggestion-addr mono' }, c.address || '')
        ),
        (mode !== 'info' && onPick && c.address)
          ? h('button', {
            type: 'button', class: 'btn btn-paper btn-xs',
            onclick: () => onPick(c.address),
          }, h('span', null, mode === 'pair' ? 'Use host' : 'Use'))
          : null
      ));
      slot.replaceChildren(h('div', { class: 'suggestion-box' },
        h('div', { class: 'suggestion-title' }, title),
        h('div', { class: 'modal-p network-box-copy' }, `${gw}${mode === 'info' ? 'Keep the iPhone and computer on the same network.' : 'Tap a likely phone address to fill the form. For Android wireless debugging, use the port shown on the phone.'}`),
        ...rows
      ));
    };
    slot.replaceChildren(h('div', { class: 'modal-hint' }, icon('wifi'), h('span', null, 'Checking this network for hotspot gateways…')));
    loadNetwork().then(paint);
    return slot;
  }

  function switchTab(id) {
    if (busy || id === activeTab) return;
    activeTab = id;
    renderTabs();
  }

  function renderTabs() {
    if (closed) return;
    tabsBar.replaceChildren(...tabs.map(t => h('button', {
      type: 'button',
      role: 'tab',
      class: `tab${activeTab === t.id ? ' active' : ''}`,
      'aria-selected': activeTab === t.id ? 'true' : 'false',
      onclick: () => switchTab(t.id),
    }, icon(t.icon), h('span', null, t.label))));
    if (activeTab === 'pair') renderPairForm();
    else if (activeTab === 'direct') renderDirectForm();
    else renderIphoneForm();
  }

  function renderPairForm() {
    const host = h('input', { class: 'input', id: 'pair-host', placeholder: '192.168.1.8', inputmode: 'decimal', autocomplete: 'off', spellcheck: 'false', required: true });
    const port = h('input', { class: 'input', id: 'pair-port', placeholder: '37123', inputmode: 'numeric', autocomplete: 'off', required: true });
    const code = h('input', { class: 'input input-code', id: 'pair-code', placeholder: '••••••', inputmode: 'numeric', maxlength: '6', autocomplete: 'one-time-code', required: true });
    code.addEventListener('input', () => { code.value = code.value.replace(/\D/g, '').slice(0, 6); });
    const err = h('div', { class: 'form-error', role: 'alert' });
    const submit = h('button', { type: 'submit', class: 'btn btn-coral btn-block btn-lg' }, icon('link'), h('span', null, 'Pair device'));

    const form = h('form', {
      class: 'form',
      onsubmit: async (e) => {
        e.preventDefault();
        if (busy) return;
        err.textContent = '';
        const hval = host.value.trim();
        const pval = port.value.trim();
        const cval = code.value.trim();
        const portNum = Number(pval);
        if (!hval) { err.textContent = 'Enter the phone’s IP address or hostname.'; host.focus(); return; }
        if (!/^\d+$/.test(pval) || portNum < 1 || portNum > 65535) { err.textContent = 'Enter a valid pairing port (1–65535).'; port.focus(); return; }
        if (!/^\d{6}$/.test(cval)) { err.textContent = 'Enter the 6-digit pairing code shown on the phone.'; code.focus(); return; }

        busy = true;
        setButtonBusy(submit, 'Pairing…');
        try {
          const res = await api('/api/pair/wireless', { method: 'POST', body: { host: hval, port: pval, code: cval } });
          toast((res && res.message) || `Paired with ${hval}`, 'success');
          if (res && res.connected) toast(`Connected to ${res.connected}`, 'success');
          busy = false;
          await forceRefresh(false);
          closeModal();
        } catch (ex) {
          busy = false;
          resetButton(submit, 'link', 'Pair device');
          if (ex && ex.status === 401) return;
          err.textContent = (ex && ex.message) || 'Pairing failed.';
          toast(`Pairing failed: ${(ex && ex.message) || 'unknown error'}`, 'error');
        }
      },
    },
      h('div', { class: 'form-row' },
        h('div', { class: 'form-field grow' }, h('label', { class: 'field-label', for: 'pair-host' }, 'Host / IP address'), host),
        h('div', { class: 'form-field port' }, h('label', { class: 'field-label', for: 'pair-port' }, 'Pairing port'), port)
      ),
      h('div', { class: 'form-field' }, h('label', { class: 'field-label', for: 'pair-code' }, '6-digit pairing code'), code),
      err,
      submit
    );

    content.replaceChildren(
      h('ol', { class: 'steps' },
        h('li', null, 'On the phone, open ', h('strong', null, 'Settings → Developer options → Wireless debugging'), ' (Android 11+).'),
        h('li', null, 'Tap ', h('strong', null, 'Pair device with pairing code'), '.'),
        h('li', null, 'Type the IP address, port, and 6-digit code shown on the phone.')
      ),
      form,
      networkBox('pair', (ip) => { host.value = ip; host.focus(); }),
      h('div', { class: 'modal-hint' },
        icon('info'),
        h('span', null, 'PhoneGlide runs ', h('code', null, 'adb pair'), ' and then connects automatically to the matching wireless debugging service. Both devices must be on the same network — including when the phone is sharing its hotspot.')
      )
    );
  }

  function renderDirectForm() {
    const address = h('input', {
      class: 'input', id: 'connect-address', placeholder: '192.168.1.8:43965',
      value: prefillAddress || '', autocomplete: 'off', spellcheck: 'false', required: true,
    });
    const err = h('div', { class: 'form-error', role: 'alert' });
    const submit = h('button', { type: 'submit', class: 'btn btn-cobalt btn-block btn-lg' }, icon('wifi'), h('span', null, 'Connect'));

    const form = h('form', {
      class: 'form',
      onsubmit: async (e) => {
        e.preventDefault();
        if (busy) return;
        err.textContent = '';
        let value = address.value.trim();
        if (!value) { err.textContent = 'Enter an address like 192.168.1.8:43965.'; address.focus(); return; }
        if (value.indexOf(':') === -1) value = `${value}:5555`;
        const idx = value.lastIndexOf(':');
        const hostPart = value.slice(0, idx).trim();
        const portPart = value.slice(idx + 1).trim();
        const portNum = Number(portPart);
        if (!hostPart || !/^\d+$/.test(portPart) || portNum < 1 || portNum > 65535) {
          err.textContent = 'Enter an address as host:port, for example 192.168.1.8:43965.';
          address.focus();
          return;
        }
        busy = true;
        setButtonBusy(submit, 'Connecting…');
        try {
          const res = await api('/api/connect', { method: 'POST', body: { driver: 'android', address: value } });
          toast((res && res.message) || `Connected to ${value}`, 'success');
          busy = false;
          await refreshAfterMutation();
          closeModal();
        } catch (ex) {
          busy = false;
          resetButton(submit, 'wifi', 'Connect');
          if (ex && ex.status === 401) return;
          err.textContent = (ex && ex.message) || 'Connection failed.';
          toast(`Connect failed: ${(ex && ex.message) || 'unknown error'}`, 'error');
        }
      },
    },
      h('div', { class: 'form-field' }, h('label', { class: 'field-label', for: 'connect-address' }, 'Address (host:port)'), address),
      err,
      submit
    );

    /* mDNS suggestions from the last /api/state poll. */
    const mdns = (state.data && state.data.discovery && state.data.discovery.mdns) || [];
    const mdnsError = (state.data && state.data.discovery && state.data.discovery.mdns_error) || '';
    let suggestions = null;
    if (mdns.length) {
      suggestions = h('div', { class: 'suggestion-box' },
        h('div', { class: 'suggestion-title' }, 'Found on your network (mDNS)'),
        ...mdns.slice(0, 8).map(s => {
          const addr = typeof s.address === 'string' ? s.address : '';
          return h('div', { class: 'suggestion-row' },
            h('div', { class: 'suggestion-info' },
              h('div', { class: 'suggestion-name' }, (typeof s.name === 'string' && s.name) || addr || 'Service'),
              h('div', { class: 'suggestion-addr' }, [addr, typeof s.type === 'string' ? s.type : ''].filter(Boolean).join(' · '))
            ),
            h('button', {
              type: 'button', class: 'btn btn-paper btn-xs', disabled: !addr,
              onclick: () => { address.value = addr; address.focus(); },
            }, h('span', null, 'Use'))
          );
        })
      );
    } else if (mdnsError) {
      suggestions = h('div', { class: 'modal-hint warn' }, icon('alert'), h('span', null, `mDNS discovery: ${mdnsError}`));
    }

    content.replaceChildren(
      h('p', { class: 'modal-p', text: 'Connect to a phone that is already listening for ADB over Wi-Fi. On Android 11+, use the IP address and port shown under Wireless debugging. If you omit the port, 5555 is used.' }),
      form,
      networkBox('direct', (ip) => { address.value = `${ip}:5555`; address.focus(); }),
      suggestions,
      h('div', { class: 'modal-hint' },
        icon('info'),
        h('span', null, 'For a first-time wireless connection, use ', h('strong', null, 'Pair with code'), ' instead. Out and about on a phone hotspot? Join the hotspot, then pair or connect using the gateway address shown above. Only one adb host should control a phone at a time.')
      )
    );
  }

  function renderIphoneForm() {
    const devices = (state.data && Array.isArray(state.data.devices)) ? state.data.devices : [];
    const usbDevices = devices.filter(d => d && d.transport === 'usb' && d.state === 'online' && (d.driver === 'ios' || d.driver === 'android'));
    const wifiDevices = devices.filter(d => d && d.transport === 'wifi' && d.state === 'online');
    const nodes = [];
    nodes.push(h('p', { class: 'modal-p', text: 'Switch a wired phone to wireless so you can unplug the cable. Android enables ADB over Wi-Fi on the current network; iPhone turns on Wi-Fi connections and pairs Apple RemotePairing over the trusted USB cable. Both then work on the same Wi-Fi network or phone hotspot.' }));
    if (wifiDevices.length) {
      nodes.push(notice('success', 'wifi', 'Already wireless', `${wifiDevices.map(d => deviceName(d)).join(', ')} ${wifiDevices.length === 1 ? 'is' : 'are'} available over Wi-Fi / hotspot.`));
    }
    if (usbDevices.length) {
      for (const dev of usbDevices) {
        const isIOS = dev.driver === 'ios';
        const label = isIOS ? 'Enable iPhone Wi-Fi' : 'Switch to Wi-Fi';
        const btn = h('button', { type: 'button', class: 'btn btn-coral btn-block btn-lg' }, icon('wifi'), h('span', null, label));
        const msg = h('div', { class: 'form-error', role: 'alert' });
        btn.addEventListener('click', async () => {
          if (busy) return;
          busy = true;
          msg.textContent = '';
          setButtonBusy(btn, isIOS ? 'Setting up Wi-Fi…' : 'Switching to Wi-Fi…');
          try {
            const res = await api(isIOS ? '/api/ios/wireless' : '/api/android/wireless', { method: 'POST', body: { device_id: dev.id } });
            toast((res && res.message) || 'Wireless enabled', 'success');
            busy = false;
            await forceRefresh(false);
            if (!closed) renderTabs();
          } catch (ex) {
            busy = false;
            resetButton(btn, 'wifi', label);
            if (ex && ex.status === 401) return;
            msg.textContent = (ex && ex.message) || 'Could not switch this device to Wi-Fi.';
          }
        });
        nodes.push(h('div', { class: 'card', style: 'padding:14px;display:grid;gap:10px' },
          h('div', null,
            h('div', { class: 'feature-row-title' }, deviceName(dev)),
            h('div', { class: 'feature-row-desc' }, `${dev.os} · USB connected · ${isIOS ? 'Wi-Fi + RemotePairing' : 'ADB over Wi-Fi'}`)
          ),
          btn,
          msg
        ));
      }
      nodes.push(h('div', { class: 'modal-hint' },
        icon('info'),
        h('span', null, 'Keep both devices on the same Wi-Fi network or phone hotspot. After switching, unplug the cable; PhoneGlide reconnects automatically when you press Refresh. Android wireless debugging must stay enabled on the phone.')
      ));
    } else {
      nodes.push(notice('info', 'phone', 'Connect a phone by USB once',
        'Plug the phone in with a cable and trust this computer, then open this tab and press the wireless button. After that it works wirelessly on the same Wi-Fi network or phone hotspot.'));
    }
    nodes.push(networkBox('info', null));
    content.replaceChildren(...nodes);
  }

  const modal = openModal({
    title: 'Add a device',
    subtitle: 'Pair over Wi-Fi, connect directly, or set up an iPhone for wireless use.',
    onClose: () => { busy = false; closed = true; },
  });
  if (!modal) return;
  modal.bodyEl.replaceChildren(tabsBar, content);
  renderTabs();
}

/* ---------------------------- Bluetooth ---------------------------- */

const FEATURE_DEFS = [
  ['mirror', 'Mirroring', 'Start phone mirror sessions, app windows, desktop displays, and iOS mirroring.', 'Screen & input'],
  ['control', 'Remote control', 'Send keyboard and pointer input. When off, Android mirror windows are watch-only.', 'Screen & input'],
  ['multi_window', 'Multi-window apps', 'Open each Android app on its own virtual display in its own window.', 'Screen & input'],
  ['virtual_display', 'Desktop displays', 'Create Android desktop-mode virtual display windows.', 'Screen & input'],
  ['screenshots', 'Screenshots', 'Capture screenshots from connected phones.', 'Screen & input'],
  ['apps', 'App launching', 'Show installed apps and launch them on the phone or in app windows.', 'Apps & files'],
  ['files', 'File access', 'Browse, upload, download, and delete files on the phone.', 'Apps & files'],
  ['clipboard', 'Clipboard sync', 'Read and write the clipboard on iOS 27+ devices using CoreDevice.', 'Sharing'],
  ['audio', 'Audio forwarding', 'Play phone audio on the computer. When off, new sessions start muted.', 'Sharing'],
  ['wireless', 'Wireless connections', 'Pair and connect over Wi-Fi, including Bluetooth-assisted setup.', 'Connections'],
  ['bluetooth', 'Bluetooth setup', 'Scan and pair nearby Bluetooth devices and join a phone hotspot/PAN.', 'Connections'],
  ['ios_coredevice', 'iPhone CoreDevice', 'Mirror, control, list apps, sync clipboard, and take screenshots on iOS 27+ (Developer Mode + DDI).', 'iPhone'],
  ['airplay', 'AirPlay fallback', 'Passive screen mirroring for older iPhones using UxPlay. No remote control.', 'iPhone'],
];
const FEATURE_GROUPS = ['Screen & input', 'Apps & files', 'Sharing', 'Connections', 'iPhone'];

async function openFeaturesModal() {
  let features = null;
  let currentDecoder = 'native';
  let currentQuality = 'auto';
  try {
    const res = await api('/api/settings');
    features = (res && res.features) || {};
    if (res && (res.ios_decoder === 'native' || res.ios_decoder === 'webcodecs' || res.ios_decoder === 'auto')) currentDecoder = res.ios_decoder;
    if (res && ['auto', 'high_fps', 'balanced', 'sharp', 'data_saver'].includes(res.mirror_quality)) currentQuality = res.mirror_quality;
  } catch (e) {
    if (e && e.status !== 401) toast(`Could not load features: ${(e && e.message) || 'unknown error'}`, 'error');
    return;
  }
  const modal = openModal({
    title: 'Features',
    subtitle: 'Choose which capabilities are available on this computer. Changes apply to every connected device.',
    className: 'modal-wide features-modal',
    dismissOnBackdrop: false,
  });
  if (!modal) return;
  const errorEl = h('div', { class: 'form-error', role: 'alert' });
  const inputs = {};
  const groups = FEATURE_GROUPS.map(groupName => {
    const rows = FEATURE_DEFS.filter(def => def[3] === groupName).map(([key, label, desc]) => {
      const input = h('input', { type: 'checkbox', id: 'feature-' + key, checked: features[key] !== false });
      inputs[key] = input;
      return h('label', { class: 'feature-row', for: 'feature-' + key },
        input,
        h('span', { class: 'feature-copy' },
          h('span', { class: 'feature-row-title' }, label),
          h('span', { class: 'feature-row-desc' }, desc)
        )
      );
    });
    return h('div', { class: 'feature-group' },
      h('div', { class: 'feature-group-title' }, groupName),
      rows
    );
  });
  const decoderOptions = [
    ['native', 'Native decode (works everywhere)'],
    ['webcodecs', 'Browser HEVC (WebCodecs)'],
    ['auto', 'Auto (HEVC on macOS, Native elsewhere)'],
  ];
  const decoderSelect = h('select', { class: 'input feature-select', id: 'ios-decoder' },
    decoderOptions.map(([value, label]) => h('option', { value, selected: value === currentDecoder }, label))
  );
  decoderSelect.value = currentDecoder;
  const qualityOptions = [
    ['auto', 'Adaptive (auto-tune to bandwidth)'],
    ['high_fps', 'High FPS (lower latency, lighter frames)'],
    ['balanced', 'Balanced (crisp, moderate bandwidth)'],
    ['sharp', 'Sharp (best detail, more bandwidth)'],
    ['data_saver', 'Data saver (slow links / hotspot)'],
  ];
  const qualitySelect = h('select', { class: 'input feature-select', id: 'mirror-quality' },
    qualityOptions.map(([value, label]) => h('option', { value, selected: value === currentQuality }, label))
  );
  qualitySelect.value = currentQuality;
  groups.push(h('div', { class: 'feature-group' },
    h('div', { class: 'feature-group-title' }, 'Mirror performance'),
    h('div', { class: 'feature-row feature-select-row' },
      h('span', { class: 'feature-copy' },
        h('span', { class: 'feature-row-title' }, 'Mirror quality'),
        h('span', { class: 'feature-row-desc' }, 'Used by Android mirror windows and new iPhone streams. Adaptive lowers resolution, quality, and frame rate when bandwidth is tight — including phone hotspots and slow Wi-Fi. You can also change it from the iPhone viewer toolbar.')
      ),
      qualitySelect
    )
  ));
  groups.push(h('div', { class: 'feature-group' },
    h('div', { class: 'feature-group-title' }, 'iPhone mirror decoder'),
    h('div', { class: 'feature-row feature-select-row' },
      h('span', { class: 'feature-copy' },
        h('span', { class: 'feature-row-title' }, 'Decoder for new iPhone mirror sessions'),
        h('span', { class: 'feature-row-desc' }, 'Native decodes on this computer and works in every browser. Browser HEVC uses pymobiledevice3 serve-web and needs browser WebCodecs HEVC support.')
      ),
      decoderSelect
    )
  ));
  const cancelBtn = h('button', { type: 'button', class: 'btn btn-paper', onclick: () => closeModal() }, h('span', null, 'Cancel'));
  const saveBtn = h('button', { type: 'button', class: 'btn btn-coral' }, icon('check'), h('span', null, 'Save'));
  saveBtn.addEventListener('click', async () => {
    errorEl.textContent = '';
    const updates = {};
    for (const key of Object.keys(inputs)) updates[key] = inputs[key].checked;
    const activeSessions = ((state.data && state.data.sessions) || []).filter(s => s.state === 'running' || s.state === 'starting');
    const gating = ['mirror', 'multi_window', 'virtual_display', 'ios_coredevice', 'airplay'];
    const turningOffGating = gating.some(k => updates[k] === false && features[k] !== false);
    if (activeSessions.length && turningOffGating) {
      const ok = await confirmAction({
        title: 'Turn off features with active sessions?',
        message: 'Existing windows stay open until you stop them. New sessions that need these features will be unavailable.',
        confirmLabel: 'Turn Off',
        danger: true,
      });
      if (!ok) return;
    }
    setButtonBusy(saveBtn, 'Saving…');
    try {
      await api('/api/settings', { method: 'PATCH', body: { features: updates, ios_decoder: decoderSelect.value, mirror_quality: qualitySelect.value } });
      toast('Features updated', 'success');
      await forceRefresh(false);
      closeModal();
    } catch (e) {
      resetButton(saveBtn, 'check', 'Save');
      if (e && e.status === 401) return;
      errorEl.textContent = (e && e.message) || 'Could not save features.';
    }
  });
  modal.bodyEl.replaceChildren(
    h('div', { class: 'feature-list' }, groups),
    errorEl,
    h('div', { class: 'modal-actions feature-actions' }, cancelBtn, saveBtn)
  );
}

function openBluetoothModal() {
  const ui = { status: null, loading: true, error: '', scanning: false, busy: {}, timer: null, closed: false };
  const shell = h('div', { class: 'bt-shell' });
  const modal = openModal({
    title: 'Bluetooth setup',
    subtitle: 'Pair a phone over Bluetooth, then join its Bluetooth PAN to bootstrap wireless ADB.',
    className: 'modal-wide modal-bt',
    onClose: () => {
      ui.closed = true;
      if (ui.timer) { clearInterval(ui.timer); ui.timer = null; }
    },
  });
  if (!modal) return;
  modal.bodyEl.appendChild(shell);

  function renderBt() {
    if (ui.closed) return;
    const st = ui.status;
    if (!st) {
      if (ui.loading) {
        shell.replaceChildren(h('div', { class: 'list-state' }, spinner(), h('span', null, 'Checking Bluetooth status…')));
        return;
      }
      shell.replaceChildren(
        notice('error', 'alert', 'Bluetooth status unavailable', ui.error || 'Could not read Bluetooth status from the daemon.'),
        h('div', { class: 'modal-actions' },
          h('button', { type: 'button', class: 'btn btn-paper', onclick: () => loadStatus(true) }, icon('refresh'), h('span', null, 'Retry'))
        )
      );
      return;
    }

    const nodes = [];
    const available = st.available !== false;
    const powered = st.powered !== false;
    const devices = Array.isArray(st.devices) ? st.devices.filter(d => d && typeof d === 'object' && d.address) : [];
    const pan = Array.isArray(st.pan) ? st.pan.filter(p => p && typeof p === 'object') : [];

    if (ui.error) nodes.push(notice('warn', 'alert', 'Bluetooth status refresh failed', `${ui.error} Showing the last known status.`));
    if (st.error) nodes.push(notice('warn', 'alert', 'Bluetooth reported an error', String(st.error)));

    if (!available) {
      nodes.push(h('div', { class: 'bt-status-card card' },
        h('div', { class: 'bt-status-top' },
          h('span', { class: 'sticker state-pill state-offline' }, h('span', { class: 'dot' }), h('span', null, 'Unavailable')),
          h('span', { class: 'meta-text' }, 'Bluetooth-assisted setup is Linux only')
        ),
        h('div', { class: 'bt-status-text' }, 'PhoneGlide uses BlueZ (bluetoothctl) for pairing and NetworkManager (nmcli) to join the phone’s Bluetooth PAN. On this host those tools are not available. Use USB or Wi-Fi pairing instead.')
      ));
      nodes.push(h('div', { class: 'modal-actions' },
        h('button', { type: 'button', class: 'btn btn-paper', onclick: () => loadStatus(true) }, icon('refresh'), h('span', null, 'Re-check'))
      ));
      nodes.push(btNotes());
      shell.replaceChildren(...nodes);
      return;
    }

    /* Adapter status + scan */
    nodes.push(h('div', { class: 'bt-status-card card' },
      h('div', { class: 'bt-status-top' },
        h('span', { class: `sticker state-pill ${powered ? 'state-online' : 'state-offline'}` }, h('span', { class: 'dot' }), h('span', null, powered ? 'Powered' : 'Powered off')),
        h('span', { class: 'meta-text' }, st.name ? `${st.name}${st.address ? ' · ' + st.address : ''}` : (st.address || 'Bluetooth adapter'))
      ),
      !powered ? h('div', { class: 'bt-status-text' }, 'Turn Bluetooth on (for example with bluetoothctl power on or your desktop settings) to scan for phones.') : null,
      h('div', { class: 'bt-scan-row' },
        ui.scanning
          ? h('button', { type: 'button', class: 'btn btn-coral', disabled: true }, spinner(), h('span', null, 'Scanning (8s)…'))
          : h('button', { type: 'button', class: 'btn btn-coral', disabled: !powered, onclick: scanBt }, icon('search'), h('span', null, 'Scan for devices')),
        h('span', { class: 'modal-hint-inline' }, 'Takes about 8 seconds. Put the phone in pairing/discoverable mode first.')
      )
    ));

    /* Devices */
    nodes.push(h('div', { class: 'bt-section-head' },
      h('h3', { class: 'bt-section-title' }, 'Bluetooth devices'),
      h('span', { class: 'count-sticker' }, String(devices.length))
    ));
    if (!devices.length) {
      nodes.push(h('div', { class: 'list-state bt-empty' },
        icon('bluetooth'),
        h('div', { class: 'list-state-body' },
          h('div', { class: 'list-state-title' }, 'No Bluetooth devices yet'),
          h('div', { class: 'list-state-text' }, 'Make the phone discoverable and press Scan for devices.')
        )
      ));
    } else {
      nodes.push(h('div', { class: 'bt-device-list' }, devices.map(dev => {
        const addr = String(dev.address);
        const label = (typeof dev.name === 'string' && dev.name.trim()) ? dev.name : addr;
        const pairKey = `pair:${addr}`;
        const connKey = `conn:${addr}`;
        const pairBusy = Boolean(ui.busy[pairKey]);
        const connBusy = Boolean(ui.busy[connKey]);
        const paired = Boolean(dev.paired);
        const connected = Boolean(dev.connected);
        return h('div', { class: 'bt-device-row' },
          h('div', { class: 'bt-device-info' },
            h('div', { class: 'bt-device-name-row' },
              h('span', { class: 'bt-device-name' }, label),
              paired ? h('span', { class: 'badge badge-ok' }, 'paired') : null,
              connected ? h('span', { class: 'badge badge-info' }, 'connected') : null
            ),
            h('div', { class: 'bt-device-addr mono' }, addr)
          ),
          h('div', { class: 'bt-device-actions' },
            paired
              ? h('button', { type: 'button', class: 'btn btn-paper btn-sm', disabled: true, title: 'Already paired' }, icon('check'), h('span', null, 'Paired'))
              : h('button', {
                type: 'button', class: 'btn btn-paper btn-sm', disabled: pairBusy || connBusy,
                title: `Pair with ${label} using bluetoothctl`,
                onclick: () => btAction(pairKey, async () => {
                  const res = await api('/api/bt/pair', { method: 'POST', body: { address: addr } });
                  toast((res && res.message) || `Paired with ${label}`, 'success');
                }),
              }, pairBusy ? spinner() : icon('link'), h('span', null, pairBusy ? 'Pairing…' : 'Pair')),
            h('button', {
              type: 'button', class: 'btn btn-cobalt btn-sm', disabled: connBusy || pairBusy,
              title: 'Join the phone Bluetooth PAN and try ADB wireless connect on port 5555',
              onclick: () => btAction(connKey, async () => {
                const res = await api('/api/bt/connect', { method: 'POST', body: { address: addr, port: 5555 } });
                toast((res && res.message) || `Connected via ${label}`, 'success');
              }),
            }, connBusy ? spinner() : icon('bolt'), h('span', null, connBusy ? 'Connecting…' : 'Connect ADB'))
          )
        );
      })));
    }

    /* PAN connections */
    nodes.push(h('div', { class: 'bt-section-head' },
      h('h3', { class: 'bt-section-title' }, 'PAN connections'),
      h('span', { class: 'count-sticker' }, String(pan.length))
    ));
    if (!pan.length) {
      nodes.push(h('div', { class: 'bt-pan-empty' }, 'No Bluetooth PAN connections. Enable Bluetooth tethering / Bluetooth hotspot on the phone, then Connect ADB.'));
    } else {
      nodes.push(h('div', { class: 'bt-pan-list' }, pan.map(p => h('div', { class: 'bt-pan-row' },
        h('span', { class: 'bt-pan-name' }, (typeof p.name === 'string' && p.name) || (typeof p.device === 'string' && p.device) || 'PAN connection'),
        h('span', { class: 'bt-pan-device mono' }, typeof p.device === 'string' ? p.device : ''),
        h('span', { class: 'badge badge-info' }, typeof p.state === 'string' ? p.state : 'unknown')
      ))));
    }

    nodes.push(btNotes());
    shell.replaceChildren(...nodes);
  }

  function btNotes() {
    return h('div', { class: 'modal-hint bt-notes' },
      icon('info'),
      h('div', null,
        h('div', null, h('strong', null, 'Linux only. '), 'Pairing uses BlueZ (bluetoothctl) and PAN connections use NetworkManager (nmcli). Other hosts report Bluetooth as unavailable.'),
        h('div', null, 'After pairing, enable Bluetooth tethering on the phone and press Connect ADB. PhoneGlide joins the PAN, finds the phone’s IP, and tries ADB on port 5555.'),
        h('div', null, 'Android 11+ usually prefers Wireless debugging (Pair wireless) because Bluetooth PAN often needs a vendor-specific tethering toggle.')
      )
    );
  }

  async function loadStatus(showLoading) {
    if (showLoading) {
      ui.loading = true;
      ui.error = '';
      renderBt();
    }
    try {
      const st = await api('/api/bt/status');
      if (ui.closed) return;
      ui.status = st && typeof st === 'object' ? st : {};
      ui.error = '';
    } catch (e) {
      if (!e || e.status === 401) { closeModal(true); return; }
      ui.error = e.message || 'Could not read Bluetooth status.';
      if (showLoading) ui.loading = false;
    }
    ui.loading = false;
    if (!ui.closed) renderBt();
  }

  async function scanBt() {
    if (ui.scanning) return;
    ui.scanning = true;
    renderBt();
    try {
      const st = await api('/api/bt/scan', { method: 'POST', body: { seconds: 8 } });
      if (st && typeof st === 'object') {
        ui.status = st;
        ui.error = '';
      }
      toast('Bluetooth scan complete', 'success');
    } catch (e) {
      if (e && e.status === 401) return;
      toast(`Bluetooth scan failed: ${(e && e.message) || 'unknown error'}`, 'error');
    } finally {
      ui.scanning = false;
      if (!ui.closed) renderBt();
    }
  }

  async function btAction(key, fn) {
    if (ui.busy[key]) return;
    ui.busy[key] = true;
    renderBt();
    try {
      await fn();
    } catch (e) {
      if (e && e.status !== 401) toast(`Bluetooth action failed: ${(e && e.message) || 'unknown error'}`, 'error');
    } finally {
      delete ui.busy[key];
      if (!ui.closed) await loadStatus(false);
      refreshAfterMutation();
    }
  }

  renderBt();
  loadStatus(false);
  ui.timer = setInterval(() => {
    if (ui.closed || document.hidden || ui.scanning || Object.keys(ui.busy).length) return;
    loadStatus(false);
  }, 3000);
}

/* ------------------------------------------------------------------ */
/* Shared panel helpers                                                */
/* ------------------------------------------------------------------ */

function deviceChip(dev, id) {
  const name = dev ? deviceName(dev) : (id ? String(id) : 'Device');
  const st = dev && dev.state ? dev.state : 'offline';
  return h('span', { class: 'panel-device-chip', title: (dev && dev.id) || id || '' },
    h('span', { class: `dot state-${st}` }),
    h('span', { class: 'panel-device-name' }, name),
    dev && dev.os ? h('span', { class: 'panel-device-os' }, String(dev.os)) : null
  );
}

function buildPanelHeader(title, iconName, rightNodes) {
  return h('div', { class: 'panel-top' },
    buildMarquee(true),
    h('header', { class: 'panel-header' },
      h('div', { class: 'panel-brand' },
        h('span', { class: 'panel-logo' }, logoSvg(34)),
        h('span', { class: 'panel-brand-name' }, 'PhoneGlide'),
        h('span', { class: 'panel-sep', 'aria-hidden': 'true' }, '/'),
        h('span', { class: 'panel-title' }, icon(iconName), h('span', null, title))
      ),
      h('div', { class: 'panel-header-right' }, rightNodes)
    )
  );
}

function listState(iconNode, text) {
  return h('div', { class: 'list-state' }, iconNode, h('span', null, text));
}

function errorState(title, message, retryFn) {
  return h('div', { class: 'list-state list-error' },
    h('span', { class: 'list-state-icon' }, icon('alert')),
    h('div', { class: 'list-state-body' },
      h('div', { class: 'list-state-title' }, title),
      h('div', { class: 'list-state-text' }, message || 'Something went wrong.'),
      h('button', { type: 'button', class: 'btn btn-paper btn-sm', onclick: retryFn }, icon('refresh'), h('span', null, 'Retry'))
    )
  );
}

/* ------------------------------------------------------------------ */
/* Panel: App drawer                                                   */
/* ------------------------------------------------------------------ */

function setupAppsPanel() {
  stopTimers();
  const root = document.getElementById('app');
  const deviceId = state.panelDeviceId;
  const params = new URLSearchParams(location.search);
  const ui = {
    device: null,
    apps: [],
    loading: true,
    error: '',
    search: '',
    includeSystem: params.get('all') === '1',
    launching: new Set(),
    seq: 0,
    driver: String(deviceId).indexOf('ios:') === 0 ? 'ios' : 'android',
  };

  const chipSlot = h('span', { class: 'slot' });
  const refreshBtn = h('button', { type: 'button', class: 'btn btn-paper btn-sm', onclick: () => load(true) }, icon('refresh'), h('span', null, 'Refresh'));
  const noticeSlot = h('div', { class: 'slot' });

  const searchInput = h('input', {
    class: 'input search-input', id: 'apps-search', type: 'search', placeholder: 'Search apps by name or package…',
    'aria-label': 'Search apps', autocomplete: 'off', spellcheck: 'false',
  });
  searchInput.addEventListener('input', () => { ui.search = searchInput.value; renderList(); });

  const sysCheck = h('input', { type: 'checkbox', checked: ui.includeSystem, id: 'apps-system', class: 'switch-input' });
  sysCheck.addEventListener('change', () => { ui.includeSystem = sysCheck.checked; load(true); });
  const switchLabel = h('label', { class: 'sticker-switch', for: 'apps-system' },
    sysCheck,
    h('span', { class: 'switch-track', 'aria-hidden': 'true' }, h('span', { class: 'switch-knob' })),
    h('span', { class: 'switch-text' }, 'System apps')
  );

  const countEl = h('span', { class: 'result-count', role: 'status' });
  const listEl = h('div', { class: 'app-list', role: 'list' });

  const body = h('div', { class: 'panel-body apps-panel' },
    h('div', { class: 'panel-hero' },
      h('div', null,
        h('div', { class: 'eyebrow' }, copy('APPLICATIONS', 'BOARDING PASS · EVERY APP GETS A WINDOW')),
        h('h1', { class: 'panel-hero-title' }, copy('Apps', ['App ', h('span', { class: 'hl hl-yellow' }, 'drawer')])),
        h('p', { class: 'panel-hero-sub' }, copy(
          'Search installed apps and open them on the phone or in their own windows.',
          'Search installed apps and launch any of them in its own desktop window (Android 10+ with scrcpy 5.x).'
        ))
      )
    ),
    noticeSlot,
    h('div', { class: 'apps-toolbar' },
      h('div', { class: 'search-box' }, icon('search'), searchInput),
      switchLabel,
      countEl
    ),
    listEl
  );

  const shell = h('div', { class: 'panel-root panel-apps' },
    buildPanelHeader(copy('Apps', 'App drawer'), 'grid', [chipSlot, refreshBtn]),
    body
  );
  root.replaceChildren(shell);

  function currentCaps() { return (ui.device && ui.device.capabilities && typeof ui.device.capabilities === 'object') ? ui.device.capabilities : null; }
  function canOpenApps() {
    const caps = currentCaps();
    const online = !ui.device || ui.device.state === 'online';
    if (!online) return false;
    if (caps && caps.apps === false) return false;
    if (ui.driver === 'ios') return true; // CoreDevice launch + mirrored screen
    if (caps && caps.multi_window === false) return false;
    return true;
  }

  function renderHeader() {
    chipSlot.replaceChildren(deviceChip(ui.device, deviceId));
    document.title = `${copy('Apps', 'App drawer')} · ${ui.device ? deviceName(ui.device) : deviceId} — PhoneGlide`;
  }

  function renderNotice() {
    const nodes = [];
    const caps = currentCaps() || {};
    if (ui.driver === 'ios') {
      if (caps.apps === false) {
        nodes.push(notice('warn', 'alert', 'iOS app launching needs CoreDevice',
          'Installed-app listing and launching require iOS 27+, Developer Mode, and a mounted Developer Disk Image. Enable them (pymobiledevice3 mounter auto-mount) or use Mirror phone if it is already available.'));
      } else {
        nodes.push(notice('info', 'phone', 'iOS apps open on the iPhone’s mirrored screen',
          'iOS does not allow separate per-app desktop windows. Opening an app from this drawer launches it on the iPhone and opens the native mirror viewer (iOS 27+ CoreDevice). Only one mirror stream runs per iPhone at a time.'));
      }
    } else if (caps.multi_window === false) {
      nodes.push(notice('warn', 'alert', 'Multiple app windows are not supported on this device',
        'Opening apps in their own windows requires multi-window / virtual display support (Android 10+ with scrcpy 5.x). The Open window buttons are disabled; you can still mirror the main display.'));
    } else if (caps.apps === false) {
      nodes.push(notice('warn', 'alert', 'App launching is not available',
        'This device did not report the apps capability, so app windows cannot be opened.'));
    }
    if (ui.device && ui.device.state && ui.device.state !== 'online') {
      nodes.push(notice('warn', 'alert', `Device is ${STATE_LABELS[ui.device.state] || ui.device.state}`,
        'Reconnect the phone (and accept any authorization prompt) before opening app windows.'));
    }
    noticeSlot.replaceChildren(...nodes);
  }

  function renderList() {
    const canOpen = canOpenApps();
    if (ui.loading) {
      listEl.replaceChildren(listState(spinner(), 'Loading apps…'));
      countEl.textContent = '';
      return;
    }
    if (ui.error) {
      listEl.replaceChildren(errorState('Could not load apps', ui.error, () => load(true)));
      countEl.textContent = '';
      return;
    }
    const q = ui.search.trim().toLowerCase();
    const filtered = ui.apps.filter(a => !q || appTitle(a).toLowerCase().indexOf(q) !== -1 || String(a.label || '').toLowerCase().indexOf(q) !== -1 || a.package.toLowerCase().indexOf(q) !== -1);
    filtered.sort((a, b) => (Number(a.system) - Number(b.system)) || appTitle(a).localeCompare(appTitle(b), undefined, { sensitivity: 'base' }));
    countEl.textContent = `${filtered.length} of ${ui.apps.length} app${ui.apps.length === 1 ? '' : 's'}`;

    if (!filtered.length) {
      listEl.replaceChildren(h('div', { class: 'list-state app-empty' },
        icon('grid'),
        h('div', { class: 'list-state-body' },
          h('div', { class: 'list-state-title' }, ui.apps.length ? 'No matching apps' : 'No apps found'),
          h('div', { class: 'list-state-text' }, ui.apps.length ? 'Try a different search term.' : 'This device did not report any launchable apps.')
        )
      ));
      return;
    }

    listEl.replaceChildren(...filtered.map((app, idx) => {
      const launching = ui.launching.has(app.package);
      const isIOS = ui.driver === 'ios';
      const title = appTitle(app);
      const disabled = !canOpen || launching;
      const reason = !canOpen
        ? (ui.device && ui.device.state !== 'online' ? 'Device is not online' : isIOS ? 'iOS app launching needs CoreDevice' : 'Multi-window is not available on this device')
        : isIOS
          ? `Launch ${title} on the iPhone and show it in the mirror viewer`
          : `Open ${title} in its own window`;
      const initial = (title || '?').trim().charAt(0).toUpperCase() || '?';
      const tone = toneForPackage(app.package);
      const dark = DARK_TONES.has(tone);
      const tile = h('div', {
        class: `app-row app-tile tile-${tone}${dark ? ' tile-dark' : ''}${disabled && !launching ? ' is-disabled' : ''}`,
        role: canOpen ? 'button' : 'listitem',
        tabindex: canOpen && !disabled ? '0' : null,
        title: canOpen ? reason : null,
        onclick: () => { if (canOpen && !disabled) openApp(app); },
        onkeydown: (e) => {
          if (!canOpen || disabled) return;
          if (e.key === 'Enter' || e.key === ' ') { e.preventDefault(); openApp(app); }
        },
      },
        h('div', { class: 'app-tile-top' },
          h('div', { class: 'app-glyph', 'aria-hidden': 'true' }, initial),
          app.system ? h('span', { class: 'badge badge-sys' }, 'system') : null
        ),
        h('div', { class: 'app-info' },
          h('div', { class: 'app-name-row' },
            h('span', { class: 'app-name' }, title)
          ),
          h('div', { class: 'app-pkg mono' }, app.package)
        ),
        h('button', {
          type: 'button', class: 'btn btn-paper app-open-btn',
          disabled, title: reason,
          'aria-label': isIOS ? `${launching ? 'Launching' : 'Launch'} ${title} on the iPhone` : `${launching ? 'Opening' : 'Open'} ${title} in a new window`,
          onclick: (e) => { e.stopPropagation(); openApp(app); },
        }, launching ? spinner() : icon(isIOS ? 'cast' : 'external'), h('span', null, isIOS ? (launching ? 'Launching…' : 'Open on iPhone') : (launching ? 'Opening…' : copy('Open', 'Open window'))))
      );
      tile.style.setProperty('--i', String(Math.min(idx, 12)));
      return tile;
    }));
  }

  async function openApp(app) {
    if (ui.launching.has(app.package) || !canOpenApps()) return;
    ui.launching.add(app.package);
    renderList();
    try {
      if (ui.driver === 'ios') {
        await api(`/api/devices/${encodeURIComponent(deviceId)}/apps/launch`, {
          method: 'POST', body: { package: app.package },
        });
        let active = null;
        try {
          const sessRes = await api('/api/sessions');
          active = ((sessRes && sessRes.sessions) || []).find(s => s.device_id === deviceId && (s.kind === 'ios-mirror' || s.kind === 'ios-native') && (s.state === 'running' || s.state === 'starting'));
        } catch (_) { active = null; }
        if (active) {
          toast(`Launched ${appTitle(app)} on the iPhone`, 'success');
          if (active.url) openSessionUrl(active.url, active.title || 'PhoneGlide Viewer');
        } else {
          const session = await api('/api/sessions', {
            method: 'POST', body: { device_id: deviceId, kind: 'ios-mirror' },
          });
          if (session && session.state === 'error') {
            toast(`Launched ${appTitle(app)} on the iPhone, but the mirror viewer failed: ${session.error || 'unknown error'}`, 'error');
          } else {
            toast(`Launched ${appTitle(app)} on the iPhone`, 'success');
            if (session && session.url) openSessionUrl(session.url, session.title || 'PhoneGlide Viewer');
          }
        }
      } else {
        await api('/api/sessions', {
          method: 'POST',
          body: { device_id: deviceId, kind: 'app', package: app.package, title: appTitle(app) },
        });
        toast(`Opening ${appTitle(app)} in a new window`, 'success');
      }
    } catch (e) {
      if (e && e.status !== 401) toast(`Could not open ${appTitle(app)}: ${(e && e.message) || 'unknown error'}`, 'error');
    } finally {
      ui.launching.delete(app.package);
      if (state.token) renderList();
    }
  }

  async function load(showBusy) {
    const seq = ++ui.seq;
    if (showBusy) {
      ui.loading = true;
      ui.error = '';
      setButtonBusy(refreshBtn, 'Refreshing…');
      renderList();
    } else if (!ui.apps.length) {
      ui.loading = true;
      renderList();
    }
    const appsPath = `/api/devices/${encodeURIComponent(deviceId)}/apps${ui.includeSystem ? '?all=1' : ''}`;
    try {
      const results = await Promise.allSettled([
        api(`/api/devices/${encodeURIComponent(deviceId)}`),
        api(appsPath),
      ]);
      if (seq !== ui.seq) return;
      const devRes = results[0];
      const appsRes = results[1];
      if (devRes.status === 'rejected' && devRes.reason && devRes.reason.status === 401) return;
      if (appsRes.status === 'rejected' && appsRes.reason && appsRes.reason.status === 401) return;
      if (devRes.status === 'fulfilled' && devRes.value && typeof devRes.value === 'object') {
        ui.device = devRes.value;
        if (devRes.value.driver) ui.driver = devRes.value.driver;
      }
      if (appsRes.status === 'fulfilled') {
        const raw = appsRes.value && Array.isArray(appsRes.value.apps) ? appsRes.value.apps : (Array.isArray(appsRes.value) ? appsRes.value : []);
        ui.apps = raw.filter(a => a && typeof a === 'object' && a.package)
          .map(a => ({ package: String(a.package), label: String(a.label || a.package), system: Boolean(a.system) }));
        ui.error = '';
      } else {
        ui.apps = [];
        ui.error = (appsRes.reason && appsRes.reason.message) || 'Could not load apps.';
      }
    } catch (e) {
      if (seq !== ui.seq) return;
      if (e && e.status === 401) return;
      ui.apps = [];
      ui.error = (e && e.message) || 'Could not load apps.';
    } finally {
      if (seq === ui.seq) {
        ui.loading = false;
        resetButton(refreshBtn, 'refresh', 'Refresh');
        if (state.token) { renderHeader(); renderNotice(); renderList(); }
      }
    }
  }

  renderHeader();
  renderNotice();
  load(true);

  /* Light background refresh of device state/capabilities (does not reload apps). */
  const sig = () => {
    const d = ui.device;
    if (!d) return '';
    const c = d.capabilities || {};
    return [d.state, d.driver, d.name, d.os, d.battery, c.apps, c.multi_window, c.mirror, c.files, c.virtual_display, JSON.stringify(c.notes || [])].join('|');
  };
  let lastSig = sig();
  const timer = setInterval(async () => {
    if (document.hidden || !state.token) return;
    try {
      const d = await api(`/api/devices/${encodeURIComponent(deviceId)}`);
      if (!d || typeof d !== 'object') return;
      const oldDriver = ui.driver;
      ui.device = d;
      if (d.driver) ui.driver = d.driver;
      const next = sig();
      if (next !== lastSig || oldDriver !== ui.driver) {
        lastSig = next;
        renderHeader();
        renderNotice();
        renderList();
      }
    } catch (e) {
      if (e && e.status === 401) return;
      /* silent: the explicit Refresh button reports errors */
    }
  }, 5000);
  state.panelTimers.push(timer);
}

/* ------------------------------------------------------------------ */
/* Panel: Files                                                        */
/* ------------------------------------------------------------------ */

function breadcrumbsFor(path) {
  const underSdcard = path === '/sdcard' || path.indexOf('/sdcard/') === 0;
  const base = underSdcard ? '/sdcard' : '/';
  const crumbs = [{ label: underSdcard ? 'sdcard' : '/', path: base }];
  const rest = path.slice(base === '/' ? 1 : base.length).split('/').filter(Boolean);
  let acc = base;
  for (const seg of rest) {
    acc = acc === '/' ? '/' + seg : acc + '/' + seg;
    crumbs.push({ label: seg, path: acc });
  }
  return crumbs;
}

function parentPath(path) {
  if (!path || path === '/' || path === '/sdcard') return null;
  const idx = path.lastIndexOf('/');
  if (idx <= 0) return '/';
  const parent = path.slice(0, idx);
  if (parent === '') return '/';
  if (path.indexOf('/sdcard/') === 0 && parent.length < '/sdcard'.length) return '/sdcard';
  return parent;
}

function setupFilesPanel() {
  stopTimers();
  const root = document.getElementById('app');
  const deviceId = state.panelDeviceId;
  const ui = {
    device: null,
    checking: true,
    unsupported: false,
    deviceError: '',
    path: '/sdcard',
    entries: [],
    loading: false,
    error: '',
    seq: 0,
    uploading: null,
    deleting: new Set(),
    driver: String(deviceId).indexOf('ios:') === 0 ? 'ios' : 'android',
  };

  const chipSlot = h('span', { class: 'slot' });
  const refreshBtn = h('button', { type: 'button', class: 'btn btn-paper btn-sm', onclick: () => loadDevice(true) }, icon('refresh'), h('span', null, 'Refresh'));
  const noticeSlot = h('div', { class: 'slot' });

  const upBtn = h('button', {
    type: 'button', class: 'btn btn-paper btn-sm', title: 'Go to parent folder',
    onclick: () => { const p = parentPath(ui.path); if (p) loadDir(p); },
  }, icon('arrow-up'), h('span', null, 'Up'));

  const crumbsEl = h('nav', { class: 'breadcrumbs', 'aria-label': 'Current path' });

  const uploadInput = h('input', { type: 'file', multiple: true, class: 'visually-hidden', tabindex: '-1', 'aria-hidden': 'true' });
  const uploadBtn = h('button', {
    type: 'button', class: 'btn btn-lime btn-sm', title: 'Upload files to the current folder',
    onclick: () => uploadInput.click(),
  }, icon('upload'), h('span', null, 'Upload'));

  const statusEl = h('div', { class: 'upload-status', role: 'status' });
  const listEl = h('div', { class: 'files-list' });

  const body = h('div', { class: 'panel-body files-panel' },
    h('div', { class: 'panel-hero' },
      h('div', null,
        h('div', { class: 'eyebrow' }, copy('INTERNAL STORAGE', 'CARGO HOLD · /sdcard')),
        h('h1', { class: 'panel-hero-title' }, copy('Files', ['Files ', h('span', { class: 'hl hl-lime' }, 'on board')])),
        h('p', { class: 'panel-hero-sub' }, 'Browse, download, upload, and delete files on the device. Transfers go directly through the local daemon.')
      )
    ),
    noticeSlot,
    h('div', { class: 'files-toolbar' },
      upBtn,
      crumbsEl,
      h('span', { class: 'toolbar-spacer' }),
      uploadBtn,
      uploadInput
    ),
    statusEl,
    listEl
  );

  const shell = h('div', { class: 'panel-root panel-files' },
    buildPanelHeader('Files', 'folder', [chipSlot, refreshBtn]),
    body
  );
  root.replaceChildren(shell);

  function renderHeader() {
    chipSlot.replaceChildren(deviceChip(ui.device, deviceId));
    document.title = `Files · ${ui.device ? deviceName(ui.device) : deviceId} — PhoneGlide`;
  }

  function renderNotice() {
    const nodes = [];
    if (ui.unsupported) {
      nodes.push(notice('warn', 'folder', 'Files are not available for this device',
        ui.driver === 'ios'
          ? 'iOS file access needs additional tooling and is not enabled for this device. Use Mirror phone to view the iPhone, or connect an Android device for file browsing.'
          : 'File browsing is enabled only when the device reports the files capability. It is currently supported on Android devices with ADB access.'));
    } else if (ui.deviceError) {
      nodes.push(notice('error', 'alert', 'Could not load device', ui.deviceError));
    }
    noticeSlot.replaceChildren(...nodes);
  }

  function renderCrumbs() {
    const crumbs = breadcrumbsFor(ui.path || '/sdcard');
    const calm = isCalmTheme();
    const nodes = calm ? [] : [h('span', { class: 'crumb-slash', 'aria-hidden': 'true' }, '/')];
    crumbs.forEach((c, i) => {
      if (i > 0) nodes.push(icon('chevron-right', 'crumb-sep'));
      const label = (calm && i === 0) ? 'Internal Storage' : c.label;
      if (i === crumbs.length - 1) nodes.push(h('span', { class: 'crumb current', 'aria-current': 'page' }, label));
      else nodes.push(h('button', {
        type: 'button', class: 'crumb', title: `Open ${c.path}`,
        onclick: () => { if (!ui.loading && !ui.uploading) loadDir(c.path); },
      }, label));
    });
    crumbsEl.replaceChildren(...nodes);
  }

  function renderStatus() {
    if (ui.uploading) {
      statusEl.replaceChildren(spinner(), h('span', null, `Uploading “${ui.uploading.name}” (${Math.min(ui.uploading.done + 1, ui.uploading.total)} of ${ui.uploading.total})…`));
    } else {
      statusEl.replaceChildren();
    }
  }

  function updateToolbar() {
    const blocked = ui.checking || ui.unsupported || Boolean(ui.uploading);
    const parent = parentPath(ui.path);
    upBtn.disabled = blocked || ui.loading || !parent;
    uploadBtn.disabled = blocked || ui.loading || !ui.device || Boolean(ui.deviceError);
    if (ui.uploading) {
      uploadBtn.replaceChildren(spinner(), h('span', null, `Uploading ${Math.min(ui.uploading.done + 1, ui.uploading.total)}/${ui.uploading.total}…`));
    } else {
      uploadBtn.replaceChildren(icon('upload'), h('span', null, 'Upload'));
    }
    renderCrumbs();
    renderStatus();
  }

  function setRefreshBusy(isBusy) {
    if (isBusy) setButtonBusy(refreshBtn, 'Refreshing…');
    else resetButton(refreshBtn, 'refresh', 'Refresh');
  }

  async function loadDevice(showBusy) {
    if (showBusy) {
      if (!ui.device || ui.unsupported || ui.deviceError) {
        ui.checking = true;
        ui.deviceError = '';
        ui.unsupported = false;
        renderNotice();
      }
      setRefreshBusy(true);
      renderList();
      updateToolbar();
    }
    try {
      const d = await api(`/api/devices/${encodeURIComponent(deviceId)}`);
      ui.device = d && typeof d === 'object' ? d : null;
      if (!ui.device) throw new ApiError('The daemon returned an empty device.', 0);
      if (ui.device.driver) ui.driver = ui.device.driver;
      ui.deviceError = '';
      const caps = (ui.device.capabilities && typeof ui.device.capabilities === 'object') ? ui.device.capabilities : {};
      ui.unsupported = !caps.files;
      ui.checking = false;
      renderHeader();
      renderNotice();
      if (ui.unsupported) {
        ui.entries = [];
        renderList();
        updateToolbar();
        return;
      }
      updateToolbar();
      await loadDir(ui.path || '/sdcard', false);
    } catch (e) {
      if (e && e.status === 401) return;
      ui.checking = false;
      ui.deviceError = (e && e.message) || 'Could not load device.';
      renderHeader();
      renderNotice();
      updateToolbar();
      renderList();
    } finally {
      if (showBusy) setRefreshBusy(false);
    }
  }

  async function loadDir(path, showBusy) {
    const seq = ++ui.seq;
    ui.loading = true;
    ui.error = '';
    if (showBusy) setRefreshBusy(true);
    updateToolbar();
    renderList();
    try {
      const res = await api(`/api/devices/${encodeURIComponent(deviceId)}/files?path=${encodeURIComponent(path)}`);
      if (seq !== ui.seq) return;
      const newPath = res && typeof res.path === 'string' && res.path ? res.path : path;
      ui.path = newPath;
      ui.entries = res && Array.isArray(res.entries)
        ? res.entries.filter(en => en && typeof en === 'object' && typeof en.path === 'string' && typeof en.name === 'string')
        : [];
      ui.error = '';
    } catch (e) {
      if (seq !== ui.seq) return;
      if (e && e.status === 401) return;
      ui.error = (e && e.message) || 'Could not read folder.';
    } finally {
      if (seq === ui.seq) {
        ui.loading = false;
        if (showBusy) setRefreshBusy(false);
        if (state.token) { renderHeader(); updateToolbar(); renderList(); }
      }
    }
  }

  async function deleteEntry(entry) {
    if (ui.deleting.has(entry.path) || ui.uploading) return;
    const ok = await confirmAction({
      title: `Delete “${entry.name}”?`,
      message: 'This permanently removes it from the device and cannot be undone.',
      confirmLabel: 'Delete',
      danger: true,
    });
    if (!ok) return;
    ui.deleting.add(entry.path);
    renderList();
    updateToolbar();
    try {
      await api(`/api/devices/${encodeURIComponent(deviceId)}/files?path=${encodeURIComponent(entry.path)}`, { method: 'DELETE' });
      toast(`Deleted ${entry.name}`, 'success');
    } catch (e) {
      if (e && e.status !== 401) toast(`Delete failed: ${(e && e.message) || 'unknown error'}`, 'error');
    } finally {
      ui.deleting.delete(entry.path);
      if (state.token) await loadDir(ui.path, false);
    }
  }

  uploadInput.addEventListener('change', async () => {
    const files = Array.from(uploadInput.files || []);
    uploadInput.value = '';
    if (!files.length || ui.uploading || ui.unsupported) return;
    const dir = ui.path;
    let failed = 0;
    let uploaded = 0;
    ui.uploading = { total: files.length, done: 0, name: files[0].name };
    updateToolbar();
    renderList();
    for (let i = 0; i < files.length; i++) {
      const file = files[i];
      ui.uploading = { total: files.length, done: i, name: file.name };
      updateToolbar();
      try {
        await api(`/api/devices/${encodeURIComponent(deviceId)}/files?path=${encodeURIComponent(dir)}&name=${encodeURIComponent(file.name)}`, { method: 'PUT', body: file });
        uploaded++;
      } catch (e) {
        if (e && e.status === 401) { ui.uploading = null; return; }
        failed++;
        toast(`Upload failed for ${file.name}: ${(e && e.message) || 'unknown error'}`, 'error');
      }
    }
    ui.uploading = null;
    if (!state.token) return;
    if (uploaded > 0) toast(`Uploaded ${uploaded} file${uploaded === 1 ? '' : 's'} to ${dir}`, 'success');
    updateToolbar();
    await loadDir(ui.path || dir, false);
  });

  function renderList() {
    if (ui.checking) {
      listEl.replaceChildren(listState(spinner(), 'Checking device…'));
      return;
    }
    if (ui.deviceError) {
      listEl.replaceChildren(errorState('Could not load device', ui.deviceError, () => loadDevice(true)));
      return;
    }
    if (ui.unsupported) {
      listEl.replaceChildren(h('div', { class: 'list-state' },
        h('span', { class: 'list-state-icon' }, icon('folder')),
        h('div', { class: 'list-state-body' },
          h('div', { class: 'list-state-title' }, 'File browsing isn’t enabled for this device'),
          h('div', { class: 'list-state-text' }, 'Files are available on Android devices that report the files capability.')
        )
      ));
      return;
    }
    if (ui.loading) {
      listEl.replaceChildren(listState(spinner(), 'Loading folder…'));
      return;
    }
    if (ui.error) {
      listEl.replaceChildren(errorState('Could not open folder', ui.error, () => loadDir(ui.path, false)));
      return;
    }
    const entries = ui.entries.slice().sort((a, b) => (Number(Boolean(b.is_dir)) - Number(Boolean(a.is_dir))) || String(a.name).localeCompare(String(b.name), undefined, { sensitivity: 'base' }));
    if (!entries.length) {
      listEl.replaceChildren(h('div', { class: 'list-state' },
        h('span', { class: 'list-state-icon' }, icon('folder')),
        h('div', { class: 'list-state-body' },
          h('div', { class: 'list-state-title' }, 'This folder is empty'),
          h('div', { class: 'list-state-text' }, 'Upload a file to get started, or go up to the parent folder.')
        )
      ));
      return;
    }
    listEl.replaceChildren(...entries.map(entry => {
      const isDir = Boolean(entry.is_dir);
      const deleting = ui.deleting.has(entry.path);
      const locked = Boolean(ui.uploading) || ui.loading;
      const subParts = [];
      if (entry.modified) subParts.push(formatModifiedDate(entry.modified));
      if (!isDir) subParts.push(formatBytes(entry.size));
      const mainNode = isDir
        ? h('button', {
          type: 'button', class: 'file-main file-open', title: `Open folder ${entry.name}`, disabled: locked,
          onclick: () => loadDir(entry.path),
        },
          h('span', { class: 'file-icon dir' }, icon('folder')),
          h('span', { class: 'file-text' },
            h('span', { class: 'file-name' }, entry.name),
            h('span', { class: 'file-sub' }, subParts.join(' · ') || 'Folder')
          )
        )
        : h('div', { class: 'file-main' },
          h('span', { class: 'file-icon' }, icon('file')),
          h('span', { class: 'file-text' },
            h('span', { class: 'file-name' }, entry.name),
            h('span', { class: 'file-sub' }, subParts.join(' · ') || 'File')
          )
        );
      const downloadHref = `/api/devices/${encodeURIComponent(deviceId)}/files/download?path=${encodeURIComponent(entry.path)}&token=${encodeURIComponent(state.token)}`;
      return h('div', { class: `file-row${isDir ? ' is-dir' : ''}` },
        mainNode,
        h('div', { class: 'file-actions' },
          isDir
            ? null
            : h('a', {
              class: 'icon-btn', href: downloadHref, download: entry.name,
              title: `Download ${entry.name}`, 'aria-label': `Download ${entry.name}`,
            }, icon('download')),
          h('button', {
            type: 'button', class: 'icon-btn danger',
            disabled: deleting || locked,
            title: `Delete ${entry.name}`, 'aria-label': `Delete ${entry.name}`,
            onclick: () => deleteEntry(entry),
          }, deleting ? spinner('sm') : icon('trash'))
        )
      );
    }));
  }

  renderHeader();
  renderNotice();
  updateToolbar();
  loadDevice(true);
}

/* ------------------------------------------------------------------ */
/* Panel: Device details                                               */
/* ------------------------------------------------------------------ */

function detailEntries(detail) {
  if (!detail) return [];
  if (Array.isArray(detail)) {
    return detail.map((item, i) => {
      if (Array.isArray(item)) return { key: String(item[0]), value: item[1] };
      if (item && typeof item === 'object') {
        return { key: String(item.key !== undefined ? item.key : (item.name !== undefined ? item.name : i)), value: item.value !== undefined ? item.value : item };
      }
      return { key: String(i), value: item };
    });
  }
  if (typeof detail === 'object') {
    return Object.keys(detail).map(k => ({ key: k, value: detail[k] }));
  }
  return [{ key: 'detail', value: detail }];
}

function formatDetailValue(value) {
  if (value === null || value === undefined || value === '') return '—';
  if (typeof value === 'boolean') return value ? 'yes' : 'no';
  if (typeof value === 'object') {
    try { return JSON.stringify(value); } catch (_) { return String(value); }
  }
  return String(value);
}

function setupDevicePanel() {
  stopTimers();
  const root = document.getElementById('app');
  const deviceId = state.panelDeviceId;
  const ui = { device: null, loading: true, error: '', mirroring: false, disconnecting: false, iosWireless: false, androidWireless: false, lastJson: '', seq: 0 };

  const chipSlot = h('span', { class: 'slot' });
  const refreshBtn = h('button', { type: 'button', class: 'btn btn-paper btn-sm', onclick: () => load(true) }, icon('refresh'), h('span', null, 'Refresh'));
  const bodySlot = h('div', { class: 'panel-body-slot' });

  const shell = h('div', { class: 'panel-root panel-device' },
    buildPanelHeader('Device details', 'info', [chipSlot, refreshBtn]),
    bodySlot
  );
  root.replaceChildren(shell);

  function renderHeader() {
    chipSlot.replaceChildren(deviceChip(ui.device, deviceId));
    document.title = `Device details · ${ui.device ? deviceName(ui.device) : deviceId} — PhoneGlide`;
  }

  async function mirror() {
    const dev = ui.device;
    if (!dev || ui.mirroring) return;
    const caps = dev.capabilities || {};
    if (caps.mirror === false) { toast('Mirroring is not supported on this device', 'error'); return; }
    if (dev.state !== 'online') { toast('Device is not online', 'error'); return; }
    ui.mirroring = true;
    render();
    try {
      const session = await api('/api/sessions', { method: 'POST', body: { device_id: deviceId, kind: 'mirror' } });
      toast(`Started ${session && session.title ? session.title : 'mirror'}`, 'success');
      if (session && typeof session.url === 'string' && session.url) {
        openSessionUrl(session.url, session.title || 'PhoneGlide Viewer');
      }
    } catch (e) {
      if (e && e.status !== 401) toast(`Mirror failed: ${(e && e.message) || 'unknown error'}`, 'error');
    } finally {
      ui.mirroring = false;
      if (state.token) render();
    }
  }

  async function enableIOSWireless() {
    const dev = ui.device;
    if (!dev || ui.iosWireless) return;
    ui.iosWireless = true;
    render();
    try {
      const res = await api('/api/ios/wireless', { method: 'POST', body: { device_id: deviceId } });
      toast((res && res.message) || 'iPhone Wi-Fi enabled', res && res.wireless ? 'success' : 'info');
      await forceRefresh(false);
      await load(false);
    } catch (e) {
      if (e && e.status !== 401) toast(`Wi-Fi setup failed: ${(e && e.message) || 'unknown error'}`, 'error');
    } finally {
      ui.iosWireless = false;
      if (state.token) render();
    }
  }

  async function enableAndroidWireless() {
    const dev = ui.device;
    if (!dev || ui.androidWireless) return;
    ui.androidWireless = true;
    render();
    try {
      const res = await api('/api/android/wireless', { method: 'POST', body: { device_id: deviceId } });
      toast((res && res.message) || 'Switched to Wi-Fi', 'success');
      await forceRefresh(false);
      await load(false);
    } catch (e) {
      if (e && e.status !== 401) toast(`Wi-Fi switch failed: ${(e && e.message) || 'unknown error'}`, 'error');
    } finally {
      ui.androidWireless = false;
      if (state.token) render();
    }
  }

  async function disconnect() {
    const dev = ui.device;
    if (!dev || ui.disconnecting) return;
    const ok = await confirmAction({
      title: `Disconnect ${deviceName(dev)}?`,
      message: 'Open mirror windows are not closed automatically.',
      confirmLabel: 'Disconnect',
      danger: true,
    });
    if (!ok) return;
    ui.disconnecting = true;
    render();
    try {
      await api('/api/disconnect', { method: 'POST', body: { device_id: deviceId } });
      toast(`Disconnected ${deviceName(dev)}`, 'success');
      await load(false);
    } catch (e) {
      if (e && e.status !== 401) toast(`Disconnect failed: ${(e && e.message) || 'unknown error'}`, 'error');
    } finally {
      ui.disconnecting = false;
      if (state.token) render();
    }
  }

  function render() {
    if (state.token) renderHeader();
    if (!ui.device) {
      if (ui.loading) {
        bodySlot.replaceChildren(h('div', { class: 'panel-body' }, listState(spinner(), 'Loading device details…')));
      } else {
        bodySlot.replaceChildren(h('div', { class: 'panel-body' },
          errorState('Could not load device details', ui.error || 'The device may have been disconnected.', () => load(true))
        ));
      }
      return;
    }
    const dev = ui.device;
    const caps = (dev.capabilities && typeof dev.capabilities === 'object') ? dev.capabilities : {};
    const notes = Array.isArray(caps.notes) ? caps.notes.filter(n => typeof n === 'string' && n.trim()) : [];
    const isIOS = dev.driver === 'ios';
    const online = dev.state === 'online';
    const isWireless = dev.transport === 'wifi' || dev.transport === 'bluetooth';
    const batteryKnown = typeof dev.battery === 'number' && dev.battery >= 0;
    const details = detailEntries(dev.detail);

    const rows = [
      ['Device ID', String(dev.id || '—')],
      ['Driver', String(dev.driver || '—')],
      ['Name', String(dev.name || '—')],
      ['Model', String(dev.model || '—')],
      ['OS', String(dev.os || '—')],
      ['Serial', String(dev.serial || '—')],
      ['Transport', TRANSPORT_LABELS[dev.transport] || String(dev.transport || '—')],
      ['Address', String(dev.address || '—')],
      ['State', STATE_LABELS[dev.state] || String(dev.state || '—')],
      ['Battery', batteryKnown ? `${dev.battery}%` : '—'],
    ];

    const actions = h('div', { class: 'panel-hero-actions' },
      h('button', {
        type: 'button', class: 'btn btn-coral',
        disabled: ui.mirroring || caps.mirror === false || !online,
        title: caps.mirror === false ? 'Mirroring is not supported on this device' : !online ? 'Device is not online' : 'Start a mirror session',
        onclick: mirror,
      }, ui.mirroring ? spinner() : icon('cast'), h('span', null, ui.mirroring ? 'Starting…' : 'Mirror phone')),
      h('button', {
        type: 'button', class: 'btn btn-yellow', disabled: !online || (caps.apps === false && !isIOS), title: 'Open the App drawer panel',
        onclick: () => openPanel('apps', dev.id || deviceId),
      }, icon('grid'), h('span', null, 'App drawer')),
      caps.files === true
        ? h('button', { type: 'button', class: 'btn btn-lime', onclick: () => openPanel('files', dev.id || deviceId) }, icon('folder'), h('span', null, 'Files'))
        : null,
      isIOS && !isWireless && online
        ? h('button', {
          type: 'button', class: 'btn btn-sky', disabled: ui.iosWireless || ui.mirroring,
          title: 'Enable Wi-Fi connections and RemotePairing over USB so this iPhone stays available after unplugging',
          onclick: enableIOSWireless,
        }, ui.iosWireless ? spinner() : icon('wifi'), h('span', null, ui.iosWireless ? 'Setting up Wi-Fi…' : 'Enable iPhone Wi-Fi'))
        : null,
      !isIOS && !isWireless && online
        ? h('button', {
          type: 'button', class: 'btn btn-sky', disabled: ui.androidWireless || ui.mirroring,
          title: 'Restart ADB in TCP mode and connect over Wi-Fi so you can unplug the USB cable',
          onclick: enableAndroidWireless,
        }, ui.androidWireless ? spinner() : icon('wifi'), h('span', null, ui.androidWireless ? 'Switching to Wi-Fi…' : 'Switch to Wi-Fi'))
        : null,
      isWireless && online && !isIOS
        ? h('button', {
          type: 'button', class: 'btn btn-paper', disabled: ui.disconnecting || ui.mirroring,
          onclick: disconnect,
        }, ui.disconnecting ? spinner() : icon('exit'), h('span', null, ui.disconnecting ? 'Disconnecting…' : 'Disconnect'))
        : null
    );

    const content = h('div', { class: 'panel-body device-panel' },
      ui.error ? notice('warn', 'alert', 'Refresh failed', `${ui.error} Showing the last known details.`) : null,
      h('section', { class: `device-poster driver-${isIOS ? 'ios' : (dev.driver || 'android')}` },
        h('span', { class: 'poster-sparkle ps1', 'aria-hidden': 'true' }, icon('sparkle')),
        h('span', { class: 'poster-sparkle ps2', 'aria-hidden': 'true' }, icon('star')),
        h('div', { class: 'device-hero-id' },
          h('div', { class: `device-avatar lg${online ? '' : ' offline'}` }, icon('phone')),
          h('div', { class: 'device-poster-text' },
            h('div', { class: 'hero-kicker' }, icon('bolt'), h('span', null, 'DEVICE SPEC SHEET')),
            h('div', { class: 'device-title-row' },
              h('h1', { class: 'panel-hero-title poster-name' }, deviceName(dev)),
              h('span', { class: `sticker state-pill state-${dev.state || 'offline'}` }, h('span', { class: 'dot' }), h('span', null, STATE_LABELS[dev.state] || dev.state || 'Offline'))
            ),
            h('p', { class: 'panel-hero-sub poster-sub' }, [dev.model, dev.os, dev.driver ? `${dev.driver} driver` : ''].filter(Boolean).join(' · ') || String(dev.id || ''))
          )
        ),
        actions
      ),
      isIOS ? h('div', { class: 'notice notice-ios' },
        h('span', { class: 'notice-icon' }, icon('phone')),
        h('div', { class: 'notice-body' },
          h('div', { class: 'notice-title' }, 'iOS 27+ CoreDevice'),
          h('div', { class: 'notice-text' }, 'Mirroring and control use pymobiledevice3 CoreDevice (native server-side decode by default). Requires Developer Mode and a mounted matching Developer Disk Image. Use Enable iPhone Wi-Fi to stay connected after unplugging; older iPhones can use the optional AirPlay fallback (passive).')
        )
      ) : null,
      h('div', { class: 'detail-grid' },
        h('section', { class: 'card detail-card detail-yellow' },
          h('h2', { class: 'detail-card-title' }, h('span', { class: 'icon-block coral' }, icon('info')), h('span', null, 'The basics')),
          h('dl', { class: 'kv-list' }, rows.map(([k, v]) => [
            h('dt', { class: 'kv-key' }, k),
            h('dd', { class: 'kv-value' + (k === 'Device ID' || k === 'Serial' || k === 'Address' ? ' mono' : '') }, v),
          ]))
        ),
        h('section', { class: 'card detail-card detail-sky' },
          h('h2', { class: 'detail-card-title' }, h('span', { class: 'icon-block yellow' }, icon('bolt')), h('span', null, 'Capabilities')),
          buildCapChips(caps).length
            ? h('div', { class: 'cap-row' }, buildCapChips(caps))
            : h('div', { class: 'detail-empty' }, 'No capability information reported.'),
          notes.length ? h('div', { class: 'cap-notes' }, notes.map(n => h('div', { class: 'cap-note' }, icon('info'), h('span', null, n)))) : null
        )
      ),
      h('section', { class: 'card detail-card detail-paper' },
        h('h2', { class: 'detail-card-title' }, h('span', { class: 'icon-block lime' }, icon('tools')), h('span', null, 'Driver data')),
        details.length
          ? h('dl', { class: 'kv-list kv-wide' }, details.map(entry => [
            h('dt', { class: 'kv-key' }, entry.key),
            h('dd', { class: 'kv-value' }, formatDetailValue(entry.value)),
          ]))
          : h('div', { class: 'detail-empty' }, 'No driver-specific data reported.')
      )
    );
    bodySlot.replaceChildren(content);
  }

  async function load(showBusy) {
    const seq = ++ui.seq;
    if (showBusy) {
      setButtonBusy(refreshBtn, 'Refreshing…');
      if (!ui.device) { ui.loading = true; render(); }
    }
    try {
      const d = await api(`/api/devices/${encodeURIComponent(deviceId)}`);
      if (seq !== ui.seq) return;
      if (!d || typeof d !== 'object') throw new ApiError('The daemon returned an empty device.', 0);
      ui.device = d;
      ui.error = '';
      ui.lastJson = JSON.stringify(d);
    } catch (e) {
      if (seq !== ui.seq) return;
      if (e && e.status === 401) return;
      ui.error = (e && e.message) || 'Could not load device details.';
    } finally {
      if (seq === ui.seq) {
        ui.loading = false;
        resetButton(refreshBtn, 'refresh', 'Refresh');
        if (state.token) render();
      }
    }
  }

  render();
  load(true);

  const timer = setInterval(async () => {
    if (document.hidden || !state.token || ui.mirroring || ui.disconnecting || ui.loading) return;
    try {
      const d = await api(`/api/devices/${encodeURIComponent(deviceId)}`);
      if (!d || typeof d !== 'object') return;
      const next = JSON.stringify(d);
      const hadError = Boolean(ui.error);
      if (next === ui.lastJson && !hadError) return;
      ui.device = d;
      ui.error = '';
      ui.lastJson = next;
      if (state.token) render();
    } catch (e) {
      if (!e || e.status === 401) return;
      const message = e.message || 'Could not refresh device details.';
      if (ui.error !== message) { ui.error = message; if (state.token) render(); }
    }
  }, 2500);
  state.panelTimers.push(timer);
}

/* ------------------------------------------------------------------ */
/* Panel boot                                                          */
/* ------------------------------------------------------------------ */

function startPanel() {
  stopTimers();
  if (state.panel === 'apps') setupAppsPanel();
  else if (state.panel === 'files') setupFilesPanel();
  else if (state.panel === 'device') setupDevicePanel();
  else startMain();
}

/* ------------------------------------------------------------------ */
/* Go                                                                  */
/* ------------------------------------------------------------------ */

if (document.readyState === 'loading') {
  document.addEventListener('DOMContentLoaded', init);
} else {
  init();
}
