# Themes and keyboard shortcuts

## Pasting a theme

Settings > Theme takes any shadcn/ui theme. Copy one from [tweakcn](https://tweakcn.com) or [ui.shadcn.com/themes](https://ui.shadcn.com/themes), then press **Paste a theme**, or just press Ctrl+V (⌘V on a Mac) anywhere on the Theme page. Tradehall accepts:

- The CSS, with its `:root` and `.dark` blocks. `@layer base` wrappers, comments, and the `@theme inline` block are fine.
- The theme's JSON, as a shadcn registry item (`cssVars` with `theme`, `light`, and `dark`) or tweakcn's own export.
- A tweakcn link, such as `https://tweakcn.com/themes/<id>`. Tradehall fetches the theme from tweakcn itself, and fetches links from tweakcn.com and ui.shadcn.com only.

Colours in hex, rgb, hsl, oklch, oklab, lab, or lch all work, as do Tailwind 3's bare HSL numbers (`222.2 84% 4.9%`). `--radius` sets the corners, and `--font-sans` picks the matching font when Tradehall has it.

Before anything changes, the preview shows your current theme beside the pasted one in light and dark, and lists:

- **Worked out from its other colours**: tokens the paste left out that Tradehall filled the way shadcn does, such as the sidebar from the page colours in themes made before shadcn had a sidebar.
- **Kept from your current theme**: tokens nothing could stand in for. Success, warning, and info are always here, since shadcn themes have no such colours.
- **Not used by Tradehall**: chart colours, shadows, spacing, and fonts Tradehall doesn't offer.

**Apply to the editor** fills the colour editor so you can tweak it before saving; **Apply and save** saves it straight away. Either way the theme is stored as editable colours, never as code. If a theme was pasted into Settings > Custom code instead, that page offers to open it in the theme editor. **Copy CSS** above the colour editor copies the current theme back out as shadcn CSS.

## Keyboard shortcuts

Press `?` on any page to see every shortcut. The defaults:

| Keys | Does |
| --- | --- |
| Ctrl+K or ⌘K | Search pages, records, and actions |
| `/` | Focus the page's search box, or open search |
| Ctrl+Enter or ⌘Enter | Save the form you're typing in |
| Shift+D | Switch light and dark |
| `G` then a letter | Go to a page: `G D` dashboard, `G C` clients, `G T` tickets, `G P` projects, `G F` forms, `G N` domains, `G L` leads, `G M` chat, `G O` proposals, `G Q` quotes, `G K` contracts, `G I` invoices, `G A` agents, `G U` automations, `G S` settings. In the portal, `G H` is home and the same letters open its pages |
| `N` then a letter | Start something: `N C` client, `N T` ticket, `N I` invoice, `N Q` quote, `N P` project, `N O` proposal, `N K` contract, `N F` form, `N L` lead |

Every sidebar page and every quick action can have a shortcut, including ones a module adds. Change them in Settings > Keyboard shortcuts: click a shortcut and press the new keys, one combination or two keys in a row. Backspace turns one off. Your shortcuts are saved to your account, so they follow you between devices.

Shortcuts without Ctrl or ⌘ never fire while you type in a field. If they get in the way of a screen reader or voice control, turn off **Single-key shortcuts** on the same page.

## Quick actions and recent items

With nothing typed, the search palette lists the records you opened lately on this device, then quick actions such as **New invoice**, then pages. A module offers quick actions from `QuickActions()` (see [Writing a module](modules.md)).

## Arranging the sidebar and dashboard

Each person can arrange their own sidebar and dashboard; nobody else's changes.

- **Pin** a page with the pin beside it in the sidebar. Pinned pages lead the sidebar and the phone tab bar.
- **Arrange the sidebar**, at the bottom of the sidebar, moves headings and pages up and down and hides pages you don't use. A hidden page still opens from search, shortcuts, and links, and shows in the sidebar while you're on it. **Reset** puts everything back.
- Headings fold with a click. Folding is kept per browser.
- **Arrange** on the dashboard moves and hides its numbers and lists the same way.

## The welcome tour

Each person gets a short tour the first time they sign in. Staff get one stop per sidebar heading, such as Work or Sales, which names the pages under it, so the tour follows their role and the modules installed; a technician who can't see invoices isn't shown them. Client contacts get a tour of the portal. The tour moves from page to page, outlines the page's entry in the sidebar, and suggests one thing to try there.

The card can shrink to a small bar with the arrow beside the close button, and the page leaves room below itself for the card, so nothing on it ends up stuck underneath. Closing the tour keeps the place. Take the tour at the bottom of the sidebar, or Take the tour in Ctrl+K, picks it up there, or starts over once it's finished. You can also give it a keyboard shortcut under Settings > Keyboard shortcuts. Tradehall remembers each person's progress on the server, so the tour opens once per person on any device. A public demo (`TRADEHALL_DEMO=true`) shares its accounts between visitors, so there each browser keeps its own progress instead.

