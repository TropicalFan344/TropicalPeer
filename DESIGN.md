---
name: TropicalPeer
description: Peer-to-peer file sending for everyday people, looking and behaving like a Mac app.
colors:
  ground: "#ffffff"
  ground-dark: "#1e1e1e"
  sidebar: "#fbfbfb"
  sidebar-dark: "#0a0a0a"
  group: "#f7f7f7"
  group-dark: "#262626"
  ink: "rgba(0,0,0,0.85)"
  ink-dark: "#ffffff"
  muted: "rgba(0,0,0,0.5)"
  muted-dark: "rgba(255,255,255,0.55)"
  accent: "#0088ff"
  accent-dark: "#0091ff"
  ok: "#1a7f37"
  warn: "#9a5b00"
  bad: "#d70015"
typography:
  toolbar-title: { fontFamily: "system (SF Pro on a Mac)", fontSize: "15px", fontWeight: 700 }
  body: { fontFamily: "system (SF Pro on a Mac)", fontSize: "13px", lineHeight: 1.38 }
  section: { fontSize: "13px", fontWeight: 700 }
  small: { fontSize: "11px", lineHeight: 1.27 }
  id: { fontFamily: "system, fixed-width digits", fontSize: "11px" }
rounded:
  row: "8px"
  group: "12px"
  window: "16px"
  banner: "20px"
  dialog: "26px"
  control: "6px"
  capsule: "9999px"
sizes:
  toolbar: "52px"
  sidebar: "256px"
  sidebar-row: "32px"
  button: "24px"
  banner-button: "28px"
  toolbar-button: "36px"
  touch-target: "44px"
---

# Design System: TropicalPeer

## Overview

The desktop app follows Apple's macOS 27 UI Kit on Windows, macOS and Linux.
The values read from the kit are in `docs/macos-kit-tokens.md`; the ones in use
are CSS variables in `frontend/src/app.css`. Android keeps its phone layout and
takes the same colours and controls, without window chrome.

The name, logo and app icon are TropicalPeer's own and don't change.

## Colors

- Neutral window: white content, a faint grey sidebar, grey group boxes. Dark is
  `#1e1e1e` with a near-black sidebar.
- One accent, chosen in Settings: blue (default), purple, pink, red, orange,
  yellow, green or graphite. It marks default buttons, selection in controls,
  switches, progress and sidebar icons. Yellow takes dark text.
- Green, orange and red report state, always with words.
- Components use token names (`bg-surface`, `text-muted`, `bg-primary`), never
  hex. The exceptions are QR codes, the traffic lights and the accent swatches.

## Typography

SF Pro, as the kit: the system's on a Mac, and elsewhere a copy in
`frontend/public/fonts/` when there is one. That folder is git-ignored, because
Apple's licence doesn't allow redistributing the font; without it the system
font is used. 13px body and controls, 15px bold toolbar titles, 11px secondary
detail. A phone uses 14px, and 16px in fields so browsers don't zoom.

## Layout

- Frameless window: a full-height source-list sidebar with the traffic lights at
  its head, and a unified 52px toolbar holding the page title and main action.
  Both bars drag the window; double-click zooms.
- Settings and Network are forms: rows in a group box, label left, control at
  the right edge, stacked under 640px.
- Devices are a grid of group boxes; transfers are a grouped list.
- Minimum window 760x520. Below 640px (Android) the sidebar becomes a tab bar.

## Elevation and materials

Flat by default. Menus, alerts and tooltips float on a translucent material,
banners on a lighter one, all opaque where the engine can't blur or the person
asks for less transparency. Sheets are opaque. On Windows 11 22H2 or newer the
sidebar shows Acrylic through.

## Components

- **Buttons** (`.btn-*`): 24px with 6px corners on a desktop, capsules in
  alerts, banners and on a phone. Primary is the accent, secondary a grey fill,
  danger red text on a red tint. The toolbar's action is a glass capsule.
- **Fields**: a faint 1px ring; focus is a 3.5px accent halo. Selects have up
  and down chevrons.
- **Switch, checkbox, radio** (`.switch`, `.check`, `.radio`): settings that
  apply at once are switches.
- **Segmented** and **AccentPicker** (`components/ui/`).
- **Progress** (`components/ui/Progress.svelte`): a 6px capsule; a sweeping
  partial bar while waiting. **Spinner** for work with no measure.
- **Forms** (`.form-group`, `.form-row`, `.note`): settings and network rows.
- **Alerts** (`<Dialog alert>`): small, centred, no close button.
  **Sheets** (`<Dialog>`): drop from under the toolbar, closed with Cancel
  (`.sheet-actions`, pinned at the bottom). On a phone they rise from the bottom
  and keep a close button.
- **Menus** (`.menu`): 24px rows, accent highlight.
- **Banners** (`.banner`): offers and received texts at the top right until
  answered; passing messages below them.
- **Avatars** (`Bed.svelte`): a coloured circle with initials.

An unfocused window greys its traffic lights, sidebar, title and accent controls.

## Motion

One spring-like curve, `cubic-bezier(0.32, 0.72, 0, 1)` (`easeSpring`,
`--ease-spring`). 120–180ms for control states, 220–300ms for sheets, alerts,
banners and the sidebar selection. Under reduced motion, state changes without
movement.

## Do's and Don'ts

- Do keep 44px touch targets and visible keyboard focus.
- Do say what is happening in words; colour only supports it.
- Don't commit or publish Apple fonts or artwork.
- Don't draw Mac window chrome on Android, or traffic lights on a real Mac (it
  has its own).
