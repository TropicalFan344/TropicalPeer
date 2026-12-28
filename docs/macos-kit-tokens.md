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
| Button, field, select | 24 high (radius 6) or 28 (capsule) |
| Switch | 44x20 small, 54x24 regular |
| Checkbox, radio | 16 |
| Segmented | accent fill, white text |
| Group box | radius 12, fill .03 |
| Alert | 260 wide, radius 26, 28px pill buttons |
| Menu | radius 12, 24px rows, highlight #0069f9 radius 8 |
| Notification | 344 wide, radius 20, shadow 0 4px 16px black .1 |
| Popover, sheet | radius 20–26 |

## Where the app differs, and why
- Secondary text is #6e6e6e, not black .5, which is under 4.5:1 on white.
- Accent-coloured text is darker than accent fills, for the same reason.
- Buttons are the 28px capsule size and switches the 44x20 size.
- The window corner is 12, and the frameless window draws no drop shadow.
- Liquid Glass is approximated with a blur and saturation; refraction has no CSS
  equivalent.
- The kit has no hover or pressed traffic lights; their glyphs follow macOS.
