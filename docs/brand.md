# Brand guidelines

The Tradehall logo, icons, colors and type, and how to use them. Everything here comes from what the app and the site already use (`public/favicon.svg`, `resources/css/app.css`, `site/src/styles/marketing.css`). Nothing was redesigned; the files just make it usable outside the code.

![The Tradehall logo on light and dark backgrounds, the one-color versions, and the mark at four sizes](../brand/preview.png)

This is the brand of the Tradehall project: the repository, the docs site, the demo and the default theme. A business running Tradehall shows its own brand to its clients (Settings > Branding and Settings > Theme), so none of this has to appear in a client portal.

## The mark and the logo

- **The mark** is an amber tile with rounded corners and a white glyph: a beam across the top with three posts under it, a hall seen from the front. It stands in for the name wherever space is short (favicons, app icons, avatars).
- **The logo** is the mark followed by the name "Tradehall" in Instrument Sans at weight 650. The name's cap height is centred on the mark, and the gap between them is about a third of the mark's width. Use the files; don't rebuild the logo by typing the name next to the mark.

## Files

The files live in [`brand/`](../brand/) in the repository. All files have transparent backgrounds. SVGs have their text turned into outlines, so they look the same without the font installed.

| File | Use it for |
| --- | --- |
| [`svg/logo-light-mode.svg`](../brand/svg/logo-light-mode.svg) | The logo on white or light backgrounds (dark text) |
| [`svg/logo-dark-mode.svg`](../brand/svg/logo-dark-mode.svg) | The logo on dark backgrounds (light text) |
| [`svg/logo-mono-black.svg`](../brand/svg/logo-mono-black.svg), [`svg/logo-mono-white.svg`](../brand/svg/logo-mono-white.svg) | One-color printing, engraving, embroidery, or a photo where the amber clashes |
| [`svg/mark.svg`](../brand/svg/mark.svg) | The mark alone, rounded |
| [`svg/mark-square.svg`](../brand/svg/mark-square.svg) | Full-bleed square, for platforms that round the corners themselves (iOS home screen, Android adaptive icons, GitHub and social avatars) |
| [`svg/mark-mono-black.svg`](../brand/svg/mark-mono-black.svg), [`svg/mark-mono-white.svg`](../brand/svg/mark-mono-white.svg) | The mark in one color, with the glyph cut out |
| `png/logo-*-{48,96,192}h.png` | Each logo at 48, 96 and 192 px tall (1x, 2x and 4x of a 48 px header) |
| `png/mark-{16...1024}.png`, `png/mark-square-{16...1024}.png` | The mark from 16 to 1024 px, including 180 (Apple touch icon) and 192 and 512 (web app manifest) |
| `png/mark-mono-*-512.png` | The one-color marks at 512 px |

The app's own icons in `public/` (`favicon.svg`, `favicon.ico`, `apple-touch-icon.png`, `icon-192.png`, `icon-512.png`, `icon-maskable-512.png`) and the site's in `site/public/` and `site/src/assets/` are the same mark.

## Colors

| Name | Hex | Where |
| --- | --- | --- |
| Amber | `#B45309` | The tile, links, primary buttons and focus rings in light mode. The brand color. |
| Bright amber | `#F59E0B` | Links and primary buttons in dark mode, where `#B45309` is too dim. The tile stays `#B45309` in both modes. |
| Ink | `#1C1917` | Text in light mode, the sidebar, dark bands on the site, the light-mode logo text |
| Paper | `#FAFAF9` | Page background in light mode, text in dark mode, the dark-mode logo text |
| Night | `#0C0A09` | Page background in dark mode |
| Muted | `#57534E` | Secondary text in light mode (`#A8A29E` in dark mode) |
| Line | `#E7E5E4` | Borders and dividers in light mode (`#292524` in dark mode) |
| White | `#FFFFFF` | The glyph on the tile, cards in light mode |

Status colors (success `#15803D`, destructive `#B91C1C`, info `#0369A1`, warning uses amber) are for states, never decoration. The full token list, with the dark mode values, is in `resources/css/app.css`. The neutrals are Tailwind's stone scale and the amber is Tailwind's amber 700 and 500, so Tailwind classes match.

Contrast: amber `#B45309` on white is 5.0:1 and white on amber is the same, so both pass WCAG AA for normal text. Bright amber on ink is 8.1:1.

## Type

- **Instrument Sans** (variable, SIL Open Font License), from `@fontsource-variable/instrument-sans` on the site and Google Fonts elsewhere.
- Body text at 400, headings at 650 with tight letter spacing (`-0.02em`), the wordmark at 650 with none.
- Fallback stack: `ui-sans-serif, system-ui, sans-serif`.
- Owners can change the app's font in Settings > Theme; the project's own pages stay on Instrument Sans.

## Using the logo

- **Pick the file by background.** Light backgrounds take `logo-light-mode`, dark backgrounds take `logo-dark-mode`. On a photo or a busy color, use a one-color version in whichever of black or white reads best, or put the logo on a plain area of the image.
- **Clear space.** Keep at least half the mark's height clear on every side of the logo, and a quarter of it around the mark alone. Nothing else (text, edges, other logos) goes in that space.
- **Minimum size.** The logo at 20 px tall on screen and 6 mm (a quarter inch) in print. Below that, use the mark alone. The mark holds up at 16 px.
- **Next to the HDF logo.** Tradehall is made by Hudsonville Digital Foundry. When both appear, keep them apart at the same height with the clear space between, and don't merge them into one lockup.

## Do and don't

Do:

- Scale the files evenly (lock the aspect ratio).
- Use the mark alone where the name is already on screen, such as a favicon or the sidebar of the app.
- Write the name as "Tradehall": one word, capital T only.

Don't:

- Recolor the mark, the glyph or the name, or put the amber tile on an amber background.
- Stretch, rotate, outline, add shadows or gradients, or put the logo in a box or panel. The files are transparent on purpose.
- Rearrange the parts (name above the mark, name on the left) or change the font of the name.
- Use the light-mode logo on a dark background or the reverse.
- Write "TradeHall", "Trade Hall" or "TRADEHALL".

## Writing

Tradehall is open source under the AGPL-3.0, and public copy can say "open source". Write in plain, specific words for people who run small service businesses. Don't use em dashes or "not X, but Y" phrasing.

## Rebuilding the files

`brand/source/build.py` draws every SVG and PNG in `brand/` and `brand/preview.png` from the mark's path and the font. To change the mark or the colors, change them in the app first, then here, and rebuild:

```sh
pip install fonttools skia-pathops cairosvg pillow
mkdir -p /tmp/fonts && curl -sSLo '/tmp/fonts/InstrumentSans[wdth,wght].ttf' 'https://raw.githubusercontent.com/google/fonts/main/ofl/instrumentsans/InstrumentSans%5Bwdth,wght%5D.ttf'
python3 brand/source/build.py /tmp/fonts
```
