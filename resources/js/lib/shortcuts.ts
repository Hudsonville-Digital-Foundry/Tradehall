import type { NavItem, QuickAction, ShortcutSettings } from '@/types';

/**
 * Keyboard shortcuts. A binding is one step, such as "mod+k" or "?", or two steps pressed one after
 * the other, such as "g c". "mod" is ⌘ on a Mac and Ctrl everywhere else. Every action has a
 * default here; a user's changes are saved on the server (handlers/shortcuts) and only override.
 */

export interface ShortcutAction {
    id: string;
    label: string;
    group: 'General' | 'Go to' | 'Create';
    defaultBinding: string;
    /** Runs even while typing in a field. Only for bindings with mod, which typing never sends. */
    inFields?: boolean;
}

/** Default "g then letter" keys for sidebar pages, by where they go. */
const goDefaults: Record<string, string> = {
    '/': 'g d',
    '/portal': 'g h',
    '/clients': 'g c',
    '/tickets': 'g t',
    '/invoices': 'g i',
    '/quotes': 'g q',
    '/projects': 'g p',
    '/chat': 'g m',
    '/proposals': 'g o',
    '/contracts': 'g k',
    '/agents': 'g a',
    '/automations': 'g u',
    '/forms': 'g f',
    '/domains': 'g n',
    '/leads': 'g l',
    '/settings': 'g s',
    '/portal/tickets': 'g t',
    '/portal/invoices': 'g i',
    '/portal/projects': 'g p',
    '/portal/forms': 'g f',
    '/portal/domains': 'g n',
    '/portal/proposals': 'g o',
    '/portal/quotes': 'g q',
    '/portal/contracts': 'g k',
};

/** Default "n then letter" keys for quick actions, by action key. */
const createDefaults: Record<string, string> = {
    'clients.create': 'n c',
    'tickets.create': 'n t',
    'invoices.create': 'n i',
    'quotes.create': 'n q',
    'projects.create': 'n p',
    'proposals.create': 'n o',
    'contracts.create': 'n k',
    'forms.create': 'n f',
    'leads.create': 'n l',
};

/** Every action the user's keyboard can reach, from their sidebar and quick actions. */
export function shortcutActions(
    navigation: NavItem[],
    quickActions: QuickAction[],
    isStaff: boolean,
): ShortcutAction[] {
    const general: ShortcutAction[] = [
        ...(isStaff
            ? [
                  {
                      id: 'palette',
                      label: 'Search and run commands',
                      group: 'General' as const,
                      defaultBinding: 'mod+k',
                      inFields: true,
                  },
              ]
            : [
                  {
                      id: 'palette',
                      label: 'Go to a page',
                      group: 'General' as const,
                      defaultBinding: 'mod+k',
                      inFields: true,
                  },
              ]),
        { id: 'help', label: 'Show keyboard shortcuts', group: 'General', defaultBinding: '?' },
        { id: 'search', label: 'Search this page, or everything', group: 'General', defaultBinding: '/' },
        {
            id: 'submit',
            label: 'Save the form you’re in',
            group: 'General',
            defaultBinding: 'mod+enter',
            inFields: true,
        },
        { id: 'appearance', label: 'Switch light and dark', group: 'General', defaultBinding: 'shift+d' },
        { id: 'tour', label: 'Take the welcome tour', group: 'General', defaultBinding: '' },
    ];

    return [
        ...general,
        ...navigation.map((item) => ({
            id: `go:${item.href}`,
            label: item.label,
            group: 'Go to' as const,
            defaultBinding: goDefaults[item.href] ?? '',
        })),
        ...quickActions.map((action) => ({
            id: `new:${action.key}`,
            label: action.label,
            group: 'Create' as const,
            defaultBinding: createDefaults[action.key] ?? '',
        })),
    ];
}

/** Each action's binding after the user's changes, with turned-off actions bound to "". */
export function resolveBindings(actions: ShortcutAction[], settings: ShortcutSettings | null): Map<string, string> {
    const bindings = new Map<string, string>();
    for (const action of actions) {
        const saved = settings?.bindings?.[action.id];
        bindings.set(action.id, saved === 'off' ? '' : (saved ?? action.defaultBinding));
    }

    return bindings;
}

/** The changes from the defaults, as handlers/shortcuts saves them: "off" for a turned-off action. */
export function changedBindings(actions: ShortcutAction[], bindings: Map<string, string>): Record<string, string> {
    const changed: Record<string, string> = {};
    for (const action of actions) {
        const binding = bindings.get(action.id) ?? '';
        if (binding !== action.defaultBinding) changed[action.id] = binding || 'off';
    }

    return changed;
}

// Mirrors the pattern in handlers/shortcuts.
const STEP = String.raw`((mod|ctrl|alt|shift)\+)*([a-z0-9]|f[0-9]{1,2}|space|up|down|left|right|escape|enter|backspace|delete|tab|[^\sa-z0-9+<>])`;
const BINDING = new RegExp(`^${STEP}( ${STEP})?$`);

/** Whether a key press can be saved as a shortcut. Keys like Home or Page Up can't. */
export function isBindable(binding: string): boolean {
    return BINDING.test(binding);
}

