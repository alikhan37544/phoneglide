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
const REQUIRED_TOOLS = new Set(['adb', 'scrcpy']);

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
function androidMirrorSpec(profile, transport, includeProfile) {
  const key = MIRROR_QUALITY_LABELS[profile] ? profile : 'auto';
  let label = MIRROR_QUALITY_LABELS[key] || 'Adaptive';
  let spec;
  switch (key) {
    case 'high_fps': spec = '1600 px · 12 Mbps · 120 fps'; break;
    case 'balanced': spec = '1280 px · 4 Mbps · 60 fps'; break;
    case 'sharp': spec = '1920 px · 12 Mbps · 60 fps'; break;
    case 'data_saver': spec = '720 px · 800 kbps · 30 fps'; break;
    default: spec = 'full size · 8 Mbps · 60 fps'; break;
  }
  return includeProfile === false ? spec : `${label} · ${spec}`;
}
const STATE_LABELS = { online: 'Online', offline: 'Offline', unauthorized: 'Unauthorized', pairing: 'Pairing', starting: 'Starting', running: 'Running', exited: 'Exited', stopped: 'Stopped', error: 'Error' };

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
  command: '<path d="M8 8h8v8H8z"/><path d="M8 8V6a2 2 0 1 0-2 2h2M16 8V6a2 2 0 1 1 2 2h-2M8 16v2a2 2 0 1 1-2-2h2M16 16v2a2 2 0 1 0 2-2h-2"/>',
  copy: '<rect x="8.5" y="8.5" width="11" height="11" rx="2"/><path d="M15.5 8.5V6A1.5 1.5 0 0 0 14 4.5H6A1.5 1.5 0 0 0 4.5 6v8A1.5 1.5 0 0 0 6 15.5h2.5"/>',
  aurora: '<path d="M3.5 16.5c2.8-5.5 5.6-5.5 8.5-2s5.7 3.5 8.5-2"/><path d="M3.5 20c2.8-3.8 5.6-3.8 8.5-1s5.7 2.4 8.5-1"/><path d="M4.5 11.5c2.6-4.5 4.8-4.5 7.5-2s5 2.6 7.5-1.8"/><path d="M17.5 3.5v2M16.5 4.5h2"/>',
  flame: '<path d="M12 21.5c3.9 0 6.8-2.8 6.8-6.7 0-2.8-1.7-4.8-3.8-6.8.2 2.1-.7 3.4-1.9 4.2.2-3.9-1.8-7-5.1-9.7 0 4-1.6 6.3-2.7 8.7-.9 2.1-.6 4.3.4 6.9 1 2.1 3.4 3.4 6.3 3.4Z"/><path d="M12 21.5c-1.7 0-3-1.4-3-3.2 0-1.8 1.4-2.7 2.2-4.3 1.4 1.3 3.8 2.3 3.8 4.5 0 1.6-1.3 3-3 3Z"/>',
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

/* Precision-instrument empty-state illustration for the calm themes (styled by theme-v2.css). */
const ORBIT_ILLUSTRATION = `
  <g class="illo-orbit illo-orbit-a">
    <ellipse cx="380" cy="132" rx="322" ry="92" transform="rotate(-10 380 132)"/>
    <circle class="illo-node" cx="78" cy="78" r="5"/>
    <circle class="illo-node illo-node-b" cx="684" cy="176" r="4"/>
  </g>
  <g class="illo-orbit illo-orbit-b">
    <ellipse cx="380" cy="132" rx="236" ry="66" transform="rotate(9 380 132)"/>
    <circle class="illo-node illo-node-c" cx="596" cy="98" r="4"/>
  </g>
  <g class="illo-phone" transform="translate(380 132) rotate(-7)">
    <rect class="illo-phone-body" x="-58" y="-106" width="116" height="212" rx="25"/>
    <rect class="illo-phone-screen" x="-47" y="-94" width="94" height="188" rx="15"/>
    <rect class="illo-phone-notch" x="-15" y="-90" width="30" height="5" rx="2.5"/>
    <rect class="illo-ui-block illo-ui-a" x="-34" y="-68" width="36" height="36" rx="9"/>
    <rect class="illo-ui-block illo-ui-b" x="8" y="-68" width="26" height="36" rx="9"/>
    <rect class="illo-ui-block illo-ui-c" x="-34" y="-24" width="68" height="10" rx="5"/>
    <rect class="illo-ui-block illo-ui-d" x="-34" y="-6" width="46" height="10" rx="5"/>
    <rect class="illo-ui-block illo-ui-e" x="-34" y="22" width="68" height="38" rx="10"/>
    <rect class="illo-home-bar" x="-17" y="80" width="34" height="4" rx="2"/>
    <path class="illo-scan" d="M-47 54 H47"/>
  </g>
  <g class="illo-glider" transform="translate(600 52) rotate(8)">
    <path d="M0 18 54 0 36 42 21 27Z"/>
    <path class="illo-glider-line" d="M21 27 54 0"/>
  </g>
  <g class="illo-spark">
    <path d="M128 184c1.4 8.8 5.7 13.1 14.5 14.5-8.8 1.4-13.1 5.7-14.5 14.5-1.4-8.8-5.7-13.1-14.5-14.5 8.8-1.4 13.1-5.7 14.5-14.5Z"/>
    <path class="illo-spark-b" d="M642 214c1 6.3 4.1 9.4 10.4 10.4-6.3 1-9.4 4.1-10.4 10.4-1-6.3-4.1-9.4-10.4-10.4 6.3-1 9.4-4.1 10.4-10.4Z"/>
  </g>
`;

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
  modalStack: [],
  lastFocus: null,
  resetScroll: false,
  stateSeq: 0,
  entering: true,
  depsDismissedKey: '',
  depsPrompt: null,
  depsWasBusy: false,
};

const pending = {
  launches: new Set(),
  stops: new Set(),
  disconnects: new Set(),
  forgets: new Set(),
  connect: false,
  refresh: false,
  deps: false,
  dismissEnded: false,
};

/* Device screenshot preview is intentionally lightweight; schematics remain the fallback. */
const deviceShotCache = new Map();

function applyDeviceShot(id, url) {
  if (!id || !url) return;
  for (const obj of document.querySelectorAll('.device-object[data-device-id]')) {
    if (obj.dataset.deviceId !== id) continue;
    const screen = obj.querySelector('.device-screen');
    const img = obj.querySelector('.device-screen-shot');
    if (!img) continue;
    if (img.getAttribute('src') !== url) img.src = url;
    img.hidden = false;
    if (screen) screen.classList.add('has-shot');
  }
}

async function fetchDeviceShot(dev) {
  const id = dev && dev.id;
  if (!id) return;
  const entry = deviceShotCache.get(id) || { url: '', ts: 0, pending: false };
  if (entry.pending) return;
  entry.pending = true;
  deviceShotCache.set(id, entry);
  const controller = typeof AbortController === 'function' ? new AbortController() : null;
  const timer = controller ? setTimeout(() => { try { controller.abort(); } catch (_) { /* ignore */ } }, 10000) : null;
  try {
    const res = await fetch(`/api/devices/${encodeURIComponent(id)}/screenshot`, {
      headers: state.token ? { 'X-PhoneGlide-Token': state.token } : {},
      cache: 'no-store',
      signal: controller ? controller.signal : undefined,
    });
    if (!res.ok) return;
    const blob = await res.blob();
    if (!blob || !blob.size) return;
    if (entry.url) { try { URL.revokeObjectURL(entry.url); } catch (_) { /* ignore */ } }
    entry.url = URL.createObjectURL(blob);
    entry.ts = Date.now();
    applyDeviceShot(id, entry.url);
    if (deviceShotCache.size > 6) {
      const oldestKey = deviceShotCache.keys().next().value;
      const oldest = deviceShotCache.get(oldestKey);
      if (oldest && oldest.url) { try { URL.revokeObjectURL(oldest.url); } catch (_) { /* ignore */ } }
      deviceShotCache.delete(oldestKey);
    }
  } catch (_) {
    /* keep the calm schematic fallback */
  } finally {
    if (timer) clearTimeout(timer);
    entry.pending = false;
  }
}

function hydrateDevicePreview(dev) {
  if (!dev || dev.state !== 'online' || document.hidden) return;
  const caps = (dev.capabilities && typeof dev.capabilities === 'object') ? dev.capabilities : {};
  if (caps.screenshot === false) return;
  const entry = deviceShotCache.get(dev.id);
  const fresh = entry && entry.url && (Date.now() - entry.ts < 20000);
  if (fresh) { applyDeviceShot(dev.id, entry.url); return; }
  if (!entry || (!entry.pending && (Date.now() - entry.ts > 20000))) fetchDeviceShot(dev);
}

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
  { id: 'aurora', label: 'Aurora', icon: 'aurora', title: 'Aurora — prismatic ribbons, glass, and cinematic motion' },
  { id: 'ember', label: 'Ember', icon: 'flame', title: 'Ember — warm forge glow, drifting embers, and bold motion' },
  { id: 'playful', label: 'Sticker', icon: 'sparkle', title: 'Sticker Book — colorful poster theme' },
];
const THEME_IDS = ['auto', 'apple', 'midnight', 'aurora', 'ember', 'playful'];
const RESOLVED_THEMES = ['apple', 'midnight', 'aurora', 'ember', 'playful'];
const THEME_META_COLORS = { apple: '#f5f5f2', midnight: '#08090b', aurora: '#060814', ember: '#100807', playful: '#ffd23f' };
const IS_MAC = (() => { try { return /Mac|iPhone|iPad|iPod/i.test(navigator.platform || navigator.userAgent || ''); } catch (_) { return false; } })();
const SHORTCUT_HINT = IS_MAC ? '⌘K' : 'Ctrl K';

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

function themeFamily() {
  return currentTheme() === 'playful' ? 'playful' : 'calm';
}

function prefersReducedMotion() {
  try { return Boolean(window.matchMedia && window.matchMedia('(prefers-reduced-motion: reduce)').matches); } catch (_) { return false; }
}

/* Theme-aware copy: literal, calm wording in Light/Dark; playful wording in Sticker Book. */
function copy(calmText, playfulText) {
  return isCalmTheme() ? calmText : playfulText;
}

let activeThemeTransition = null;

function syncThemeSwitcherUi(pref) {
  const root = document.getElementById('app');
  if (!root) return;
  for (const btn of root.querySelectorAll('[data-theme-choice]')) {
    const on = btn.dataset.themeChoice === pref;
    btn.classList.toggle('is-active', on);
    btn.setAttribute('aria-pressed', on ? 'true' : 'false');
  }
}

function applyTheme(pref, rerender) {
  const nextPref = THEME_IDS.includes(pref) ? pref : 'apple';
  const resolved = resolveTheme(nextPref);
  const root = document.getElementById('app');
  const previousTheme = currentTheme();
  const previousFamily = previousTheme === 'playful' ? 'playful' : 'calm';
  const nextFamily = resolved === 'playful' ? 'playful' : 'calm';
  let ran = false;
  const commit = () => {
    if (ran) return;
    ran = true;
    document.documentElement.dataset.theme = resolved;
    document.documentElement.dataset.themePref = nextPref;
    localSet('pg_theme', nextPref);
    const meta = document.querySelector('meta[name="theme-color"]');
    if (meta) meta.setAttribute('content', THEME_META_COLORS[resolved] || '#f5f5f2');
    /* CSS variables cascade instantly: calm <-> calm is a pure CSS swap. */
    if (previousFamily === nextFamily) {
      syncThemeSwitcherUi(nextPref);
      return;
    }
    if (rerender === false) return;
    const scrollTop = root && root.querySelector('.main') ? root.querySelector('.main').scrollTop : 0;
    const focusInfo = root ? captureFocus(root) : null;
    if (state.data && !state.panel) {
      if (root) root.dataset.themeFamily = nextFamily;
      renderMain();
      const newMain = root ? root.querySelector('.main') : null;
      if (newMain) newMain.scrollTop = scrollTop;
      if (root && focusInfo) restoreFocus(root, focusInfo);
    } else if (state.token && !state.panel) {
      startView();
    } else if (!state.token) {
      renderAuth('');
    }
  };
  try {
    const reduce = prefersReducedMotion();
    if (rerender !== false
      && typeof document.startViewTransition === 'function'
      && !reduce
      && document.visibilityState === 'visible') {
      if (activeThemeTransition) { try { activeThemeTransition.skipTransition(); } catch (_) { /* ignore */ } }
      activeThemeTransition = document.startViewTransition(commit);
      const done = () => { activeThemeTransition = null; };
      try { activeThemeTransition.finished.finally(done); } catch (_) { done(); }
      return;
    }
  } catch (_) { /* fall through to an instant theme switch */ }
  commit();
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
      onclick: (event) => {
        if (themePreference() === t.id) return;
        const rect = event.currentTarget.getBoundingClientRect();
        document.documentElement.style.setProperty('--vt-x', `${Math.round(rect.left + rect.width / 2)}px`);
        document.documentElement.style.setProperty('--vt-y', `${Math.round(rect.top + rect.height / 2)}px`);
        applyTheme(t.id, true);
      },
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
  const raw = String(pkg || '').trim();
  const aliases = {
    gm: 'Gmail', maps: 'Maps', youtube: 'YouTube', photos: 'Photos', chrome: 'Chrome',
    firefox: 'Firefox', whatsapp: 'WhatsApp', instagram: 'Instagram', telegram: 'Telegram',
    discord: 'Discord', spotify: 'Spotify', gmail: 'Gmail', messages: 'Messages',
  };
  const segments = raw.split('.').filter(Boolean);
  const generic = new Set(['com', 'org', 'net', 'io', 'app', 'apps', 'application', 'applications', 'android', 'mobile', 'client', 'gms', 'hrx', 'flutter', 'standby', 'ios', 'www', 'co', 'in', 'me', 'dev', 'tv', 'pro', 'plus', 'free', 'lite', 'ai', 'br', 'uk', 'de', 'fr', 'jp', 'cn', 'ru', 'us', 'au', 'ca', 'sg', 'id', 'pk', 'ch']);
  const wrappers = new Set(['android', 'mobile', 'app', 'apps', 'client', 'music', 'lite', 'free', 'plus']);
  const meaningful = segments.filter(seg => !generic.has(seg.toLowerCase()));
  let candidate = meaningful[meaningful.length - 1] || segments[segments.length - 1] || raw || 'App';
  if (wrappers.has(candidate.toLowerCase()) && meaningful.length > 1) {
    candidate = meaningful.find(seg => !wrappers.has(seg.toLowerCase())) || meaningful[0];
  }
  const alias = aliases[candidate.toLowerCase()];
  if (alias) return alias;
  const words = candidate.replace(/[_\-.]+/g, ' ').trim();
  return words.replace(/\b[a-z]/g, c => c.toUpperCase()) || 'App';
}

