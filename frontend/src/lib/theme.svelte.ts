// Appearance: follow Windows, or force light or dark. A per-device preference,
// so it lives in this WebView's storage rather than in the shared settings.
import { SystemBars, SystemBarsStyle, SystemBarType } from '@capacitor/core'
import { isAndroid } from './backend'
import { reducedMotion } from './motion'
import { WindowSetDarkTheme, WindowSetLightTheme, WindowSetSystemDefaultTheme } from '../../wailsjs/runtime/runtime'

export type Theme = 'system' | 'light' | 'dark'

export const accents = ['blue', 'purple', 'pink', 'red', 'orange', 'yellow', 'green', 'graphite'] as const
export type Accent = (typeof accents)[number]

const KEY = 'tropicalpeer.theme'
const ACCENT_KEY = 'tropicalpeer.accent'

function read(): Theme {
  try {
    const v = localStorage.getItem(KEY)
    if (v === 'light' || v === 'dark') return v
  } catch {
    // Storage unavailable: follow the system.
  }
  return 'system'
}

function readAccent(): Accent {
  try {
    const v = localStorage.getItem(ACCENT_KEY) as Accent | null
    if (v && accents.includes(v)) return v
  } catch {
    // Storage unavailable: blue.
  }
  return 'blue'
}

export const theme = $state({ value: read() })
export const accent = $state({ value: readAccent() })

const systemDark = typeof matchMedia !== 'undefined' ? matchMedia('(prefers-color-scheme: dark)') : null

const isDark = () => theme.value === 'dark' || (theme.value === 'system' && !!systemDark?.matches)

// The page is told the theme in effect, so app.css has one dark palette.
function apply() {
  const root = document.documentElement
  root.dataset.theme = isDark() ? 'dark' : 'light'
  root.dataset.accent = accent.value
  styleSystemBars()
}

// Android draws the clock and battery over the app; keep them readable on
// the ground colour, which follows the in-app choice, not the phone's.
function styleSystemBars() {
  if (!isAndroid) return
  const style = isDark() ? SystemBarsStyle.Dark : SystemBarsStyle.Light
  SystemBars.setStyle({ bar: SystemBarType.StatusBar, style }).catch(() => {})
  SystemBars.setStyle({ bar: SystemBarType.NavigationBar, style }).catch(() => {})
}

// WebKitGTK (the Linux build) can stop painting after a view transition.
const canFade = !(/Linux/.test(navigator.userAgent) && !isAndroid)

// Colours change as a short crossfade, not a hard cut.
function crossfade() {
  if (canFade && document.startViewTransition && !reducedMotion()) document.startViewTransition(apply)
  else apply()
}

function store(key: string, value: string | null) {
  try {
    if (value === null) localStorage.removeItem(key)
    else localStorage.setItem(key, value)
  } catch {
    // Not persisted; still applied for this session.
  }
}

// Windows draws its own menus and scrollbars in the window's theme.
function themeWindow() {
  if (isAndroid || !('runtime' in window)) return
  if (theme.value === 'light') WindowSetLightTheme()
  else if (theme.value === 'dark') WindowSetDarkTheme()
  else WindowSetSystemDefaultTheme()
}

export function setTheme(t: Theme) {
  theme.value = t
  crossfade()
  themeWindow()
  store(KEY, t === 'system' ? null : t)
}

export function setAccent(a: Accent) {
  accent.value = a
  crossfade()
  store(ACCENT_KEY, a === 'blue' ? null : a)
}

/** Applies the saved choices before the first paint. */
export function initTheme() {
  apply()
  themeWindow()
  systemDark?.addEventListener('change', apply)
}
