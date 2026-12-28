# macOS 27 UI Kit: values the app uses

Read from the kit's Sketch file (not in the repository; its SF fonts are
Apple-licensed and never copied). 1 kit point = 1 CSS px. The values in use are
in `frontend/src/app.css`; where they differ from the kit, the last section says
why.

## Window and sidebar
| | Value |
|---|---|
| Window radius | 16 |
| Unified toolbar | 52 high; title 15px bold, left aligned |
| Traffic lights | 14 across, 9 apart, at 18,19 |
| Sidebar | 256 wide, edge to edge; rows 32, selection radius 8, neutral 5.5% fill |
| Counts | plain secondary text |

## Colours (light / dark)
| | Light | Dark |
|---|---|---|
| Content | #ffffff | #1e1e1e |
| Sidebar (opaque) | #fbfbfb | #0a0a0a |
| Sidebar selection | black .055 | white .055 |
| Sidebar icons, blue | #0078f0 | #0a99ff |
| Blue accent | #0088ff | #0091ff |
| Labels 1, 2 | black .85, .5 | white 1, .55 |
| Fills 1–5 | black .1 .08 .05 .03 .02 | white, same |
| Separator | rgba(60,60,67,.29) | white .1 |
| Red, orange, yellow, green | #ff383c #ff8d28 #ffcc00 #34c759 | #ff4245 #ff9230 #ffd600 #30d158 |
| Alert scrim | rgba(171,171,171,.6) | rgba(23,23,23,.62) |

The kit draws only the blue accent and has no graphite: the other accents use
the system colour of the same name, and graphite the kit's grey.

## Type
13/16 body (components mostly medium weight); 11/14 bold section header; 15
title3; alert title 13 bold, message 13 regular.

## Controls
| | Value |
|---|---|
| Button, field, select | 24 high, radius 6; 28 capsule in alerts and banners |
| Toolbar action | 36 high neutral glass capsule |
| Field border | black .05, dark white .04; focus ring accent .5 |
| Button focus ring | accent .25 |
| Switch | 44x20 |
| Checkbox, radio | 16 |
| Segmented | 24 high, radius 6, dividers between unselected; accent fill |
| Group box | radius 12, fill .03; rows 12 apart, divider .05 |
| Spinner | 8 spokes turned into a stepped arc |
| Sheet | 390 wide, radius 26, opaque; title 14 bold; buttons 24 high, destructive far left |
| Alert | 260 wide, radius 26, padding 20 16 16, 28px pill buttons |
| Menu | radius 12, 24px rows, highlight #0069f9 radius 8 |
| Notification | 344 wide, padding 12 14 12 10, 16 apart, radius 20 |
| Unfocused window | grey traffic lights, sidebar, title and accent controls |

## Where the app differs, and why
- Icons are Lucide, not SF Symbols.
- IDs and codes use SF Pro with fixed-width digits; the kit has no monospace.
- The sidebar is see-through only on Windows 11 22H2 or newer (Acrylic).
  Elsewhere it is solid.
- Accept/Decline and Copy sit inside banners; the kit's banners have no buttons.
- The frameless window draws no drop shadow.
- Liquid Glass is approximated with a blur and saturation; refraction has no CSS
  equivalent.
- The kit has no hover or pressed traffic lights; their glyphs follow macOS.
- Below 640px (Android) the phone layout stays; it takes the colours and fonts.

The kit's secondary text (black .5) is under 4.5:1 contrast on white, and so is
the accent used as text. Both are kept as the kit has them.