function appTitle(app) {
  const label = app && app.label ? String(app.label) : '';
  const pkg = app && app.package ? String(app.package) : '';
  if (!label || label === pkg) return humanizePackage(pkg);
  return label;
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
  if (isCalmTheme()) {
    return staticSvg('orbit-illo', '0 0 760 264', ORBIT_ILLUSTRATION, {
      role: 'img',
      'aria-label': 'A phone in orbit with a paper glider',
    });
  }
  const svg = staticSvg('empty-illo', '0 0 760 270', EMPTY_ILLUSTRATION, {
    role: 'img',
    'aria-label': 'A yellow paper glider soaring past a phone and a desktop window',
  });
  svg.removeAttribute('aria-hidden');
  return svg;
}

/* Signature hero object: a calm, live schematic of the selected phone. */
function deviceObject(dev, online, batteryKnown, battery) {
  const isIOS = dev.driver === 'ios';
  const level = batteryKnown ? Math.max(0, Math.min(100, Number(battery))) : 0;
  return h('div', {
    class: `device-object object-${isIOS ? 'ios' : 'android'}${online ? '' : ' is-offline'}`,
    'aria-hidden': 'true',
    'data-device-id': dev.id,
  },
    h('span', { class: 'device-object-ring' }),
    h('div', { class: 'device-frame' },
      h('div', { class: 'device-screen' },
        h('span', { class: 'device-screen-notch' }),
        h('span', { class: 'device-screen-grid' }),
        h('span', { class: 'device-screen-orb' }),
        h('img', { class: 'device-screen-shot', alt: '', decoding: 'async', hidden: true }),
        h('span', { class: 'device-screen-scan' }),
        h('span', { class: 'device-screen-bar' })
      ),
      h('span', { class: 'device-object-status' }, h('span', { class: 'dot' }), online ? 'LIVE' : 'OFFLINE')
    )
  );
}

function updateBatteryGauge(gauge, level) {
  if (!gauge) return;
  const value = Math.max(0, Math.min(100, Number(level) || 0));
  gauge.classList.toggle('low', value <= 20);
  gauge.title = `Battery ${level}%`;
  const fill = gauge.querySelector('.battery-fill');
  if (fill) fill.style.transform = `scaleX(${(value / 100).toFixed(3)})`;
  const label = gauge.querySelector('.battery-label');
  if (label) label.textContent = `${level}%`;
}

function batteryGauge(level) {
  const pct = Math.max(0, Math.min(100, Number(level) || 0));
  const gauge = h('div', { class: `battery-gauge${pct <= 20 ? ' low' : ''}`, title: `Battery ${level}%` },
    h('span', { class: 'battery-shell' }, h('span', { class: 'battery-fill' })),
    h('span', { class: 'battery-tip', 'aria-hidden': 'true' }),
    h('span', { class: 'battery-label' }, `${level}%`)
  );
  updateBatteryGauge(gauge, level);
  return gauge;
}

function toast(message, type) {
  const host = document.getElementById('toasts');
  if (!host) return;
  const kind = type === 'success' || type === 'error' ? type : 'info';
  const text = String(message === undefined || message === null ? '' : message);
  const prev = host.lastElementChild;
  if (prev && !prev.classList.contains('toast-out') && prev.dataset.kind === kind && prev.dataset.text === text && prev.isConnected) {
    prev.classList.remove('toast-nudge');
    try {
      prev.animate([
        { transform: 'translate3d(0, 0, 0)' },
        { transform: 'translate3d(-3px, 0, 0)' },
        { transform: 'translate3d(2px, 0, 0)' },
        { transform: 'translate3d(0, 0, 0)' },
      ], { duration: 220, easing: 'ease' });
    } catch (_) { /* ignore */ }
    return;
  }
  const iconName = kind === 'success' ? 'check' : kind === 'error' ? 'alert' : 'info';
  const el = h('div', { class: `toast toast-${kind}`, role: kind === 'error' ? 'alert' : 'status', dataset: { kind, text } },
    h('span', { class: 'toast-icon' }, icon(iconName)),
    h('div', { class: 'toast-msg' }, text),
    h('button', { type: 'button', class: 'toast-close', 'aria-label': 'Dismiss notification', onclick: () => removeToast(el) }, icon('x'))
  );
  host.appendChild(el);
  while (host.children.length > 4) {
    const old = host.firstElementChild;
    if (old._pgTimer) { clearTimeout(old._pgTimer); old._pgTimer = null; }
    old.remove();
  }
  const armTimer = (ms) => {
    if (el._pgTimer) clearTimeout(el._pgTimer);
    el._pgTimer = setTimeout(() => removeToast(el), ms);
  };
  el._pgArmTimer = armTimer;
  armTimer(kind === 'error' ? 6500 : 4200);
  el.addEventListener('mouseenter', () => { if (el._pgTimer) { clearTimeout(el._pgTimer); el._pgTimer = null; } }, { passive: true });
  el.addEventListener('mouseleave', () => { armTimer(2400); }, { passive: true });
  el.addEventListener('focusin', () => { if (el._pgTimer) { clearTimeout(el._pgTimer); el._pgTimer = null; } });
  el.addEventListener('focusout', () => { armTimer(2400); });
}

function removeToast(el) {
  if (!el || !el.parentNode || el.classList.contains('toast-out')) return;
  if (el._pgTimer) { clearTimeout(el._pgTimer); el._pgTimer = null; }
  if (prefersReducedMotion()) { el.remove(); return; }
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
  const controller = typeof AbortController === 'function' ? new AbortController() : null;
  const timeoutMs = opts.timeout === 0 ? 0 : (Number(opts.timeout) > 0 ? Number(opts.timeout) : 20000);
  const timer = controller && timeoutMs > 0 ? setTimeout(() => { try { controller.abort(); } catch (_) { /* ignore */ } }, timeoutMs) : null;
  let res;
  try {
    res = await fetch(path, { method, headers, body, cache: 'no-store', signal: controller ? controller.signal : undefined });
  } catch (err) {
    if (err && err.name === 'AbortError') throw new ApiError('The request timed out. The daemon may be busy.', 0);
    throw new ApiError('Cannot reach the PhoneGlide daemon. Is it still running?', 0);
  } finally {
    if (timer) clearTimeout(timer);
  }
  if (res.status === 401) {
    handleUnauthorized();
    throw new ApiError('Access token rejected.', 401);
  }
  if (!res.ok) {
    let message = `Request failed (${res.status})`;
    let payload = null;
    try {
      const ct = (res.headers.get('content-type') || '').toLowerCase();
      if (ct.indexOf('json') !== -1) {
        const j = await res.json();
        payload = j;
        if (j && typeof j.error === 'string' && j.error.trim()) message = j.error;
      } else {
        const t = await res.text();
        if (t && t.trim()) message = t.trim().slice(0, 300);
      }
    } catch (_) { /* keep default */ }
    const err = new ApiError(message, res.status);
    err.data = payload;
    throw err;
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
  if (state.enterTimer) { clearTimeout(state.enterTimer); state.enterTimer = null; }
  for (const t of state.panelTimers) clearInterval(t);
  state.panelTimers = [];
}

function handleUnauthorized() {
  state.token = '';
  storageSet('pg_token', null);
  if (document.querySelector('.auth-screen')) return;
  showAuth('Your access token was rejected. Enter the current token to continue.');
}

function resetSurface() {
  try { if (inAppOverlayCleanup) inAppOverlayCleanup(); } catch (_) { /* ignore */ }
  try { if (cmdkCleanup) cmdkCleanup(true); } catch (_) { /* ignore */ }
  try { closeModal(true, true); } catch (_) { /* ignore */ }
  const appRoot = document.getElementById('app');
  if (appRoot && 'inert' in appRoot) appRoot.inert = false;
  document.body.classList.remove('modal-open', 'overlay-open');
  for (const el of document.querySelectorAll('.inapp-overlay, .cmdk-overlay, .modal-overlay')) {
    if (el.parentNode) el.parentNode.removeChild(el);
  }
}

function showAuth(message) {
  stopTimers();
  resetSurface();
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
          h('span', null, 'Find the token in ', h('code', null, '~/.config/phoneglide/token'), ' (Linux), ', h('code', null, '%APPDATA%\\phoneglide\\token'), ' (Windows), or ', h('code', null, '~/Library/Application Support/phoneglide/token'), ' (macOS), or run ', h('code', null, 'phoneglide serve --open'), ' to open the UI automatically.')
        )
      )
    )
  ));
  setTimeout(() => { try { input.focus(); } catch (_) { /* ignore */ } }, 0);
}