const MODIFIER_KEYS = new Set(['Shift', 'Control', 'Alt', 'Meta', 'CapsLock', 'Fn', 'OS', 'Hyper', 'Super']);

const keyNames: Record<string, string> = {
    ' ': 'space',
    ArrowUp: 'up',
    ArrowDown: 'down',
    ArrowLeft: 'left',
    ArrowRight: 'right',
    Escape: 'escape',
    Enter: 'enter',
    Backspace: 'backspace',
    Delete: 'delete',
    Tab: 'tab',
};

/**
 * The step a key press makes, such as "mod+k" or "?", or null for a lone modifier. Shift is left
 * out for keys whose character already shows it, like "?" and "A" → "shift+a".
 */
export function stepFromEvent(event: KeyboardEvent, isMac = isMacPlatform()): string | null {
    if (MODIFIER_KEYS.has(event.key)) return null;

    let key = keyNames[event.key] ?? event.key;
    // Alt on a Mac types other characters, so read the physical key instead.
    if (event.altKey && /^Key[A-Z]$/.test(event.code)) key = event.code.slice(3);
    if (event.altKey && /^Digit\d$/.test(event.code)) key = event.code.slice(5);

    const letter = /^[a-z]$/i.test(key);
    const parts: string[] = [];
    if (isMac ? event.metaKey : event.ctrlKey) parts.push('mod');
    if (isMac && event.ctrlKey) parts.push('ctrl');
    if (event.altKey) parts.push('alt');
    if (event.shiftKey && (letter || key.length > 1)) parts.push('shift');
    parts.push(key.toLowerCase());

    return parts.join('+');
}

export function isMacPlatform(): boolean {
    return typeof navigator !== 'undefined' && /Mac|iPhone|iPad/.test(navigator.platform);
}

/** Whether the step needs a modifier that typing text never sends. */
export function hasCommandModifier(step: string): boolean {
    return /(^|\+)(mod|ctrl|alt)\+/.test(step);
}

/** Whether the person is typing somewhere a plain key press belongs to the field. */
export function isTyping(target: EventTarget | null): boolean {
    const element = target as HTMLElement | null;
    if (!element || !element.closest) return false;

    return Boolean(
        element.closest(
            'input:not([type=checkbox]):not([type=radio]):not([type=button]), textarea, select, [contenteditable=""], [contenteditable="true"]',
        ),
    );
}

const symbols: Record<string, string> = {
    mod: '⌘',
    ctrl: '⌃',
    alt: '⌥',
    shift: '⇧',
    enter: '↵',
    escape: 'Esc',
    up: '↑',
    down: '↓',
    left: '←',
    right: '→',
    space: 'Space',
    backspace: '⌫',
    delete: 'Del',
    tab: 'Tab',
};

/** The keys of a binding for display: [["⌘", "K"]] on a Mac, [["G"], ["C"]] for a sequence. */
export function bindingKeys(binding: string, isMac = isMacPlatform()): string[][] {
    if (!binding) return [];

    return binding.split(' ').map((step) =>
        step.split('+').map((part) => {
            if (!isMac && ['mod', 'ctrl', 'alt', 'shift'].includes(part)) {
                return { mod: 'Ctrl', ctrl: 'Ctrl', alt: 'Alt', shift: 'Shift' }[part] ?? part;
            }

            return symbols[part] ?? (part.length === 1 ? part.toUpperCase() : part);
        }),
    );
}

/** The binding as plain text, such as "⌘K" or "G then C". */
export function bindingLabel(binding: string, isMac = isMacPlatform()): string {
    return bindingKeys(binding, isMac)
        .map((step) => step.join(isMac ? '' : '+'))
        .join(' then ');
}

/**
 * Matches key presses against the bindings. Feed it each press; it returns the action to run, or
 * null. A press that starts a sequence waits up to a second for the next one.
 */
export class ShortcutMatcher {
    private pending: string | null = null;
    private timer: number | undefined;

    constructor(private bindings: Map<string, string>) {}

    match(step: string): { action: string | null; waiting: boolean } {
        window.clearTimeout(this.timer);
        const candidates = [...this.bindings.entries()].filter(([, binding]) => binding !== '');

        if (this.pending) {
            const sequence = `${this.pending} ${step}`;
            this.pending = null;
            const found = candidates.find(([, binding]) => binding === sequence);
            if (found) return { action: found[0], waiting: false };
        }

        const exact = candidates.find(([, binding]) => binding === step);
        if (exact) return { action: exact[0], waiting: false };

        if (candidates.some(([, binding]) => binding.startsWith(`${step} `))) {
            this.pending = step;
            this.timer = window.setTimeout(() => (this.pending = null), 1000);

            return { action: null, waiting: true };
        }

        return { action: null, waiting: false };
    }

    reset() {
        window.clearTimeout(this.timer);
        this.pending = null;
    }
}

/** Ask the layout to show the keyboard shortcuts overlay. */
export function openShortcutHelp() {
    window.dispatchEvent(new Event('tradehall:shortcut-help'));
}