async function init() {
  const params = new URLSearchParams(location.search);
  const hashParams = new URLSearchParams(String(location.hash || '').replace(/^#/, ''));
  let urlToken = params.get('token') || hashParams.get('token') || '';
  const bootstrap = hashParams.get('bootstrap') || '';
  if (!urlToken && bootstrap) {
    try {
      const res = await fetch('/api/bootstrap', {
        method: 'POST',
        headers: { 'Content-Type': 'application/json' },
        body: JSON.stringify({ ticket: bootstrap }),
      });
      if (res.ok) {
        const data = await res.json();
        if (data && typeof data.token === 'string') urlToken = data.token;
      }
    } catch (_) { /* bootstrap expires or daemon unavailable; fall back to auth */ }
  }
  if (urlToken) {
    state.token = urlToken;
    storageSet('pg_token', urlToken);
  } else {
    state.token = storageGet('pg_token') || '';
  }
  state.panel = params.get('panel') || '';
  state.panelDeviceId = params.get('device') || '';
  if (params.get('embed') === '1') document.documentElement.classList.add('embedded');
  if (urlToken !== null || params.has('token') || hashParams.has('token') || hashParams.has('bootstrap')) {
    params.delete('token');
    const qs = params.toString();
    history.replaceState(null, '', location.pathname + (qs ? '?' + qs : ''));
  }
  state.selectedId = localGet('pg_selected_device') || null;

  document.addEventListener('keydown', (e) => {
    if (state.panel && e.key === 'Escape' && !document.querySelector('.modal-overlay') && !document.querySelector('.cmdk-overlay:not(.closing)')) {
      e.preventDefault();
      try { window.parent.postMessage({ type: 'pg-close-overlay' }, location.origin); } catch (_) { /* ignore */ }
      return;
    }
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
    } else if ((e.key === 'k' || e.key === 'K') && (e.metaKey || e.ctrlKey) && !document.querySelector('.modal-overlay') && !document.querySelector('.cmdk-overlay:not(.closing)') && !inAppOverlayCleanup && state.token && !state.panel) {
      e.preventDefault();
      openCommandPalette();
    }
  });
  try {
    const scheme = window.matchMedia('(prefers-color-scheme: dark)');
    const onSchemeChange = () => { if (themePreference() === 'auto') applyTheme('auto', true); };
    if (scheme.addEventListener) scheme.addEventListener('change', onSchemeChange);
    else if (scheme.addListener) scheme.addListener(onSchemeChange);
  } catch (_) { /* matchMedia unavailable */ }
  document.addEventListener('visibilitychange', () => {
    document.documentElement.classList.toggle('is-idle', document.hidden);
    if (!document.hidden && state.token && state.data && !state.panel) pollState();
  });
  window.addEventListener('storage', (event) => {
    if (event.key !== 'pg_theme' || !event.newValue) return;
    const pref = THEME_IDS.includes(event.newValue) ? event.newValue : 'apple';
    if (state.panel) {
      const resolved = resolveTheme(pref);
      document.documentElement.dataset.theme = resolved;
      document.documentElement.dataset.themePref = pref;
      const meta = document.querySelector('meta[name="theme-color"]');
      if (meta) meta.setAttribute('content', THEME_META_COLORS[resolved] || '#f5f5f2');
    } else {
      applyTheme(pref, true);
    }
  });
  /* Pointer-following ambient spotlight on the device stage (coalesced to one rAF). */
  let spotRaf = 0;
  let spotEvent = null;
  let lastSpotHero = null;
  document.addEventListener('pointermove', (event) => {
    if (event.pointerType === 'touch') return;
    if (prefersReducedMotion()) {
      if (lastSpotHero) {
        lastSpotHero.style.removeProperty('--hero-mx');
        lastSpotHero.style.removeProperty('--hero-my');
        lastSpotHero.style.removeProperty('--tilt-x');
        lastSpotHero.style.removeProperty('--tilt-y');
        lastSpotHero = null;
      }
      return;
    }
    spotEvent = event;
    if (spotRaf) return;
    spotRaf = requestAnimationFrame(() => {
      spotRaf = 0;
      const ev = spotEvent;
      spotEvent = null;
      if (!ev) return;
      const targetEl = ev.target && ev.target.closest ? ev.target : document.elementFromPoint(ev.clientX, ev.clientY);
      const hero = targetEl && targetEl.closest ? targetEl.closest('.device-header.hero') : null;
      if (!hero) {
        if (lastSpotHero) {
          lastSpotHero.style.removeProperty('--hero-mx');
          lastSpotHero.style.removeProperty('--hero-my');
          lastSpotHero.style.removeProperty('--tilt-x');
          lastSpotHero.style.removeProperty('--tilt-y');
          lastSpotHero = null;
        }
        return;
      }
      lastSpotHero = hero;
      const rect = hero.getBoundingClientRect();
      if (!rect.width || !rect.height) return;
      const nx = (ev.clientX - rect.left) / rect.width;
      const ny = (ev.clientY - rect.top) / rect.height;
      const mx = Math.max(0, Math.min(100, nx * 100));
      const my = Math.max(0, Math.min(100, ny * 100));
      hero.style.setProperty('--hero-mx', `${mx.toFixed(1)}%`);
      hero.style.setProperty('--hero-my', `${my.toFixed(1)}%`);
      const reduce = window.matchMedia && window.matchMedia('(prefers-reduced-motion: reduce)').matches;
      if (!reduce) {
        hero.style.setProperty('--tilt-x', `${(-(ny - 0.5) * 6).toFixed(2)}deg`);
        hero.style.setProperty('--tilt-y', `${((nx - 0.5) * 8).toFixed(2)}deg`);
      }
    });
  }, { passive: true });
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
  state.depsDismissedKey = '';
  state.depsPrompt = null;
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
  const seq = ++state.stateSeq;
  const prevDeps = state.data && state.data.dependencies;
  const hadError = Boolean(state.daemonError);
  const data = normalizeState(await api('/api/state'));
  if (seq !== state.stateSeq) return state.data || data;
  state.data = data;
  state.daemonError = '';
  if (hadError) state.depsDismissedKey = '';
  noteDependencyTransitions(prevDeps, data.dependencies);
  renderMain();
  promptInstallDependencies();
  return data;
}

async function pollState() {
  if (state.polling || pending.refresh || !state.token || document.hidden) return;
  const blockingModal = state.modalStack.length && !(state.modalStack.length === 1 && dependencyPromptOpen());
  if (blockingModal || cmdkCleanup || document.querySelector('.cmdk-overlay:not(.closing)') || inAppOverlayCleanup) return;
  state.polling = true;
  const seq = ++state.stateSeq;
  try {
    const prevDeps = state.data && state.data.dependencies;
    const data = normalizeState(await api('/api/state'));
    if (seq !== state.stateSeq) return;
    const changed = JSON.stringify(data) !== JSON.stringify(state.data);
    const hadError = Boolean(state.daemonError);
    state.data = data;
    state.daemonError = '';
    if (hadError) state.depsDismissedKey = '';
    noteDependencyTransitions(prevDeps, data.dependencies);
    if (changed || hadError) renderMain();
    promptInstallDependencies();
    // Refresh the device preview on every poll even when metadata is stable.
    const previewDev = (data.devices || []).find(d => d.id === state.selectedId) || (data.devices || [])[0];
    if (previewDev) hydrateDevicePreview(previewDev);
  } catch (e) {
    if (!e || e.status === 401 || seq !== state.stateSeq) return;
    const message = e.message || 'Cannot reach the PhoneGlide daemon.';
    if (state.daemonError !== message) {
      state.daemonError = message;
      state.depsDismissedKey = '';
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
    savedEndpoints: Array.isArray(d.saved_endpoints) ? d.saved_endpoints.filter(x => typeof x === 'string' && x.trim()) : [],
    rememberedDevices: Array.isArray(d.remembered_devices) ? d.remembered_devices
      .filter(x => x && typeof x === 'object' && typeof x.id === 'string' && x.id.trim())
      .map(x => ({
        driver: typeof x.driver === 'string' ? x.driver : '',
        id: x.id.trim(),
        name: typeof x.name === 'string' ? x.name.trim() : '',
        serial: typeof x.serial === 'string' ? x.serial.trim() : '',
        host: typeof x.host === 'string' ? x.host.trim() : '',
        address: typeof x.address === 'string' ? x.address.trim() : '',
        lastSeen: typeof x.last_seen === 'string' ? x.last_seen : '',
      })) : [],
    dependencies: normalizeDependencies(d.dependencies),
    discovery: {
      mdns: (d.discovery && Array.isArray(d.discovery.mdns)) ? d.discovery.mdns.filter(x => x && typeof x === 'object') : [],
      mdns_error: (d.discovery && typeof d.discovery.mdns_error === 'string') ? d.discovery.mdns_error : '',
    },
  };
}

const DEP_BUSY_STATES = new Set(['pending', 'downloading', 'extracting', 'verifying', 'installing']);

function normalizeDependencies(raw) {
  const src = (raw && typeof raw === 'object') ? raw : {};
  const items = Array.isArray(src.items) ? src.items
    .filter(x => x && typeof x === 'object' && typeof x.id === 'string' && x.id.trim())
    .map(x => ({
      id: x.id.trim(),
      name: typeof x.name === 'string' ? x.name : x.id,
      description: typeof x.description === 'string' ? x.description : '',
      required: x.required !== false,
      installed: Boolean(x.installed),
      managed: Boolean(x.managed),
      version: typeof x.version === 'string' ? x.version : '',
      path: typeof x.path === 'string' ? x.path : '',
      state: typeof x.state === 'string' ? x.state : (x.installed ? 'installed' : 'missing'),
      progress: Number.isFinite(Number(x.progress)) ? Math.max(0, Math.min(100, Number(x.progress))) : 0,
      message: typeof x.message === 'string' ? x.message : '',
      error: typeof x.error === 'string' ? x.error : '',
    })) : [];
  return {
    managedDir: typeof src.managed_dir === 'string' ? src.managed_dir : '',
    installing: Boolean(src.installing),
    ready: Boolean(src.ready),
    items,
  };
}

function dependenciesMissing(deps) {
  if (!deps || !Array.isArray(deps.items)) return [];
  return deps.items.filter(dep => !dep.installed);
}

function depIsBusy(dep) {
  return Boolean(dep && !dep.installed && DEP_BUSY_STATES.has(dep.state));
}

function depIsFailed(dep) {
  return Boolean(dep && !dep.installed && (dep.state === 'error' || dep.error));
}

function dependenciesInstalling(deps) {
  if (!deps) return false;
  if (deps.installing) return true;
  return (deps.items || []).some(dep => depIsBusy(dep));
}

function dependenciesSummary(deps) {
  if (!deps || !Array.isArray(deps.items) || !deps.items.length) return null;
  const missing = dependenciesMissing(deps);
  const requiredMissing = missing.filter(dep => dep.required !== false);
  const optionalMissing = missing.filter(dep => dep.required === false);
  const failed = missing.filter(depIsFailed);
  const failedRequired = failed.filter(dep => dep.required !== false);
  const failedOptional = failed.filter(dep => dep.required === false);
  const installing = dependenciesInstalling(deps);
  if (installing) {
    const active = missing.find(dep => depIsBusy(dep) && dep.progress > 0) || missing.find(depIsBusy);
    const pct = active && active.progress > 0 ? Math.round(active.progress) : null;
    const optional = Boolean(active && active.required === false);
    return {
      kind: 'warn',
      text: active && active.name
        ? `Installing ${optional ? 'optional ' : ''}${active.name}…`
        : (requiredMissing.length || !missing.length ? 'Installing dependencies…' : 'Installing optional dependencies…'),
      detail: active
        ? [active.message || '', pct !== null ? `${pct}%` : ''].filter(Boolean).join(' · ')
        : '',
      installing: true,
    };
  }
  if (failedRequired.length) {
    return {
      kind: 'err',
      text: `Dependency setup failed (${failedRequired.length})`,
      detail: failedRequired.map(d => d.error || d.name).join(' · '),
      installing: false,
    };
  }
  if (requiredMissing.length) {
    return {
      kind: 'warn',
      text: `${requiredMissing.length} required dependenc${requiredMissing.length === 1 ? 'y' : 'ies'} missing`,
      detail: requiredMissing.map(d => d.name).join(', '),
      installing: false,
    };
  }
  if (failedOptional.length) {
    return {
      kind: 'warn',
      text: `Optional dependency failed (${failedOptional.length})`,
      detail: failedOptional.map(d => d.error || d.name).join(' · '),
      installing: false,
    };
  }
  if (optionalMissing.length) {
    return {
      kind: 'warn',
      text: `Optional: ${optionalMissing.map(d => d.name || d.id).join(', ')} missing`,
      detail: optionalMissing.map(d => d.name).join(', '),
      installing: false,
    };
  }
  return null;
}

function depStateLabel(state) {
  switch (state) {
    case 'pending': return 'Queued';
    case 'downloading': return 'Downloading';
    case 'extracting': return 'Extracting';
    case 'verifying': return 'Verifying';
    case 'installing': return 'Installing';
    case 'error': return 'Failed';
    case 'installed': return 'Installed';
    default: return 'Missing';
  }
}

function dependencyRowModel(dep) {
  const busy = depIsBusy(dep);
  const failed = depIsFailed(dep);
  const stateLabel = depStateLabel(dep.state);
  const status = dep.installed ? (dep.version ? dep.version.replace(/^scrcpy\s+/i, 'v') : 'Installed')
    : failed ? 'Install failed'
    : busy ? stateLabel
    : 'Missing';
  const extraMsg = dep.message && dep.message !== status && dep.message !== stateLabel ? dep.message : '';
  const pct = Math.max(0, Math.min(100, dep.progress || 0));
  const indeterminate = busy && !(pct > 0);
  const progressLabel = `${dep.name || dep.id} installation`;
  const progressText = busy
    ? `${stateLabel}${!indeterminate ? ' ' + Math.round(pct) + '%' : ''}${extraMsg ? ' — ' + extraMsg : ''}`
    : '';
  return { busy, failed, stateLabel, status, extraMsg, pct, indeterminate, progressLabel, progressText };
}

function applyDependencyProgress(el, model) {
  if (!el || !model) return;
  el.classList.toggle('is-indeterminate', model.indeterminate);
  el.setAttribute('aria-label', model.progressLabel);
  el.setAttribute('aria-valuetext', model.progressText);
  if (model.indeterminate) {
    el.removeAttribute('aria-valuenow');
  } else {
    el.setAttribute('aria-valuemin', '0');
    el.setAttribute('aria-valuemax', '100');
    el.setAttribute('aria-valuenow', String(Math.round(model.pct)));
  }
  const bar = el.querySelector('.dep-progress-bar');
  if (bar) bar.style.width = model.indeterminate ? '' : `${model.pct}%`;
}

function buildDependenciesPanel(deps) {
  if (!deps || !Array.isArray(deps.items) || !deps.items.length) return null;
  const missing = dependenciesMissing(deps);
  const installing = dependenciesInstalling(deps);
  if (!installing && !missing.length) return null;
  const rows = deps.items.map(dep => {
    const model = dependencyRowModel(dep);
    const optional = dep.required === false;
    const iconNode = dep.installed ? h('span', { class: 'dep-icon' }, icon('check'))
      : model.failed ? h('span', { class: 'dep-icon' }, icon('alert'))
      : model.busy ? h('span', { class: 'dep-icon' }, spinner())
      : h('span', { class: 'dep-icon' }, icon('download'));
    const progressEl = model.busy ? h('div', { class: 'dep-progress', role: 'progressbar' },
      h('span', { class: 'dep-progress-bar' })) : null;
    if (progressEl) applyDependencyProgress(progressEl, model);
    return h('div', {
      class: `dep-row${dep.installed ? ' is-ok' : ''}${model.failed ? ' is-error' : ''}${model.busy ? ' is-busy' : ''}`,
      dataset: { depId: dep.id },
      title: dep.path || dep.error || dep.description || '',
    },
      iconNode,
      h('div', { class: 'dep-body' },
        h('div', { class: 'dep-top' },
          h('span', { class: 'dep-name-row' },
            h('span', { class: 'dep-name' }, dep.name || dep.id),
            optional ? h('span', { class: 'dep-badge optional' }, 'Optional') : null
          ),
          h('span', { class: 'dep-state' }, model.status)
        ),
        dep.description && !dep.installed && !model.failed ? h('div', { class: 'dep-desc' }, dep.description) : null,
        progressEl,
        h('div', { class: 'dep-msg', hidden: !model.extraMsg }, model.extraMsg || ''),
        model.failed && dep.error ? h('div', { class: 'dep-error', role: 'alert' }, dep.error) : null
      )
    );
  });
  const retry = (!installing && missing.length)
    ? h('button', {
      type: 'button', class: 'btn btn-paper btn-xs deps-retry', disabled: pending.deps,
      onclick: installDependencies,
    }, pending.deps ? spinner() : icon('refresh'), h('span', null, pending.deps ? 'Starting…' : 'Install missing'))
    : null;
  const missingRequired = missing.some(dep => dep.required !== false);
  const panelTitle = installing
    ? (deps.ready && missing.length && !missingRequired ? 'Installing optional dependencies…' : 'Installing dependencies automatically…')
    : 'Dependencies';
  return h('div', { class: 'deps-panel' },
    h('div', { class: 'deps-head', role: 'status', 'aria-live': 'polite' },
      h('span', { class: 'deps-title' },
        installing ? spinner() : icon('download'),
        h('span', null, panelTitle)
      ),
      missing.length ? h('span', { class: 'count-sticker' }, `${missing.length} missing`) : null
    ),
    ...rows,
    retry
  );
}

function patchDependenciesPanel(panel, deps) {
  if (!panel || !deps || !Array.isArray(deps.items)) return;
  const byId = new Map(deps.items.map(dep => [dep.id, dep]));
  for (const row of panel.querySelectorAll('.dep-row[data-dep-id]')) {
    const dep = byId.get(row.dataset.depId);
    if (!dep) continue;
    const model = dependencyRowModel(dep);
    const progressEl = row.querySelector('.dep-progress');
    if (progressEl && model.busy) applyDependencyProgress(progressEl, model);
    const msgEl = row.querySelector('.dep-msg');
    if (msgEl) {
      msgEl.textContent = model.extraMsg || '';
      msgEl.hidden = !model.extraMsg;
    }
  }
}

function patchSidebarDependencies(sidebar, deps) {
  if (!sidebar || !deps) return;
  const card = sidebar.querySelector('.tools-card');
  if (!card) return;
  const summary = dependenciesSummary(deps);
  if (summary) {
    const metaEl = card.querySelector('.side-card-meta');
    if (metaEl) metaEl.textContent = summary.text;
    const summaryEl = card.querySelector('.tool-summary');
    if (summaryEl) {
      const missingOptionalOnly = deps.ready && dependenciesMissing(deps).length > 0 && !dependenciesMissing(deps).some(dep => dep.required !== false);
      summaryEl.textContent = summary.installing
        ? (missingOptionalOnly ? 'Installing optional tools…' : 'Installing missing tools automatically…')
        : summary.text;
      summaryEl.title = summary.detail || summary.text;
    }
  }
  patchDependenciesPanel(card.querySelector('.deps-panel'), deps);
}

function patchTopDependencySummary(deps) {
  const summary = dependenciesSummary(deps);
  if (!summary) return;
  const pill = document.querySelector('.main-top [data-deps-summary]');
  if (!pill) return;
  pill.title = summary.detail || summary.text;
}

async function installDependencies() {
  if (pending.deps) return;
  pending.deps = true;
  renderMain();
  try {
    const res = await api('/api/dependencies/install', { method: 'POST' });
    if (res && res.started === false) toast('Dependency installation is already running', 'info');
    else toast('Installing missing dependencies automatically…', 'info');
    if (res && res.dependencies) {
      noteDependencyTransitions(state.data && state.data.dependencies, res.dependencies);
      if (state.data) state.data.dependencies = normalizeDependencies(res.dependencies);
    }
  } catch (e) {
    if (e && e.status !== 401) toast(`Could not start dependency installation: ${(e && e.message) || 'unknown error'}`, 'error');
  } finally {
    pending.deps = false;
    await refreshAfterMutation();
  }
}

function noteDependencyTransitions(prevDeps, nextDeps) {
  if (!nextDeps) return;
  const prevBusy = Boolean(state.depsWasBusy) || dependenciesInstalling(prevDeps);
  const nextBusy = dependenciesInstalling(nextDeps);
  state.depsWasBusy = nextBusy;
  if (prevBusy && !nextBusy) {
    const failed = dependenciesMissing(nextDeps).filter(depIsFailed);
    if (failed.length) {
      state.depsDismissedKey = '';
      const failedRequired = failed.find(dep => dep.required !== false);
      const target = failedRequired || failed[0];
      toast(`${failedRequired ? 'Dependency' : 'Optional dependency'} install failed: ${target.name || target.id}`, 'error');
    } else if (nextDeps.ready) {
      toast('Dependencies installed — tools are ready', 'success');
    }
  }
}

function dependencyPromptOpen() {
  const prompt = state.depsPrompt;
  return Boolean(prompt && !prompt.finished && prompt.modal && prompt.modal.dialog && prompt.modal.dialog.isConnected);
}

function dependencyPromptKey(deps, missing) {
  const list = (missing || []).map(dep => ({
    id: dep.id,
    required: dep.required !== false,
    state: dep.state,
    failed: depIsFailed(dep),
    error: depIsFailed(dep) ? (dep.error || '') : '',
  })).sort((a, b) => a.id.localeCompare(b.id));
  return JSON.stringify({
    token: state.token || '',
    daemon: state.daemonError || '',
    ready: Boolean(deps && deps.ready),
    missing: list,
  });
}

function depsPromptCopy(deps, missing) {
  const requiredMissing = missing.filter(dep => dep.required !== false);
  const optionalMissing = missing.filter(dep => dep.required === false);
  const failed = missing.filter(depIsFailed);
  const onlyOptional = !requiredMissing.length && optionalMissing.length > 0;
  const title = onlyOptional ? 'Install optional dependencies?' : 'Install missing dependencies?';
  let subtitle;
  if (onlyOptional) {
    subtitle = 'These optional helper tools enable extra features such as iPhone support. PhoneGlide works without them; it can download and install them into your user profile — no administrator rights required.';
  } else if (optionalMissing.length) {
    subtitle = 'PhoneGlide needs the required helper tools below. Optional tools are marked Optional. It can download and install them automatically into your user profile — no administrator rights required.';
  } else {
    subtitle = 'PhoneGlide needs a few helper tools on this PC. It can download and install them automatically into your user profile — no administrator rights required.';
  }
  if (failed.length) subtitle += ' A previous install attempt failed; review the error details and retry.';
  return { title, subtitle, onlyOptional, requiredMissing, optionalMissing, failed };
}

function buildDepsPromptRows(missing) {
  return missing.map(dep => {
    const model = dependencyRowModel(dep);
    const optional = dep.required === false;
    const iconNode = model.failed ? h('span', { class: 'deps-prompt-icon' }, icon('alert'))
      : model.busy ? h('span', { class: 'deps-prompt-icon' }, spinner())
      : h('span', { class: 'deps-prompt-icon' }, icon('download'));
    const statusText = model.busy
      ? `${model.stateLabel}${!model.indeterminate ? ' · ' + Math.round(model.pct) + '%' : ''}${model.extraMsg ? ' — ' + model.extraMsg : ''}`
      : '';
    return h('div', {
      class: `deps-prompt-row${optional ? ' is-optional' : ''}${model.failed ? ' is-error' : ''}`,
      dataset: { depId: dep.id },
    },
      iconNode,
      h('div', { class: 'deps-prompt-body' },
        h('div', { class: 'deps-prompt-name-row' },
          h('span', { class: 'deps-prompt-name' }, dep.name || dep.id),
          optional ? h('span', { class: 'dep-badge optional' }, 'Optional') : null
        ),
        dep.description ? h('div', { class: 'deps-prompt-desc' }, dep.description) : null,
        model.failed && dep.error ? h('div', { class: 'deps-prompt-error', role: 'alert' }, dep.error) : null,
        statusText ? h('div', { class: 'deps-prompt-status' }, statusText) : null
      )
    );
  });
}

function updateDepsPrompt(prompt, deps) {
  if (!prompt || prompt.finished || !prompt.modal || !prompt.modal.dialog) return;
  const dialog = prompt.modal.dialog;
  if (!dialog.isConnected) {
    if (state.depsPrompt === prompt) state.depsPrompt = null;
    return;
  }
  const missing = dependenciesMissing(deps);
  if (!missing.length) {
    const stack = state.modalStack;
    const top = stack.length ? stack[stack.length - 1] : null;
    if (!top || !top.overlay || !top.overlay.contains(dialog)) return;
    prompt.finished = true;
    if (state.depsPrompt === prompt) state.depsPrompt = null;
    try { prompt.modal.close(); } catch (_) { /* ignore */ }
    return;
  }
  const copy = depsPromptCopy(deps, missing);
  const titleEl = dialog.querySelector('.modal-title');
  if (titleEl) titleEl.textContent = copy.title;
  const subEl = dialog.querySelector('.modal-sub');
  if (subEl) subEl.textContent = copy.subtitle;
  if (prompt.listEl && prompt.listEl.isConnected) {
    prompt.listEl.replaceChildren(...buildDepsPromptRows(missing));
  }
  if (prompt.installBtn) prompt.installBtn.disabled = dependenciesInstalling(deps);
  if (prompt.installLabel) {
    prompt.installLabel.textContent = copy.onlyOptional
      ? 'Install optional'
      : (copy.failed.length ? 'Retry install' : 'Install automatically');
  }
}

function promptInstallDependencies() {
  const deps = state.data && state.data.dependencies;
  if (!deps || state.panel) return;
  const active = state.depsPrompt;
  if (active && !active.finished && active.modal && active.modal.dialog && active.modal.dialog.isConnected) {
    updateDepsPrompt(active, deps);
    return;
  }
  if (state.modalStack.length || cmdkCleanup || inAppOverlayCleanup) return;
  const missing = dependenciesMissing(deps);
  if (!missing.length || dependenciesInstalling(deps)) return;
  const key = dependencyPromptKey(deps, missing);
  if (state.depsDismissedKey === key) return;

  const copy = depsPromptCopy(deps, missing);
  const prompt = {
    modal: null,
    listEl: null,
    installBtn: null,
    installLabel: null,
    finished: false,
  };
  const closeFor = (action) => {
    if (prompt.finished) return;
    prompt.finished = true;
    if (state.depsPrompt === prompt) state.depsPrompt = null;
    if (action === 'install') {
      closeModal();
      installDependencies();
      return;
    }
    const curDeps = state.data && state.data.dependencies;
    state.depsDismissedKey = dependencyPromptKey(curDeps, dependenciesMissing(curDeps));
    closeModal();
  };

  const notNow = h('button', {
    type: 'button', class: 'btn btn-paper',
    onclick: () => closeFor('dismiss'),
  }, h('span', null, 'Not now'));
  const installLabel = h('span', null, copy.onlyOptional
    ? 'Install optional'
    : (copy.failed.length ? 'Retry install' : 'Install automatically'));
  const install = h('button', {
    type: 'button', class: 'btn btn-coral',
    disabled: dependenciesInstalling(deps),
    onclick: () => closeFor('install'),
  }, icon('download'), installLabel);
  const listEl = h('div', { class: 'deps-prompt-list' }, ...buildDepsPromptRows(missing));

  const modal = openModal({
    title: copy.title,
    subtitle: copy.subtitle,
    className: 'deps-prompt-modal',
    onClose: () => {
      if (!prompt.finished) {
        prompt.finished = true;
        const curDeps = state.data && state.data.dependencies;
        state.depsDismissedKey = dependencyPromptKey(curDeps, dependenciesMissing(curDeps));
      }
      if (state.depsPrompt === prompt) state.depsPrompt = null;
    },
  });
  if (!modal) {
    if (state.depsPrompt === prompt) state.depsPrompt = null;
    return;
  }
  prompt.modal = modal;
  prompt.listEl = listEl;
  prompt.installBtn = install;
  prompt.installLabel = installLabel;
  state.depsPrompt = prompt;

  modal.bodyEl.replaceChildren(
    h('div', { class: 'deps-prompt' },
      listEl,
      h('div', { class: 'modal-hint' },
        icon('info'),
        h('span', null, deps.managedDir
          ? `Downloads official builds over HTTPS and installs them into ${deps.managedDir}. You can keep using PhoneGlide while they install.`
          : 'Downloads official builds over HTTPS and installs them into your user profile. You can keep using PhoneGlide while they install.')
      ),
      h('div', { class: 'confirm-actions deps-prompt-actions' }, notNow, install)
    )
  );
  setTimeout(() => {
    if (prompt.finished || !modal.dialog || !modal.dialog.isConnected) return;
    try { notNow.focus(); } catch (_) { /* ignore */ }
  }, 0);
}

async function refreshAfterMutation() {
  try {
    await refreshState();
  } catch (e) {
    if (e && e.status !== 401) {
      const message = e.message || 'Refresh failed.';
      if (state.daemonError !== message) {
        state.daemonError = message;
        state.depsDismissedKey = '';
      }
      renderMain();
    }
  }
}

async function forceRefresh(showToast) {
  if (pending.refresh) return null;
  pending.refresh = true;
  if (showToast) renderMain();
  let result = null;
  const seq = ++state.stateSeq;
  let applied = false;
  const prevDeps = state.data && state.data.dependencies;
  const hadError = Boolean(state.daemonError);
  try {
    const data = normalizeState(await api('/api/refresh', { method: 'POST', timeout: 30000 }));
    if (seq === state.stateSeq) {
      state.data = data;
      state.daemonError = '';
      if (hadError) state.depsDismissedKey = '';
      noteDependencyTransitions(prevDeps, data.dependencies);
      result = data;
      applied = true;
    }
    if (showToast && applied) toast('Devices refreshed', 'success');
  } catch (e) {
    if (e && e.status !== 401) {
      if (showToast) toast(`Refresh failed: ${e.message}`, 'error');
      const message = e.message || 'Refresh failed.';
      if (!state.data && state.daemonError !== message) {
        state.daemonError = message;
        state.depsDismissedKey = '';
      }
    }
  } finally {
    pending.refresh = false;
    if (state.token && !['apps', 'files', 'device'].includes(state.panel)) renderMain();
    if (state.token) promptInstallDependencies();
  }
  return result;
}

async function loadMirrorQuality() {
  const seq = ++mirrorQualitySeq;
  try {
    const res = await api('/api/settings');
    const value = res && res.mirror_quality;
    if (seq === mirrorQualitySeq && value && MIRROR_QUALITY_LABELS[value] && value !== state.mirrorQuality) {
      state.mirrorQuality = value;
      if (state.data) renderMain();
    }
  } catch (_) { /* keep default */ }
}

let mirrorQualitySeq = 0;
async function setMirrorQuality(value) {
  if (!MIRROR_QUALITY_LABELS[value] || value === state.mirrorQuality) return;
  const prev = state.mirrorQuality;
  const seq = ++mirrorQualitySeq;
  state.mirrorQuality = value;
  renderMain();
  try {
    await api('/api/settings', { method: 'PATCH', body: { mirror_quality: value } });
    if (seq !== mirrorQualitySeq) return;
    toast(`Mirror quality: ${MIRROR_QUALITY_LABELS[value]} — applied to active and new mirror windows`, 'success');
    await refreshState();
  } catch (e) {
    if (seq !== mirrorQualitySeq) return;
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
  if (!id || state.selectedId === id) return;
  state.selectedId = id;
  localSet('pg_selected_device', id);
  state.resetScroll = true;
  state.entering = true;
  renderMain();
}

/* Battery/telemetry ticks should never rebuild whole regions: strip the
   volatile battery value from identity signatures and patch it in place. */
function deviceWithoutBattery(dev) {
  if (!dev || typeof dev !== 'object') return dev;
  const copy = Object.assign({}, dev);
  const known = typeof copy.battery === 'number' && copy.battery >= 0;
  delete copy.battery;
  copy._batteryKnown = known;
  return copy;
}

function syncBatteryUi(devices, selected) {
  const byId = new Map((devices || []).map(d => [d.id, d]));
  for (const row of document.querySelectorAll('.sidebar .device-item[data-device-id]')) {
    const dev = byId.get(row.dataset.deviceId);
    if (!dev || typeof dev.battery !== 'number' || dev.battery < 0) continue;
    const pill = row.querySelector('.battery-pill');
    if (!pill) continue;
    const label = pill.querySelector('span:last-child');
    if (label) label.textContent = `${dev.battery}%`;
    pill.classList.toggle('low', dev.battery <= 20);
    pill.title = `Battery ${dev.battery}%`;
  }
  if (!selected) return;
  const hero = document.querySelector('[data-slot="hero"]');
  if (!hero) return;
  const gauge = hero.querySelector('.battery-gauge');
  if (gauge && typeof selected.battery === 'number' && selected.battery >= 0) updateBatteryGauge(gauge, selected.battery);
}

function sortedSet(values) {
  return Array.from(values || []).sort();
}

/* Replace a region while keeping keyboard focus on the equivalent control. */
function replaceNodePreservingFocus(oldNode, newNode) {
  const active = document.activeElement;
  const hadFocus = Boolean(oldNode && active && oldNode !== active && oldNode.contains(active));
  const info = hadFocus ? captureFocus(oldNode) : null;
  if (oldNode && oldNode.parentNode) oldNode.replaceWith(newNode);
  if (hadFocus && info) restoreFocus(newNode, info);
}

function dependencySidebarSignature(deps) {
  if (!deps) return null;
  return {
    managedDir: deps.managedDir,
    installing: deps.installing,
    ready: deps.ready,
    items: (deps.items || []).map(dep => ({
      id: dep.id,
      name: dep.name,
      description: dep.description,
      required: dep.required,
      installed: dep.installed,
      managed: dep.managed,
      version: dep.version,
      path: dep.path,
      state: dep.state,
      error: dep.error,
    })),
  };
}

function sidebarSignature(devices, selected) {
  const data = state.data || {};
  return JSON.stringify({
    devices: devices.map(deviceWithoutBattery),
    selected: selected ? selected.id : null,
    mdns: data.discovery,
    tools: data.tools,
    dependencies: dependencySidebarSignature(data.dependencies),
    platform: data.platform,
    version: data.version,
    theme: themeFamily(),
    refresh: pending.refresh,
    connect: pending.connect,
    deps: pending.deps,
  });
}

function updateSidebar(frame, devices, selected) {
  const old = frame.querySelector('.sidebar');
  const sig = sidebarSignature(devices, selected);
  if (old && old.dataset.sig === sig) {
    patchSidebarDependencies(old, state.data && state.data.dependencies);
    return;
  }
  const next = buildSidebar(devices, selected);
  next.dataset.sig = sig;
  if (old) {
    const scrollTop = old.scrollTop;
    const openDetails = Array.from(old.querySelectorAll('details')).map(d => d.open);
    const active = document.activeElement;
    const hadFocus = Boolean(active && old.contains(active));
    const info = hadFocus ? captureFocus(old) : null;
    old.replaceWith(next);
    next.scrollTop = scrollTop;
    next.querySelectorAll('details').forEach((d, i) => { if (openDetails[i]) d.open = true; });
    if (hadFocus && info) restoreFocus(next, info);
  } else {
    frame.querySelector('.app-shell').prepend(next);
  }
}

/* Keyed top-level slots: a battery change only patches the hero, a session
   change only patches sessions, unchanged controls keep focus/hover/scroll. */
function syncMainRegions(main, selected, devices, sessions, data) {
  const theme = themeFamily();
  const desired = [];
  const depsSummary = dependenciesSummary(data.dependencies);
  const depsSummarySig = depsSummary ? {
    kind: depsSummary.kind,
    text: depsSummary.text,
    installing: depsSummary.installing,
  } : null;
  const topSig = JSON.stringify([selected ? selected.id : null, state.daemonError, data.version, data.platform, theme, depsSummarySig]);
  desired.push({
    name: 'top', sig: topSig,
    build: () => { const n = buildMainTop(selected, data); n.dataset.slot = 'top'; return n; },
  });
  if (state.daemonError) {
    const bannerSig = JSON.stringify([state.daemonError, theme]);
    desired.push({
      name: 'banner', sig: bannerSig,
      build: () => {
        const n = h('div', { class: 'conn-banner', role: 'alert' },
          icon('alert'),
          h('span', { class: 'conn-banner-text' }, `${state.daemonError} Showing the last known state.`),
          h('button', { type: 'button', class: 'btn btn-paper btn-xs', onclick: () => startMain() }, icon('refresh'), h('span', null, 'Retry'))
        );
        n.dataset.slot = 'banner';
        return n;
      },
    });
  }
  if (!selected) {
    const mdns = (data.discovery && data.discovery.mdns) || [];
    const mdnsError = (data.discovery && data.discovery.mdns_error) || '';
    const sig = JSON.stringify([devices.length, mdns, mdnsError, theme]);
    desired.push({
      name: 'empty', sig,
      build: () => { const n = buildEmptyState(devices, data); n.dataset.slot = 'empty'; return n; },
    });
    if (sessions.length) {
      const standalone = { id: '', name: 'Device', driver: '' };
      desired.push({
        name: 'sessions',
        sig: JSON.stringify([sessions, '', state.mirrorQuality, sortedSet(pending.stops), pending.dismissEnded, theme, devices.map(d => [d.id, deviceName(d), d.transport, d.driver])]),
        build: () => { const n = buildSessionsSection(standalone, sessions, devices); n.dataset.slot = 'sessions'; return n; },
      });
    }
  } else {
    const heroSig = JSON.stringify([
      deviceWithoutBattery(selected), state.mirrorQuality, sortedSet(pending.launches), sortedSet(pending.disconnects), theme,
    ]);
    desired.push({
      name: 'hero', sig: heroSig,
      build: () => { const n = buildDeviceHeader(selected); n.dataset.slot = 'hero'; return n; },
    });
    const sessionsSig = JSON.stringify([
      sessions, selected.id, state.mirrorQuality, sortedSet(pending.stops), pending.dismissEnded, theme,
      devices.map(d => [d.id, deviceName(d), d.transport, d.driver]),
    ]);
    desired.push({
      name: 'sessions', sig: sessionsSig,
      build: () => { const n = buildSessionsSection(selected, sessions, devices); n.dataset.slot = 'sessions'; return n; },
    });
  }

  const existing = new Map();
  for (const child of Array.from(main.children)) {
    const slot = child.dataset && child.dataset.slot;
    if (slot) existing.set(slot, child);
    else child.remove();
  }
  const wanted = new Set(desired.map(d => d.name));
  for (const [slot, node] of Array.from(existing.entries())) {
    if (!wanted.has(slot)) { node.remove(); existing.delete(slot); }
  }
  const desiredNodes = [];
  for (const d of desired) {
    const cur = existing.get(d.name);
    if (cur && cur.dataset.sig === d.sig) { desiredNodes.push(cur); continue; }
    const fresh = d.build();
    fresh.dataset.sig = d.sig;
    if (cur) replaceNodePreservingFocus(cur, fresh);
    existing.set(d.name, fresh);
    desiredNodes.push(fresh);
  }
  const currentChildren = Array.from(main.children);
  const needsOrder = currentChildren.length !== desiredNodes.length || desiredNodes.some((n, i) => currentChildren[i] !== n);
  if (needsOrder) {
    for (const node of desiredNodes) main.appendChild(node);
  }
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

  const entering = state.entering !== false;
  state.entering = false;
  const data = state.data;
  const devices = data.devices;
  const sessions = data.sessions;

  if (!state.selectedId || !devices.some(d => d.id === state.selectedId)) {
    state.selectedId = pickDefaultDevice(devices);
  }
  const selected = devices.find(d => d.id === state.selectedId) || null;

  let frame = root.querySelector('.app-frame');
  const created = !frame;
  if (!frame || !frame.querySelector('.app-shell')) {
    frame = h('div', { class: 'app-frame' },
      buildMarquee(false),
      h('div', { class: 'app-shell' },
        h('aside', { class: 'sidebar', 'aria-label': 'Devices and tools' }),
        h('main', { class: 'main', id: 'main', tabindex: '-1' })
      )
    );
    root.replaceChildren(frame);
  }
  if (entering) {
    frame.classList.add('is-entering');
    if (state.enterTimer) clearTimeout(state.enterTimer);
    state.enterTimer = setTimeout(() => {
      state.enterTimer = null;
      const current = document.querySelector('.app-frame');
      if (current) current.classList.remove('is-entering');
    }, 650);
  }
  updateSidebar(frame, devices, selected);
  const main = frame.querySelector('.main');
  syncMainRegions(main, selected, devices, sessions, data);
  patchTopDependencySummary(data.dependencies);
  syncBatteryUi(devices, selected);
  hydrateDevicePreview(selected);
  if (created || state.resetScroll) main.scrollTop = 0;
  state.resetScroll = false;
}

function captureFocus(root) {
  const el = document.activeElement;
  if (!el || el === document.body || !root || !root.contains(el)) return null;
  const tag = el.tagName.toLowerCase();
  const cls = typeof el.className === 'string' ? el.className : '';
  const label = (el.getAttribute('aria-label') || el.textContent || '').trim().replace(/\s+/g, ' ').slice(0, 90);
  const same = Array.from(root.querySelectorAll(tag)).filter(x => (typeof x.className === 'string' ? x.className : '') === cls);
  const key = el.dataset ? (el.dataset.deviceId || el.dataset.sessionId || el.dataset.themeChoice || '') : '';
  return { tag, cls, id: el.id || '', label, key, index: Math.max(0, same.indexOf(el)) };
}

function restoreFocus(root, info) {
  if (!info || !root) return;
  let target = null;
  if (info.id) { try { target = root.querySelector('#' + CSS.escape(info.id)); } catch (_) { target = null; } }
  if (!target && info.key) {
    for (const attr of ['data-device-id', 'data-session-id', 'data-theme-choice']) {
      try {
        const found = root.querySelector(`[${attr}="${CSS.escape(info.key)}"]`);
        if (found) { target = found; break; }
      } catch (_) { /* ignore */ }
    }
  }
  const same = Array.from(root.querySelectorAll(info.tag)).filter(x => (typeof x.className === 'string' ? x.className : '') === info.cls);
  if (!target) {
    target = same.find(x => (x.getAttribute('aria-label') || x.textContent || '').trim().replace(/\s+/g, ' ').slice(0, 90) === info.label) || same[info.index] || null;
  }
  if (!target) {
    const candidates = Array.from(root.querySelectorAll('button, [href], input, select, textarea, [tabindex]')).filter(el => !el.disabled && el.offsetParent !== null);
    target = candidates.find(x => (x.getAttribute('aria-label') || x.textContent || '').trim().replace(/\s+/g, ' ').slice(0, 90) === info.label) || null;
  }
  if (target && typeof target.focus === 'function' && !target.disabled) {
    try { target.focus({ preventScroll: true }); } catch (_) { try { target.focus(); } catch (__) { /* ignore */ } }
  }
}

function endpointHostClient(value) {
  let text = String(value || '').trim();
  if (!text) return '';
  if (text.startsWith('[')) {
    const end = text.indexOf(']');
    if (end > 0) return text.slice(1, end).toLowerCase();
  }
  const idx = text.lastIndexOf(':');
  if (idx > 0 && text.indexOf(':') === idx) text = text.slice(0, idx);
  return text.toLowerCase();
}

function rememberedRecords(data) {
  const source = (data && Array.isArray(data.rememberedDevices)) ? data.rememberedDevices : [];
  const list = source.slice();
  const saved = (data && Array.isArray(data.savedEndpoints)) ? data.savedEndpoints : [];
  for (const ep of saved) {
    if (!ep) continue;
    const host = endpointHostClient(ep);
    if (list.some(rec => rec.address === ep || (rec.driver === 'android' && rec.host && rec.host === host))) continue;
    list.push({
      driver: 'android',
      id: 'android:' + host,
      name: '',
      serial: '',
      host,
      address: String(ep),
      lastSeen: '',
    });
  }
  const named = new Set();
  return list.filter(rec => {
    if (rec.driver !== 'android') return true;
    const name = String(rec.name || '').trim().toLowerCase();
    if (!name) return true;
    if (named.has(name)) return false;
    named.add(name);
    return true;
  });
}

function rememberedMatchesDevice(rec, devices) {
  if (!rec) return false;
  for (const d of devices || []) {
    if (!d) continue;
    if (rec.driver === 'ios' && (d.id === rec.id || (rec.serial && d.serial === rec.serial))) return true;
    if (rec.address && (d.address === rec.address || d.serial === rec.address)) return true;
    if (rec.host && d.driver === 'android' && d.transport === 'wifi' && endpointHostClient(d.address || d.serial) === rec.host) return true;
  }
  return false;
}

function rememberedLabel(rec) {
  return rec.name || rec.host || rec.address || rec.serial || rec.id || 'Remembered device';
}

function rememberedSubtitle(rec) {
  if (rec.driver === 'ios') {
    return ['iPhone Wi-Fi', rec.address || rec.serial || ''].filter(Boolean).join(' · ');
  }
  return ['Android wireless', rec.address || rec.host || ''].filter(Boolean).join(' · ');
}

function uniqueNearbyServices(mdns, devices) {
  const known = new Set();
  for (const d of devices || []) {
    if (!d) continue;
    if (d.address) known.add(String(d.address).toLowerCase());
    if (d.serial) known.add(String(d.serial).toLowerCase());
  }
  const seen = new Set();
  const out = [];
  for (const s of mdns || []) {
    if (!s || typeof s !== 'object') continue;
    const address = typeof s.address === 'string' ? s.address.trim() : '';
    if (!address) continue;
    const key = address.toLowerCase();
    if (known.has(key) || seen.has(key)) continue;
    seen.add(key);
    out.push(s);
  }
  return out;
}

function buildSidebar(devices, selected) {
  const onlineCount = devices.filter(d => d.state === 'online').length;
  const data = state.data || {};
  const mdns = uniqueNearbyServices((data.discovery && data.discovery.mdns) || [], devices);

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

  let remembered = null;
  const rememberedOffline = rememberedRecords(data).filter(rec => !rememberedMatchesDevice(rec, devices));
  if (rememberedOffline.length) {
    remembered = [
      h('div', { class: 'side-section-title' },
        h('span', null, 'Remembered'),
        h('span', { class: 'count-sticker' }, `${rememberedOffline.length} saved`)
      ),
      h('div', { class: 'nearby-list remembered-list' }, rememberedOffline.slice(0, 8).map(rec => {
        const label = rememberedLabel(rec);
        const key = rec.id || rec.address || label;
        const forgetBusy = pending.forgets.has(key);
        return h('div', { class: 'nearby-item' },
          h('div', { class: 'nearby-info' },
            h('div', { class: 'nearby-name', title: label }, label),
            h('div', { class: 'nearby-addr' }, rememberedSubtitle(rec))
          ),
          h('div', { class: 'remembered-actions' },
            h('button', {
              type: 'button', class: 'btn btn-paper btn-xs', disabled: pending.connect,
              title: rec.address ? `Reconnect to ${rec.address}` : 'Reconnect from the network scan',
              onclick: () => {
                if (rec.address) connectAddress(rec.address);
                else forceRefresh(true);
              },
            }, icon('refresh'), h('span', null, 'Reconnect')),
            h('button', {
              type: 'button', class: 'btn btn-paper btn-xs', disabled: forgetBusy,
              title: `Forget ${label}`,
              'aria-label': `Forget ${label}`,
              onclick: () => forgetRemembered(rec),
            }, forgetBusy ? spinner() : icon('trash'), h('span', null, 'Forget'))
          )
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
  const missingTools = toolKeys.filter(k => REQUIRED_TOOLS.has(k) && !tools[k]);
  const optionalMissing = toolKeys.filter(k => !REQUIRED_TOOLS.has(k) && !tools[k]);
  const metaBits = [data.platform, data.version ? 'v' + data.version : ''].filter(Boolean).join(' · ');
  const deps = data.dependencies || null;
  const depsSummary = dependenciesSummary(deps);
  const depsPanel = buildDependenciesPanel(deps);
  const depsBusy = dependenciesInstalling(deps);
  const depsMissing = dependenciesMissing(deps);
  const depsError = depsMissing.some(dep => depIsFailed(dep));
  const toolsCardMeta = depsSummary ? depsSummary.text : (missingTools.length ? `${missingTools.length} missing` : (metaBits || 'Ready'));
  const optionalNote = optionalMissing.length ? `Optional: ${optionalMissing.map(k => TOOL_LABELS[k] || k).join(', ')}` : '';
  const toolSummary = h('div', {
    class: 'tool-summary',
    title: depsSummary && depsSummary.detail ? depsSummary.detail : (missingTools.length ? `Missing: ${missingTools.map(k => TOOL_LABELS[k] || k).join(', ')}` : optionalNote),
  }, depsBusy ? (deps && deps.ready && depsMissing.length ? 'Installing optional tools…' : 'Installing missing tools automatically…')
    : depsError ? 'Dependency setup needs attention'
    : depsSummary ? depsSummary.text
    : (missingTools.length ? `${missingTools.length} tool${missingTools.length === 1 ? '' : 's'} missing` : 'Core tools ready'));
  const toolsCard = h('details', { class: 'side-card tools-card', open: Boolean(deps && (!deps.ready || depsBusy || depsError)) },
    h('summary', { class: 'side-card-head' },
      h('span', { class: 'side-card-title' }, h('span', { class: 'icon-block yellow' }, icon('tools')), h('span', null, copy('System status', 'Toolbox'))),
      h('span', { class: 'side-card-meta' }, toolsCardMeta)
    ),
    toolSummary,
    depsPanel,
    toolKeys.length
      ? h('div', { class: 'tool-grid' }, toolKeys.map(k => {
        const ok = Boolean(tools[k]);
        const required = REQUIRED_TOOLS.has(k);
        const name = TOOL_LABELS[k] || k;
        const tip = `${name}: ${ok ? 'ready' : (required ? 'missing' : 'optional')}${k === 'scrcpy' && scrcpyVersion ? ' · ' + scrcpyVersion : ''}`;
        const cls = ok ? 'ok' : (required ? 'missing' : 'optional');
        return h('span', {
          class: `tool-chip ${cls}`,
          title: tip,
        }, h('span', { class: 'tool-mark' }, icon(ok ? 'check' : (required ? 'x' : 'dot'))), h('span', null, name));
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
    remembered,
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
  const sub = [dev.model && dev.model !== dev.name ? dev.model : '', dev.os].filter(Boolean).join(' · ') || dev.serial || dev.address || '—';
  const platform = dev.driver === 'ios' ? 'ios' : 'android';

  return h('button', {
    type: 'button',
    class: `device-item dev-${platform}${isSelected ? ' selected' : ''}${online ? '' : ' is-offline'}`,
    'aria-pressed': isSelected ? 'true' : 'false',
    'data-device-id': dev.id,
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

function buildMainTop(selected, data) {
  const depsSummary = dependenciesSummary(data.dependencies);
  return h('header', { class: 'main-top' },
    h('div', { class: 'main-top-title' }, icon('bolt'), h('span', null, selected ? copy('Device', 'Departures board') : copy('Devices', 'Welcome aboard'))),
    h('div', { class: 'main-top-meta' },
      state.daemonError
        ? h('span', { class: 'daemon-pill err' }, icon('alert'), h('span', null, 'Daemon unreachable'))
        : h('span', { class: 'daemon-pill ok' }, h('span', { class: 'dot' }), h('span', null, `Daemon online${data.version ? ' · v' + data.version : ''}`)),
      depsSummary
        ? h('span', {
          class: `daemon-pill ${depsSummary.kind === 'err' ? 'err' : 'warn'}`,
          dataset: { depsSummary: '1' },
          title: depsSummary.detail || depsSummary.text,
        },
          depsSummary.installing ? spinner() : icon(depsSummary.kind === 'err' ? 'alert' : 'download'),
          h('span', null, depsSummary.text))
        : null,
      data.platform ? h('span', { class: 'meta-text' }, data.platform) : null,
      h('button', {
        type: 'button', class: 'cmdk-trigger', title: 'Open the command palette (Ctrl/⌘ K)',
        'aria-label': 'Open command palette',
        onclick: () => openCommandPalette(),
      }, icon('command'), h('span', null, 'Commands'), h('kbd', null, SHORTCUT_HINT))
    )
  );
}

function buildEmptyState(devices, data) {
  const mdns = uniqueNearbyServices((data.discovery && data.discovery.mdns) || [], devices);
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
      'aria-label': `${label}: ${on ? 'supported' : 'not supported'}`,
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
  const canDesktop = !isIOS && caps.virtual_display !== false && caps.multi_window !== false;
  const canApps = caps.apps !== false;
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
      deviceObject(dev, online, batteryKnown, dev.battery),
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
          title: 'Quality and bandwidth for Android mirror and app windows — changing it restarts active windows',
          onchange: (event) => setMirrorQuality(event.target.value),
        }, MIRROR_QUALITY_OPTIONS.map(([value, label]) => h('option', { value, selected: value === state.mirrorQuality }, label))),
        h('span', { class: 'mirror-quality-spec' }, androidMirrorSpec(state.mirrorQuality, transport, false))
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
          'Native Android mirrors and app windows open as OS windows. iPhone and web viewers open inside PhoneGlide. Stop closes a session.',
          'Android mirrors and app windows are native scrcpy windows; iPhone viewers open right here in PhoneGlide. Stop closes a session.'
        ))
      ),
      h('span', { class: 'count-sticker' }, `${active.length} active${ended.length ? ` · ${ended.length} ended` : ''}`)
    )
  );

  if (!active.length) {
    const isIOS = dev && dev.driver === 'ios';
    section.appendChild(h('div', { class: 'session-empty' },
      h('span', { class: 'session-empty-icon' }, icon('monitor')),
      h('div', null,
        h('div', { class: 'session-empty-title' }, copy('No open windows', 'No tickets punched yet')),
        h('div', { class: 'session-empty-text' }, copy(
          isIOS
            ? `Use Mirror for ${deviceName(dev)} to open the iPhone viewer. Stop ends the stream.`
            : `Use Mirror, Desktop, or Apps for ${deviceName(dev)} to open a window. Each Android app opens on its own virtual display.`,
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
      h('span', { class: 'subsection-sub' }, copy('Exited or failed — dismiss to clear them from the list.', 'Exited or failed — dismiss to clear them from the board.')),
      h('button', {
        type: 'button', class: 'btn btn-paper btn-xs subsection-action',
        title: 'Dismiss all ended sessions', disabled: pending.dismissEnded,
        onclick: () => dismissEndedSessions(),
      }, pending.dismissEnded ? spinner() : icon('trash'), h('span', null, 'Clear ended'))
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
    note = 'Native viewer — server-side decode, works in any browser.';
  } else if (kind === 'ios-mirror' || (isUrl && s.driver === 'ios')) {
    note = 'Web viewer — opens in PhoneGlide.';
  } else if (kind === 'airplay') {
    note = 'Passive AirPlay fallback opened by UxPlay.';
  } else if (isUrl) {
    note = 'Web viewer — opens in PhoneGlide.';
  } else if (kind === 'mirror' || kind === 'app' || kind === 'desktop') {
    note = 'Native window — owned by scrcpy.';
  } else {
    note = 'Session managed by the PhoneGlide daemon.';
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
  if (active && sessionDev && sessionDev.driver === 'android' && (kind === 'mirror' || kind === 'app' || kind === 'desktop')) {
    actions.appendChild(h('label', { class: 'session-quality', title: 'Mirror quality for Android windows — changing it restarts active windows' },
      h('span', { class: 'sr-only' }, 'Mirror quality'),
      h('select', {
        class: 'mirror-quality-select session-quality-select',
        'aria-label': `Mirror quality for ${devName}`,
        onchange: (event) => setMirrorQuality(event.target.value),
      }, MIRROR_QUALITY_OPTIONS.map(([value, label]) => h('option', { value, selected: value === state.mirrorQuality }, label)))
    ));
  }
  actions.appendChild(h('button', {
    type: 'button', class: `btn btn-sm ${active ? 'btn-stop' : 'btn-paper'}`,
    disabled: stopping,
    title: active ? 'Stop this session and close its window' : 'Dismiss this ended session',
    onclick: () => stopSession(s),
  }, stopping ? spinner() : icon(active ? 'stop' : 'x'), h('span', null, stopping ? 'Stopping…' : active ? 'Stop' : 'Dismiss')));

  return h('article', { class: `session-card ticket tone-${tone}${dark ? ' tone-dark' : ''} state-${s.state || 'unknown'}${active ? '' : ' is-ended'} kind-${kind}`, 'data-session-id': s.id },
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
    /* Only attach a token to same-origin URLs when explicitly needed; the
       iframe viewer/window shares sessionStorage, so the long-lived token no
       longer needs to appear in iframe URLs or DOM attributes. */
    return u.toString();
  } catch (_) { return url; }
}

let inAppOverlayCleanup = null;

function openExternalWindow(target, title) {
  if (tauriCore()) {
    nativeInvoke('open_viewer', { url: target, title: title || 'PhoneGlide Viewer' }).then((ok) => {
      if (!ok) {
        const win = window.open(target, '_blank', 'noopener,noreferrer,popup,width=1100,height=860');
        if (!win) toast('Pop-up blocked. Allow pop-ups for PhoneGlide to open the viewer window.', 'error');
      }
    });
    return;
  }
  const win = window.open(target, '_blank', 'noopener,noreferrer,popup,width=1100,height=860');
  if (!win) toast('Pop-up blocked. Allow pop-ups for PhoneGlide to open the viewer window.', 'error');
}

/* Open viewers and workspace panels inside the main window instead of spawning
 * new OS windows/popups. A separate window is still available from the bar. */
function openInAppOverlay(url, title, opts) {
  opts = opts || {};
  const target = absoluteViewerURL(url);
  if (inAppOverlayCleanup) inAppOverlayCleanup();
  const prevFocus = document.activeElement;
  const closeBtn = h('button', { type: 'button', class: 'btn btn-paper btn-sm', 'aria-label': 'Close viewer', title: 'Close viewer', onclick: () => cleanup() }, icon('x'), h('span', null, 'Close'));
  const popBtn = h('button', {
    type: 'button', class: 'btn btn-paper btn-sm', title: 'Open in a separate window', 'aria-label': 'Open in a separate window',
    onclick: () => {
      let ext = target;
      try {
        const u = new URL(target, location.href);
        if (u.origin === location.origin && u.searchParams.get('embed') === '1') {
          u.searchParams.delete('embed');
          ext = u.toString();
        }
      } catch (_) { /* keep target */ }
      openExternalWindow(ext, title);
    },
  }, icon('external'), h('span', null, 'Window'));
  const bar = h('div', { class: 'inapp-bar' },
    h('div', { class: 'inapp-title' }, icon(opts.icon || 'cast'), h('span', null, title || 'PhoneGlide')),
    h('div', { class: 'inapp-actions' }, popBtn, closeBtn)
  );
  const frame = h('iframe', {
    class: 'inapp-frame', src: target, title: title || 'PhoneGlide',
    allow: 'fullscreen; autoplay',
  });
  const root = h('div', { class: 'inapp-overlay', role: 'dialog', 'aria-modal': 'true', 'aria-label': title || 'PhoneGlide viewer', tabindex: '-1' }, bar, frame);
  const appRoot = document.getElementById('app');
  if (appRoot && 'inert' in appRoot) appRoot.inert = true;
  document.body.classList.add('overlay-open');
  const onKey = (event) => {
    if (event.key === 'Escape') {
      event.preventDefault();
      cleanup();
    }
  };
  const onMessage = (event) => {
    if (event.origin !== location.origin) return;
    if (event.source !== frame.contentWindow) return;
    if (event.data && event.data.type === 'pg-close-overlay') cleanup();
  };
  function cleanup() {
    window.removeEventListener('keydown', onKey, true);
    window.removeEventListener('message', onMessage);
    document.body.classList.remove('overlay-open');
    if (appRoot && 'inert' in appRoot) appRoot.inert = false;
    if (inAppOverlayCleanup === cleanup) inAppOverlayCleanup = null;
    if (root.parentNode) {
      if (prefersReducedMotion()) root.remove();
      else {
        root.classList.add('closing');
        setTimeout(() => { if (root.parentNode) root.remove(); }, 150);
      }
    }
    try { if (prevFocus && prevFocus.focus && document.contains(prevFocus)) prevFocus.focus(); } catch (_) { /* ignore */ }
    if (state.token && !state.panel) setTimeout(() => pollState(), prefersReducedMotion() ? 0 : 160);
  }
  window.addEventListener('keydown', onKey, true);
  window.addEventListener('message', onMessage);
  inAppOverlayCleanup = cleanup;
  document.body.appendChild(root);
  setTimeout(() => { try { root.focus({ preventScroll: true }); } catch (_) { /* ignore */ } }, 0);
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
    if (session && session.state === 'error') {
      toast(`Could not start ${KIND_LABELS[body.kind] || 'session'}: ${session.error || 'viewer failed to start'}`, 'error');
    } else {
      toast(`Started ${session && session.title ? session.title : (KIND_LABELS[body.kind] || 'session')}`, 'success');
      if (session && typeof session.url === 'string' && session.url) {
        openSessionUrl(session.url, session.title || 'PhoneGlide Viewer');
      }
    }
  } catch (e) {
    if (e && e.status !== 401) toast(`Could not start ${KIND_LABELS[body.kind] || 'session'}: ${e.message}`, 'error');
  } finally {
    pending.launches.delete(key);
    await refreshAfterMutation();
  }
}

async function dismissEndedSessions() {
  if (pending.dismissEnded) return;
  pending.dismissEnded = true;
  renderMain();
  try {
    const res = await api('/api/sessions/ended', { method: 'DELETE' });
    const count = Number(res && res.dismissed) || 0;
    toast(count ? `Dismissed ${count} ended session${count === 1 ? '' : 's'}` : 'No ended sessions to clear', 'success');
  } catch (e) {
    if (e && e.status !== 401) toast(`Could not clear ended sessions: ${e.message}`, 'error');
  } finally {
    pending.dismissEnded = false;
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

async function forgetRemembered(rec) {
  const label = rememberedLabel(rec);
  const key = rec.id || rec.address || label;
  const ok = await confirmAction({
    title: `Forget ${label}?`,
    message: 'This removes the saved device from PhoneGlide. If it is connected over Android wireless ADB, it will be disconnected too. Open mirror windows are not closed automatically.',
    confirmLabel: 'Forget',
    danger: true,
  });
  if (!ok) return false;
  pending.forgets.add(key);
  renderMain();
  let removed = false;
  try {
    await api('/api/remembered', { method: 'DELETE', body: { id: rec.id || '', address: rec.address || '' } });
    toast(`Forgot ${label}`, 'success');
    removed = true;
  } catch (e) {
    if (e && e.status !== 401) toast(`Forget failed: ${e.message}`, 'error');
  } finally {
    pending.forgets.delete(key);
    await refreshAfterMutation();
  }
  return removed;
}

async function disconnectDevice(dev) {
  const ok = await confirmAction({
    title: `Disconnect ${deviceName(dev)}?`,
    message: 'Open mirror windows are not closed automatically. This also removes the saved wireless device so it will not reconnect automatically.',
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
  opts = opts || {};
  if (!opts.stack) closeModal(true, true);
  const root = document.getElementById('modal-root');
  if (!root) return null;
  const titleId = 'modal-title' + (opts.stack && state.modalStack.length ? `-${state.modalStack.length + 1}` : '');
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

  if (state.modalStack.length) {
    const top = state.modalStack[state.modalStack.length - 1];
    if (top.overlay) {
      if ('inert' in top.overlay) top.overlay.inert = true;
      top.overlay.setAttribute('aria-hidden', 'true');
    }
  }
  const entry = {
    overlay,
    cleanup: typeof opts.onClose === 'function' ? opts.onClose : null,
    lastFocus: document.activeElement,
    controller: null,
  };
  const controller = { bodyEl, dialog, closeBtn, close: closeModal };
  entry.controller = controller;
  state.modalStack.push(entry);
  state.lastFocus = entry.lastFocus;
  root.appendChild(overlay);
  const appRoot = document.getElementById('app');
  if (appRoot && 'inert' in appRoot) appRoot.inert = true;
  document.body.classList.add('modal-open');
  setTimeout(() => {
    if (!dialog.isConnected) return;
    const focusable = dialog.querySelector('.modal-body input:not([type="hidden"]):not([disabled]), .modal-body select:not([disabled]), .modal-body textarea:not([disabled]), .modal-body button:not([disabled])')
      || dialog.querySelector('.modal-close');
    if (focusable) { try { focusable.focus(); } catch (_) { /* ignore */ } }
  }, 0);
  return controller;
}

function closeModal(immediate, closeAll) {
  const root = document.getElementById('modal-root');
  if (!root) return;
  const stack = state.modalStack;
  if (!stack.length) {
    state.lastFocus = null;
    return;
  }
  const entries = closeAll ? stack.splice(0, stack.length).reverse() : [stack.pop()];
  const instant = immediate || prefersReducedMotion();
  for (const entry of entries) {
    const cleanup = entry.cleanup;
    if (cleanup) { try { cleanup(); } catch (_) { /* ignore */ } }
    const overlay = entry.overlay;
    if (!overlay || !overlay.isConnected) continue;
    if (instant) {
      overlay.remove();
      continue;
    }
    overlay.classList.add('closing');
    overlay.setAttribute('aria-hidden', 'true');
    if ('inert' in overlay) overlay.inert = true;
    setTimeout(() => { if (overlay.parentNode) overlay.parentNode.removeChild(overlay); }, 170);
  }
  const remaining = stack.length ? stack[stack.length - 1] : null;
  if (remaining && remaining.overlay) {
    if ('inert' in remaining.overlay) remaining.overlay.inert = false;
    remaining.overlay.removeAttribute('aria-hidden');
    state.lastFocus = remaining.lastFocus;
    state.modalCleanup = remaining.cleanup;
  } else {
    state.lastFocus = null;
    state.modalCleanup = null;
    document.body.classList.remove('modal-open');
    const appRoot = document.getElementById('app');
    if (appRoot && 'inert' in appRoot) appRoot.inert = false;
  }
  const focusTarget = entries.length ? entries[entries.length - 1].lastFocus : null;
  if (!closeAll && focusTarget && typeof focusTarget.focus === 'function' && document.contains(focusTarget)) {
    try { focusTarget.focus(); } catch (_) { /* ignore */ }
  } else if (closeAll) {
    const top = remaining ? remaining.lastFocus : null;
    if (top && typeof top.focus === 'function' && document.contains(top)) {
      try { top.focus(); } catch (_) { /* ignore */ }
    }
  }
  if (!remaining && state.token && !state.panel && state.data) pollState();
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
      stack: true,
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

/* Command palette: fast keyboard-first navigation + actions (Ctrl/⌘ K). */
let cmdkCleanup = null;

function copyTextFallback(text) {
  const ta = document.createElement('textarea');
  ta.value = text;
  ta.setAttribute('readonly', '');
  ta.style.position = 'fixed';
  ta.style.opacity = '0';
  document.body.appendChild(ta);
  let ok = false;
  try { ta.select(); ok = document.execCommand('copy'); } catch (_) { ok = false; }
  ta.remove();
  return ok;
}

async function copyToClipboard(text, label) {
  if (!text) return;
  let ok = true;
  try {
    if (navigator.clipboard && typeof navigator.clipboard.writeText === 'function') {
      await navigator.clipboard.writeText(text);
    } else {
      ok = copyTextFallback(text);
    }
  } catch (_) {
    ok = copyTextFallback(text);
  }
  if (ok) toast(`${label || 'Value'} copied`, 'success');
  else toast(`Could not copy ${(label || 'value').toLowerCase()} — select and copy it manually.`, 'error');
}

function openCommandPalette() {
  if (cmdkCleanup) cmdkCleanup(true);
  for (const old of document.querySelectorAll('.cmdk-overlay.closing')) old.remove();
  if (!state.token || state.panel || !state.data) return;
  const data = state.data;
  const devices = data.devices || [];
  const selected = devices.find(d => d.id === state.selectedId) || null;
  const buildCommands = () => {
    const cmds = [];
    for (const dev of devices) {
      cmds.push({
        group: 'Devices', icon: 'phone', label: `Select ${deviceName(dev)}`,
        hint: `${dev.os || dev.driver || ''} · ${STATE_LABELS[dev.state] || dev.state || ''}`.trim(),
        keywords: `${deviceName(dev)} ${dev.id} ${dev.os || ''}`,
        run: () => selectDevice(dev.id),
      });
    }
    if (selected) {
      const caps = selected.capabilities || {};
      const online = deviceOnline(selected);
      const isIOS = selected.driver === 'ios';
      if (online && caps.mirror !== false) cmds.push({ group: 'Device', icon: 'cast', label: `Mirror ${deviceName(selected)}`, hint: '', keywords: 'mirror cast screen', run: () => launchSession(selected, { kind: 'mirror' }, { pendingKey: 'mirror' }) });
      if (online && !isIOS && caps.virtual_display !== false && caps.multi_window !== false) {
        cmds.push({ group: 'Device', icon: 'monitor', label: 'Open desktop display', hint: '', keywords: 'desktop virtual display mode', run: () => launchSession(selected, { kind: 'desktop' }, { pendingKey: 'desktop' }) });
      }
      if (online && caps.apps !== false) cmds.push({ group: 'Device', icon: 'grid', label: 'Open app drawer', hint: '', keywords: 'apps applications launch', run: () => openPanel('apps', selected.id) });
      if (online && caps.files === true) cmds.push({ group: 'Device', icon: 'folder', label: 'Browse files', hint: '', keywords: 'files storage sdcard', run: () => openPanel('files', selected.id) });
      cmds.push({ group: 'Device', icon: 'info', label: 'Device details', hint: '', keywords: 'details info specs capabilities', run: () => openPanel('device', selected.id) });
      if (selected.address) cmds.push({ group: 'Device', icon: 'copy', label: `Copy address ${selected.address}`, hint: selected.transport || '', keywords: 'copy ip address clipboard', run: () => copyToClipboard(selected.address, 'Address') });
      if (online && caps.mirror !== false) cmds.push({ group: 'Device', icon: 'sliders', label: 'Change mirror quality…', hint: state.mirrorQuality, keywords: 'quality bitrate fps adaptive sharp data saver', run: () => openFeaturesModal() });
    }
    cmds.push(
      { group: 'Actions', icon: 'link', label: 'Pair a phone over Wi-Fi…', hint: '', keywords: 'pair wireless code adb', run: () => openWirelessModal('pair') },
      { group: 'Actions', icon: 'plus', label: 'Add device / connect by address…', hint: '', keywords: 'add connect direct ip wireless', run: () => openWirelessModal('direct') },
      { group: 'Actions', icon: 'bluetooth', label: 'Bluetooth setup…', hint: '', keywords: 'bluetooth pan tether', run: () => openBluetoothModal() },
      { group: 'Actions', icon: 'refresh', label: 'Refresh devices and sessions', hint: '', keywords: 'refresh reload rescan usb', run: () => forceRefresh(true) },
      { group: 'Actions', icon: 'sliders', label: 'Open features & settings…', hint: '', keywords: 'features settings toggles decoder mirror quality', run: () => openFeaturesModal() }
    );
    for (const t of THEMES) {
      const label = t.id === 'auto' ? 'Auto (follow system)' : t.label;
      cmds.push({
        group: 'Appearance', icon: t.icon, label: `Theme: ${label}`, hint: t.id === currentTheme() ? 'active' : '',
        keywords: `theme appearance color ${t.id} ${t.label} ${t.title}`,
        run: () => applyTheme(t.id, true),
      });
    }
    return cmds;
  };
  const allCommands = buildCommands();
  let visible = allCommands;
  let active = 0;
  const prevFocus = document.activeElement;
  const listEl = h('div', { class: 'cmdk-list', role: 'listbox', id: 'cmdk-list' });
  const inputEl = h('input', {
    class: 'cmdk-input', type: 'text', placeholder: 'Search devices, actions, panels, themes…',
    'aria-label': 'Search commands',
    role: 'combobox', 'aria-expanded': 'true', 'aria-controls': 'cmdk-list', 'aria-autocomplete': 'list',
    autocomplete: 'off', spellcheck: 'false',
  });
  let itemEls = [];
  function runActive(index) {
    const cmd = visible[index];
    if (!cmd) return;
    cleanup(true);
    setTimeout(() => { try { cmd.run(); } catch (e) { toast((e && e.message) || 'Command failed', 'error'); } }, 0);
  }
  function paintActive(scroll) {
    if (!visible.length) {
      inputEl.removeAttribute('aria-activedescendant');
      return;
    }
    active = Math.max(0, Math.min(visible.length - 1, active));
    for (let i = 0; i < itemEls.length; i++) {
      const el = itemEls[i];
      const on = i === active;
      el.classList.toggle('is-active', on);
      el.setAttribute('aria-selected', on ? 'true' : 'false');
    }
    const current = itemEls[active];
    if (current) {
      inputEl.setAttribute('aria-activedescendant', current.id);
      if (scroll) {
        /* Scroll only the palette list, never the page behind the dialog. */
        const top = current.offsetTop;
        const bottom = top + current.offsetHeight;
        if (top < listEl.scrollTop) listEl.scrollTop = top - 4;
        else if (bottom > listEl.scrollTop + listEl.clientHeight) listEl.scrollTop = bottom - listEl.clientHeight + 4;
      }
    }
  }
  function setActive(index, scroll) {
    if (!visible.length) return;
    active = ((index % visible.length) + visible.length) % visible.length;
    paintActive(scroll);
  }
  function renderList() {
    if (countEl) countEl.textContent = `${visible.length} of ${allCommands.length} commands`;
    if (!visible.length) {
      itemEls = [];
      listEl.replaceChildren(h('div', { class: 'cmdk-empty' }, `No commands match “${inputEl.value}”`));
      inputEl.removeAttribute('aria-activedescendant');
      return;
    }
    active = Math.max(0, Math.min(visible.length - 1, active));
    const nodes = [];
    itemEls = [];
    let lastGroup = '';
    visible.forEach((cmd, index) => {
      if (cmd.group !== lastGroup) {
        lastGroup = cmd.group;
        nodes.push(h('div', { class: 'cmdk-group', role: 'presentation' }, cmd.group));
      }
      const item = h('button', {
        type: 'button', class: 'cmdk-item', role: 'option',
        id: `cmdk-item-${index}`, 'aria-selected': 'false', tabindex: '-1',
        onmousemove: () => { if (active !== index) { active = index; paintActive(false); } },
        onclick: () => runActive(index),
      }, icon(cmd.icon), h('span', { class: 'cmdk-item-label' }, cmd.label), cmd.hint ? h('span', { class: 'cmdk-item-hint' }, cmd.hint) : null);
      itemEls.push(item);
      nodes.push(item);
    });
    listEl.replaceChildren(...nodes);
    paintActive(true);
  }
  function filterList() {
    const q = inputEl.value.trim().toLowerCase();
    const terms = q.split(/\s+/).filter(Boolean);
    visible = !terms.length ? allCommands : allCommands.filter(cmd => {
      const hay = `${cmd.group} ${cmd.label} ${cmd.hint || ''} ${cmd.keywords || ''}`.toLowerCase();
      return terms.every(t => hay.indexOf(t) !== -1);
    });
    active = 0;
    renderList();
  }
    const countEl = h('span', null, `${visible.length} of ${allCommands.length} commands`);
  const overlay = h('div', { class: 'cmdk-overlay', role: 'dialog', 'aria-modal': 'true', 'aria-label': 'Command palette', onmousedown: (e) => { if (e.target === overlay) cleanup(); } },
    h('div', { class: 'cmdk' },
      h('div', { class: 'cmdk-input-row' }, icon('search'), inputEl, h('span', { class: 'cmdk-kbd' }, 'ESC')),
      listEl,
      h('div', { class: 'cmdk-foot' },
        h('span', null, '↑↓ navigate · Enter run · Esc close'),
        countEl
      )
    )
  );
  inputEl.addEventListener('input', filterList);
  overlay.addEventListener('keydown', (e) => {
    if (e.key === 'Escape') { e.preventDefault(); e.stopPropagation(); cleanup(); }
    else if (e.key === 'ArrowDown') { e.preventDefault(); if (visible.length) setActive(active + 1, true); }
    else if (e.key === 'ArrowUp') { e.preventDefault(); if (visible.length) setActive(active - 1, true); }
    else if (e.key === 'Enter') { e.preventDefault(); runActive(active); }
    else if (e.key === 'Tab') { e.preventDefault(); inputEl.focus(); }
  });
  function cleanup(immediate) {
    if (cmdkCleanup !== cleanup) return;
    document.removeEventListener('keydown', onGlobalKey, true);
    if (overlay.parentNode) {
      if (immediate || prefersReducedMotion()) {
        overlay.remove();
      } else {
        overlay.classList.add('closing');
        setTimeout(() => { if (overlay.parentNode) overlay.remove(); }, 130);
      }
    }
    const appRoot = document.getElementById('app');
    if (appRoot && 'inert' in appRoot) appRoot.inert = false;
    document.body.classList.remove('modal-open');
    cmdkCleanup = null;
    if (prevFocus && typeof prevFocus.focus === 'function' && document.contains(prevFocus)) {
      try { prevFocus.focus({ preventScroll: true }); } catch (_) { /* ignore */ }
    }
  }
  function onGlobalKey(e) {
    if (e.key === 'Escape' && document.querySelector('.cmdk-overlay:not(.closing)')) { e.preventDefault(); e.stopPropagation(); cleanup(); }
  }
  document.body.appendChild(overlay);
  document.addEventListener('keydown', onGlobalKey, true);
  const appRoot = document.getElementById('app');
  if (appRoot && 'inert' in appRoot) appRoot.inert = true;
  document.body.classList.add('modal-open');
  cmdkCleanup = cleanup;
  renderList();
  requestAnimationFrame(() => { try { inputEl.focus(); } catch (_) { /* ignore */ } });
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

  function switchTab(id, focusTab) {
    if (busy || id === activeTab) return;
    activeTab = id;
    renderTabs(Boolean(focusTab));
  }

  function renderTabs(focusTab) {
    if (closed) return;
    const buttons = tabs.map(t => h('button', {
      type: 'button',
      role: 'tab',
      id: 'connect-tab-' + t.id,
      class: `tab${activeTab === t.id ? ' active' : ''}`,
      'aria-selected': activeTab === t.id ? 'true' : 'false',
      'aria-controls': 'connect-tabpanel-' + t.id,
      tabindex: activeTab === t.id ? '0' : '-1',
      'data-tab': t.id,
      onclick: () => switchTab(t.id, true),
    }, icon(t.icon), h('span', null, t.label)));
    tabsBar.replaceChildren(...buttons);
    content.id = 'connect-tabpanel-' + activeTab;
    content.setAttribute('role', 'tabpanel');
    content.setAttribute('aria-labelledby', 'connect-tab-' + activeTab);
    if (activeTab === 'pair') renderPairForm();
    else if (activeTab === 'direct') renderDirectForm();
    else renderIphoneForm();
    if (focusTab) {
      const active = tabsBar.querySelector('[aria-selected="true"]');
      if (active) active.focus();
    }
  }
  tabsBar.addEventListener('keydown', (e) => {
    const current = tabs.findIndex(t => t.id === activeTab);
    let next = -1;
    if (e.key === 'ArrowRight') next = (current + 1) % tabs.length;
    else if (e.key === 'ArrowLeft') next = (current - 1 + tabs.length) % tabs.length;
    else if (e.key === 'Home') next = 0;
    else if (e.key === 'End') next = tabs.length - 1;
    if (next >= 0) {
      e.preventDefault();
      switchTab(tabs[next].id, true);
    }
  });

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
          if (closed) return;
          toast((res && res.message) || `Paired with ${hval}`, 'success');
          if (res && res.connected) toast(`Connected to ${res.connected}`, 'success');
          busy = false;
          await forceRefresh(false);
          if (!closed) closeModal();
        } catch (ex) {
          busy = false;
          resetButton(submit, 'link', 'Pair device');
          if (ex && ex.status === 401) return;
          if (ex && ex.data && ex.data.paired) {
            err.textContent = `${ex.data.error || 'Paired, but automatic connect failed.'} — the phone is saved under Remembered. Open Direct connect and enter its current Wireless debugging IP:port, or press Refresh once it is advertised.`;
            toast('Paired and saved, but not connected yet', 'error');
            await forceRefresh(false);
            return;
          }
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
          if (closed) return;
          toast((res && res.message) || `Connected to ${value}`, 'success');
          busy = false;
          await refreshAfterMutation();
          if (!closed) closeModal();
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

    const rememberedList = rememberedRecords(state.data);
    let remembered = null;
    if (rememberedList.length) {
      remembered = h('div', { class: 'suggestion-box remembered-box' },
        h('div', { class: 'suggestion-title' }, 'Remembered devices'),
        ...rememberedList.slice(0, 8).map(rec => {
          const label = rememberedLabel(rec);
          const key = rec.id || rec.address || label;
          return h('div', { class: 'suggestion-row' },
            h('div', { class: 'suggestion-info' },
              h('div', { class: 'suggestion-name' }, label),
              h('div', { class: 'suggestion-addr' }, `${rememberedSubtitle(rec)} · saved until you forget it`)
            ),
            h('div', { class: 'remembered-actions' },
              rec.driver === 'android' && rec.address ? h('button', {
                type: 'button', class: 'btn btn-paper btn-xs',
                onclick: () => { address.value = String(rec.address); address.focus(); },
              }, h('span', null, 'Use')) : null,
              h('button', {
                type: 'button', class: 'btn btn-paper btn-xs',
                disabled: pending.forgets.has(key),
                title: `Forget ${label}`,
                onclick: async () => {
                  const removed = await forgetRemembered(rec);
                  if (removed && !closed) renderDirectForm();
                },
              }, pending.forgets.has(key) ? spinner() : icon('trash'), h('span', null, 'Forget'))
            )
          );
        })
      );
    }

    content.replaceChildren(
      h('p', { class: 'modal-p', text: 'Connect to a phone that is already listening for ADB over Wi-Fi. On Android 11+, use the IP address and port shown under Wireless debugging. If you omit the port, 5555 is used.' }),
      form,
      remembered,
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
  let closed = false;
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
    onClose: () => { closed = true; },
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
  const decoderSelect = h('select', { class: 'input feature-select', id: 'ios-decoder', 'aria-labelledby': 'ios-decoder-label' },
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
  const qualitySelect = h('select', { class: 'input feature-select', id: 'mirror-quality', 'aria-labelledby': 'mirror-quality-label' },
    qualityOptions.map(([value, label]) => h('option', { value, selected: value === currentQuality }, label))
  );
  qualitySelect.value = currentQuality;
  groups.push(h('div', { class: 'feature-group' },
    h('div', { class: 'feature-group-title' }, 'Mirror performance'),
    h('div', { class: 'feature-row feature-select-row' },
      h('span', { class: 'feature-copy' },
        h('span', { class: 'feature-row-title', id: 'mirror-quality-label' }, 'Mirror quality'),
        h('span', { class: 'feature-row-desc' }, 'Used by Android mirror windows and iPhone streams. Changing it restarts active Android windows with the new quality and updates new iPhone streams live. Adaptive lowers resolution, quality, and frame rate when bandwidth is tight — including phone hotspots and slow Wi-Fi. You can also change it from the iPhone viewer toolbar.')
      ),
      qualitySelect
    )
  ));
  groups.push(h('div', { class: 'feature-group' },
    h('div', { class: 'feature-group-title' }, 'iPhone mirror decoder'),
    h('div', { class: 'feature-row feature-select-row' },
      h('span', { class: 'feature-copy' },
        h('span', { class: 'feature-row-title', id: 'ios-decoder-label' }, 'Decoder for iPhone mirror sessions'),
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
      state.mirrorQuality = qualitySelect.value;
      if (closed) return;
      toast('Features updated', 'success');
      await forceRefresh(false);
      if (!closed) closeModal();
    } catch (e) {
      resetButton(saveBtn, 'check', 'Save');
      if (closed || (e && e.status === 401)) return;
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
  const ui = { status: null, loading: true, error: '', scanning: false, busy: {}, timer: null, closed: false, lastSig: '' };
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
      const poweredOff = st.powered === false;
      nodes.push(h('div', { class: 'bt-status-card card' },
        h('div', { class: 'bt-status-top' },
          h('span', { class: 'sticker state-pill state-offline' }, h('span', { class: 'dot' }), h('span', null, poweredOff ? 'Powered off' : 'Unavailable')),
          h('span', { class: 'meta-text' }, poweredOff ? 'Bluetooth adapter is off' : 'Bluetooth-assisted setup is Linux only')
        ),
        h('div', { class: 'bt-status-text' }, poweredOff
          ? 'Turn Bluetooth on (for example with bluetoothctl power on or your desktop settings), then re-check to scan for phones.'
          : 'PhoneGlide uses BlueZ (bluetoothctl) for pairing and NetworkManager (nmcli) to join the phone’s Bluetooth PAN. On this host those tools are not available. Use USB or Wi-Fi pairing instead.')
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
    if (ui.closed) return;
    const sig = JSON.stringify({ status: ui.status, error: ui.error });
    if (showLoading || sig !== ui.lastSig) {
      ui.lastSig = sig;
      renderBt();
    }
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
      ui.lastSig = '';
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
    polling: false,
    pending: 0,
    pendingPolls: 0,
    pendingTimer: null,
    driver: String(deviceId).indexOf('ios:') === 0 ? 'ios' : 'android',
  };

  const chipSlot = h('span', { class: 'slot' });
  const refreshBtn = h('button', { type: 'button', class: 'btn btn-paper btn-sm', onclick: () => load(true) }, icon('refresh'), h('span', null, 'Refresh'));
  const noticeSlot = h('div', { class: 'slot' });
  const qualityControl = ui.driver === 'android'
    ? h('label', { class: 'panel-quality', title: 'Android mirror/app window quality — changing it restarts active windows' },
        h('span', { class: 'sr-only' }, 'Mirror quality'),
        h('select', {
          class: 'mirror-quality-select session-quality-select', 'aria-label': 'Mirror quality for Android windows',
          onchange: (event) => setMirrorQuality(event.target.value),
        }, MIRROR_QUALITY_OPTIONS.map(([value, label]) => h('option', { value, selected: value === state.mirrorQuality }, label)))
      )
    : null;

  const searchInput = h('input', {
    class: 'input search-input', id: 'apps-search', type: 'search', placeholder: 'Search apps by name or package…',
    'aria-label': 'Search apps', autocomplete: 'off', spellcheck: 'false',
  });
  let searchTimer = null;
  searchInput.addEventListener('input', () => {
    if (searchTimer) clearTimeout(searchTimer);
    searchTimer = setTimeout(() => { searchTimer = null; ui.search = searchInput.value; renderList(); }, 50);
  });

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
    buildPanelHeader(copy('Apps', 'App drawer'), 'grid', [qualityControl, chipSlot, refreshBtn]),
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
      if (!ui.apps.length) {
        listEl.classList.remove('is-busy');
        countEl.textContent = 'Loading…';
        listEl.replaceChildren(...Array.from({ length: 8 }, () => h('div', { class: 'app-tile app-skeleton', 'aria-hidden': 'true' },
          h('span', { class: 'sk sk-glyph' }),
          h('span', { class: 'sk sk-line' }),
          h('span', { class: 'sk sk-line short' })
        )));
        return;
      }
      /* Refresh with existing apps: keep the grid mounted and dim it until fresh data arrives. */
    }
    if (ui.error) {
      listEl.classList.remove('is-busy');
      listEl.replaceChildren(errorState('Could not load apps', ui.error, () => load(true)));
      countEl.textContent = '';
      return;
    }
    const q = ui.search.trim().toLowerCase();
    const filtered = ui.apps.filter(a => !q || appTitle(a).toLowerCase().indexOf(q) !== -1 || String(a.label || '').toLowerCase().indexOf(q) !== -1 || a.package.toLowerCase().indexOf(q) !== -1);
    filtered.sort((a, b) => (Number(a.system) - Number(b.system)) || appTitle(a).localeCompare(appTitle(b), undefined, { sensitivity: 'base' }));
    countEl.textContent = `${filtered.length} of ${ui.apps.length} app${ui.apps.length === 1 ? '' : 's'}`;

    if (!filtered.length) {
      listEl.classList.remove('is-busy');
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
        class: `app-row app-tile tile-${tone}${dark ? ' tile-dark' : ''}${disabled && !launching ? ' is-disabled' : ''}${launching ? ' is-launching' : ''}`,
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
          launching
            ? h('span', { class: 'app-tile-spinner', 'aria-label': 'Opening' }, spinner())
            : (app.system ? h('span', { class: 'badge badge-sys' }, 'system') : null)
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
    listEl.classList.toggle('is-busy', ui.loading);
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
        const session = await api('/api/sessions', {
          method: 'POST',
          body: { device_id: deviceId, kind: 'app', package: app.package, title: appTitle(app) },
        });
        if (session && session.state === 'error') {
          toast(`Could not open ${appTitle(app)}: ${session.error || 'window failed to start'}`, 'error');
        } else {
          toast(`Opening ${appTitle(app)} in a new window`, 'success');
        }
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
    if (ui.pendingTimer) { clearTimeout(ui.pendingTimer); ui.pendingTimer = null; }
    if (showBusy) {
      ui.pendingPolls = 0;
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
        // Labels come from the cache or APK manifests; slow extractions
        // continue in the background and are picked up by pending polls.
        api(appsPath, { timeout: 30000 }),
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
        const value = appsRes.value || {};
        const raw = Array.isArray(value.apps) ? value.apps : (Array.isArray(value) ? value : []);
        ui.apps = raw.filter(a => a && typeof a === 'object' && a.package)
          .map(a => ({ package: String(a.package), label: String(a.label || a.package), system: Boolean(a.system) }));
        ui.pending = Number(value.pending) || 0;
        ui.error = '';
      } else {
        ui.apps = [];
        ui.pending = 0;
        ui.error = (appsRes.reason && appsRes.reason.message) || 'Could not load apps.';
      }
    } catch (e) {
      if (seq !== ui.seq) return;
      if (e && e.status === 401) return;
      ui.apps = [];
      ui.pending = 0;
      ui.error = (e && e.message) || 'Could not load apps.';
    } finally {
      if (seq === ui.seq) {
        ui.loading = false;
        resetButton(refreshBtn, 'refresh', 'Refresh');
        if (state.token) { renderHeader(); renderNotice(); renderList(); }
        if (ui.pending > 0 && ui.pendingPolls < 45) schedulePendingRefresh();
      }
    }
  }

  function schedulePendingRefresh() {
    if (ui.pendingTimer) return;
    ui.pendingTimer = setTimeout(() => {
      ui.pendingTimer = null;
      if (!state.token || document.hidden) return;
      ui.pendingPolls += 1;
      load(false);
    }, 2000);
    state.panelTimers.push(ui.pendingTimer);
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
    if (document.hidden || !state.token || ui.polling) return;
    ui.polling = true;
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
    } finally {
      ui.polling = false;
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
    loadingPath: '',
    keepEntries: false,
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
    const samePath = path === (ui.path || '/sdcard');
    ui.loadingPath = path;
    ui.keepEntries = samePath && ui.entries.length > 0;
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
    try {
      for (let i = 0; i < files.length; i++) {
        const file = files[i];
        ui.uploading = { total: files.length, done: i, name: file.name };
        updateToolbar();
        try {
          await api(`/api/devices/${encodeURIComponent(deviceId)}/files?path=${encodeURIComponent(dir)}&name=${encodeURIComponent(file.name)}`, { method: 'PUT', body: file, timeout: 0 });
          uploaded++;
        } catch (e) {
          if (e && e.status === 401) return;
          failed++;
          toast(`Upload failed for ${file.name}: ${(e && e.message) || 'unknown error'}`, 'error');
        }
      }
    } finally {
      ui.uploading = null;
      updateToolbar();
      if (state.token) {
        if (uploaded > 0) toast(`Uploaded ${uploaded} file${uploaded === 1 ? '' : 's'} to ${dir}`, 'success');
        await loadDir(ui.path || dir, false);
      }
    }
  });

  function renderList() {
    if (ui.checking) {
      listEl.classList.remove('is-busy');
      listEl.replaceChildren(listState(spinner(), 'Checking device…'));
      return;
    }
    if (ui.deviceError) {
      listEl.classList.remove('is-busy');
      listEl.replaceChildren(errorState('Could not load device', ui.deviceError, () => loadDevice(true)));
      return;
    }
    if (ui.unsupported) {
      listEl.classList.remove('is-busy');
      listEl.replaceChildren(h('div', { class: 'list-state' },
        h('span', { class: 'list-state-icon' }, icon('folder')),
        h('div', { class: 'list-state-body' },
          h('div', { class: 'list-state-title' }, 'File browsing isn’t enabled for this device'),
          h('div', { class: 'list-state-text' }, 'Files are available on Android devices that report the files capability.')
        )
      ));
      return;
    }
    if (ui.loading && !(ui.keepEntries && ui.entries.length)) {
      listEl.classList.remove('is-busy');
      listEl.replaceChildren(listState(spinner(), 'Loading folder…'));
      return;
    }
    if (ui.error) {
      listEl.classList.remove('is-busy');
      listEl.replaceChildren(errorState('Could not open folder', ui.error, () => loadDir(ui.path, false)));
      return;
    }
    const entries = ui.entries.slice().sort((a, b) => (Number(Boolean(b.is_dir)) - Number(Boolean(a.is_dir))) || String(a.name).localeCompare(String(b.name), undefined, { sensitivity: 'base' }));
    if (!entries.length) {
      listEl.classList.remove('is-busy');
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
      const downloadUrl = `/api/devices/${encodeURIComponent(deviceId)}/files/download?path=${encodeURIComponent(entry.path)}`;
      const downloadEntry = async () => {
        try {
          const res = await fetch(downloadUrl, { headers: state.token ? { 'X-PhoneGlide-Token': state.token } : {}, cache: 'no-store' });
          if (res.status === 401) { handleUnauthorized(); return; }
          if (!res.ok) throw new Error(`Download failed (${res.status})`);
          const blobUrl = URL.createObjectURL(await res.blob());
          const a = document.createElement('a');
          a.href = blobUrl;
          a.download = entry.name;
          document.body.appendChild(a);
          a.click();
          a.remove();
          setTimeout(() => URL.revokeObjectURL(blobUrl), 2000);
        } catch (e) {
          toast(`Download failed for ${entry.name}: ${(e && e.message) || 'unknown error'}`, 'error');
        }
      };
      return h('div', { class: `file-row${isDir ? ' is-dir' : ''}` },
        mainNode,
        h('div', { class: 'file-actions' },
          isDir
            ? null
            : h('button', {
              type: 'button', class: 'icon-btn',
              title: `Download ${entry.name}`, 'aria-label': `Download ${entry.name}`,
              onclick: downloadEntry,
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
    listEl.classList.toggle('is-busy', ui.loading);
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
  const ui = { device: null, loading: true, error: '', mirroring: false, disconnecting: false, iosWireless: false, androidWireless: false, lastJson: '', seq: 0, polling: false };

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
      if (session && session.state === 'error') {
        toast(`Mirror failed: ${session.error || 'viewer failed to start'}`, 'error');
      } else {
        toast(`Started ${session && session.title ? session.title : 'mirror'}`, 'success');
        if (session && typeof session.url === 'string' && session.url) {
          openSessionUrl(session.url, session.title || 'PhoneGlide Viewer');
        }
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
      }, ui.mirroring ? spinner() : icon('cast'), h('span', null, ui.mirroring ? 'Starting…' : copy('Mirror', 'Mirror phone'))),
      h('button', {
        type: 'button', class: 'btn btn-yellow', disabled: !online || caps.apps === false, title: 'Open the App drawer panel',
        onclick: () => openPanel('apps', dev.id || deviceId),
      }, icon('grid'), h('span', null, copy('Apps', 'App drawer'))),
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
            h('p', { class: 'panel-hero-sub poster-sub' }, [dev.model && dev.model !== dev.name ? dev.model : '', dev.os, isCalmTheme() ? '' : (dev.driver ? `${dev.driver} driver` : '')].filter(Boolean).join(' · ') || String(dev.id || ''))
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
    if (document.hidden || !state.token || ui.mirroring || ui.disconnecting || ui.loading || ui.polling) return;
    ui.polling = true;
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
    } finally {
      ui.polling = false;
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
