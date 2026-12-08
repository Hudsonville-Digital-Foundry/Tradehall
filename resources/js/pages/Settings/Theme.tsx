import { router } from '@inertiajs/react';
import { ClipboardPaste, Copy } from 'lucide-react';
import { useEffect, useMemo, useState } from 'react';

import BrandingTabs from '@/components/BrandingTabs';
import ThemePasteDialog, { looksLikeTheme, PASTE_HANDOFF_KEY } from '@/components/ThemePasteDialog';
import ThemePreview from '@/components/ThemePreview';
import { Badge, Button, Field, Input, Kbd, Label, Panel, Select } from '@/components/ui';
import SettingsLayout from '@/layouts/SettingsLayout';
import { contrast, lighten, readableOn, themeCss, toHex, type Font, type Theme, type Tokens } from '@/lib/theme';
import { isMacPlatform } from '@/lib/shortcuts';
import { toast } from '@/lib/toast';
import { useUnsavedChanges } from '@/lib/unsaved';
import { cn } from '@/lib/utils';

interface Preset {
    key: string;
    label: string;
    theme: Theme;
}

type Mode = 'light' | 'dark';

const groups: { label: string; hint: string; tokens: string[] }[] = [
    {
        label: 'Brand',
        hint: 'Buttons, links, focus rings, and the active tab.',
        tokens: ['primary', 'primary-foreground', 'ring'],
    },
    {
        label: 'Page',
        hint: 'The page behind everything, and the cards and menus on it.',
        tokens: ['background', 'foreground', 'card', 'card-foreground', 'popover', 'popover-foreground'],
    },
    {
        label: 'Subtle',
        hint: 'Secondary buttons, quiet text, hover states, and lines.',
        tokens: [
            'secondary',
            'secondary-foreground',
            'muted',
            'muted-foreground',
            'accent',
            'accent-foreground',
            'border',
            'input',
        ],
    },
    {
        label: 'Status',
        hint: 'Errors, paid and done, needs attention, and notices.',
        tokens: [
            'destructive',
            'destructive-foreground',
            'success',
            'success-foreground',
            'warning',
            'warning-foreground',
            'info',
            'info-foreground',
        ],
    },
    {
        label: 'Sidebar',
        hint: 'The staff menu and the bar at the top on phones.',
        tokens: [
            'sidebar',
            'sidebar-foreground',
            'sidebar-primary',
            'sidebar-primary-foreground',
            'sidebar-accent',
            'sidebar-accent-foreground',
            'sidebar-border',
            'sidebar-ring',
        ],
    },
];

const checks: { label: string; background: string; text: string }[] = [
    { label: 'Text on the page', background: 'background', text: 'foreground' },
    { label: 'Quiet text on the page', background: 'background', text: 'muted-foreground' },
    { label: 'Text on cards', background: 'card', text: 'card-foreground' },
    { label: 'Button text', background: 'primary', text: 'primary-foreground' },
    { label: 'Links on cards', background: 'card', text: 'primary' },
    { label: 'Sidebar text', background: 'sidebar', text: 'sidebar-foreground' },
    { label: 'Error text on cards', background: 'card', text: 'destructive' },
];

export default function ThemeEditor({
    theme: saved,
    presets,
    tokens,
    fonts,
    appearances,
}: {
    theme: Theme;
    presets: Preset[];
    tokens: string[];
    fonts: Font[];
    appearances: Theme['appearance'][];
}) {
    const [theme, setTheme] = useState<Theme>(saved);
    const [mode, setMode] = useState<Mode>(() =>
        typeof document !== 'undefined' && document.documentElement.classList.contains('dark') ? 'dark' : 'light',
    );
    const [errors, setErrors] = useState<Record<string, string>>({});
    const [saving, setSaving] = useState(false);
    const dirty = useMemo(() => JSON.stringify(theme) !== JSON.stringify(saved), [theme, saved]);
    const leave = useUnsavedChanges(dirty);
    const [isMac, setIsMac] = useState(false);
    useEffect(() => setIsMac(isMacPlatform()), []);
    const [paste, setPaste] = useState<{ open: boolean; text: string }>({ open: false, text: '' });

    // A theme pasted anywhere on the page, outside a field, opens the paste preview. So does one
    // the custom code page found and sent here.
    useEffect(() => {
        const handedOver = sessionStorage.getItem(PASTE_HANDOFF_KEY);
        if (handedOver) {
            sessionStorage.removeItem(PASTE_HANDOFF_KEY);
            setPaste({ open: true, text: handedOver });
        }

        const onPaste = (event: ClipboardEvent) => {
            const target = event.target as HTMLElement | null;
            if (target?.closest('input, textarea, select, [contenteditable="true"], [role="dialog"]')) return;
            const text = event.clipboardData?.getData('text/plain') ?? '';
            if (!looksLikeTheme(text)) return;
            event.preventDefault();
            setPaste({ open: true, text });
        };
        document.addEventListener('paste', onPaste);

        return () => document.removeEventListener('paste', onPaste);
    }, []);

    const update = (changes: Partial<Theme>) =>
        setTheme((current) => ({ ...current, ...changes, preset: changes.preset ?? 'custom' }));
    const setToken = (token: string, value: string) =>
        setTheme((current) => ({ ...current, preset: 'custom', [mode]: { ...current[mode], [token]: value } }));

    const save = (next: Theme = theme) => {
        setSaving(true);
        leave();
        router.put(
            '/settings/branding/theme',
            { ...next },
            {
                onError: (failures) => setErrors(failures),
                onFinish: () => setSaving(false),
            },
        );
    };

    return (
        <SettingsLayout
            title="Theme"
            description="Colours, fonts, and corners for every staff page, the client portal, and the login page."
        >
            <BrandingTabs />

            <div className="grid gap-6 pb-24 lg:grid-cols-[minmax(0,1fr)_minmax(0,24rem)] lg:pb-0">
                <div className="space-y-6">
                    <Panel
                        title="Paste a theme"
                        description="Bring in a theme from tweakcn or ui.shadcn.com. Its colours land in the editor below, ready to tweak."
                    >
                        <div className="flex flex-wrap items-center gap-3">
                            <Button onClick={() => setPaste({ open: true, text: '' })}>
                                <ClipboardPaste aria-hidden />
                                Paste a theme
                            </Button>
                            <span className="text-xs text-muted-foreground">
                                Or press <Kbd>{isMac ? '⌘' : 'Ctrl'}</Kbd> <Kbd>V</Kbd> anywhere on this page with a
                                theme copied.
                            </span>
                        </div>
                    </Panel>

                    <Panel title="Start from a preset">
                        <div className="grid grid-cols-2 gap-2 sm:grid-cols-4">
                            {presets.map((preset) => (
                                <button
                                    key={preset.key}
                                    type="button"
                                    onClick={() => setTheme({ ...preset.theme, appearance: theme.appearance })}
                                    aria-pressed={theme.preset === preset.key}
                                    className={cn(
                                        'rounded-md border p-2 text-left text-sm transition-colors hover:bg-accent',
                                        theme.preset === preset.key && 'border-primary ring-2 ring-ring/40',
                                    )}
                                >
                                    <span className="flex h-8 overflow-hidden rounded">
                                        <span className="w-1/4" style={{ background: preset.theme.light.sidebar }} />
                                        <span
                                            className="flex flex-1 items-center justify-center"
                                            style={{ background: preset.theme.light.background }}
                                        >
                                            <span
                                                className="h-3 w-8 rounded-sm"
                                                style={{ background: preset.theme.light.primary }}
                                            />
                                        </span>
                                        <span
                                            className="flex w-1/4 items-center justify-center"
                                            style={{ background: preset.theme.dark.background }}
                                        >
                                            <span
                                                className="size-3 rounded-full"
                                                style={{ background: preset.theme.dark.primary }}
                                            />
                                        </span>
                                    </span>
                                    <span className="mt-1.5 block font-medium">{preset.label}</span>
                                </button>
                            ))}
                        </div>
                    </Panel>

                    <Panel
                        title="Brand colour"
                        description="Sets buttons, links, and highlights in both modes. Fine-tune below."
                    >
                        <BrandColor
                            value={theme.light.primary}
                            onChange={(color) => {
                                const darkColor = lighten(color, 0.25);
                                setTheme((current) => ({
                                    ...current,
                                    preset: 'custom',
                                    light: {
                                        ...current.light,
                                        primary: color,
                                        'primary-foreground': readableOn(color),
                                        ring: color,
                                        'sidebar-primary': color,
                                        'sidebar-primary-foreground': readableOn(color),
                                        'sidebar-ring': color,
                                    },
                                    dark: {
                                        ...current.dark,
                                        primary: darkColor,
                                        'primary-foreground': readableOn(darkColor),
                                        ring: darkColor,
                                        'sidebar-primary': darkColor,
                                        'sidebar-primary-foreground': readableOn(darkColor),
                                        'sidebar-ring': darkColor,
                                    },
                                }));
                            }}
                        />
                    </Panel>

                    <Panel title="Type and shape">
                        <div className="grid gap-4 sm:grid-cols-2">
                            <Field label="Text font" error={errors.font_sans}>
                                <Select
                                    value={theme.font_sans}
                                    onChange={(event) => update({ font_sans: event.target.value })}
                                >
                                    {fonts.map((font) => (
                                        <option key={font.key} value={font.key}>
                                            {font.label}
                                        </option>
                                    ))}
                                </Select>
                            </Field>
                            <Field label="Heading font" error={errors.font_heading}>
                                <Select
                                    value={theme.font_heading}
                                    onChange={(event) => update({ font_heading: event.target.value })}
                                >
                                    {fonts.map((font) => (
                                        <option key={font.key} value={font.key}>
                                            {font.label}
                                        </option>
                                    ))}
                                </Select>
                            </Field>
                            <Field label="Corner radius" error={errors.radius} hint={`${theme.radius} rem`}>
                                <input
                                    type="range"
                                    min={0}
                                    max={1.5}
                                    step={0.125}
                                    value={theme.radius}
                                    onChange={(event) => update({ radius: Number(event.target.value) })}
                                    className="h-10 w-full accent-primary sm:h-9"
                                />
                            </Field>
                            <Field
                                label="Default appearance"
                                error={errors.appearance}
                                hint="What a visitor sees until they pick light or dark themselves."
                            >
                                <Select
                                    value={theme.appearance}
                                    onChange={(event) =>
                                        update({
                                            appearance: event.target.value as Theme['appearance'],
                                            preset: theme.preset,
                                        })
                                    }
                                >
                                    {appearances.map((appearance) => (
                                        <option key={appearance} value={appearance}>
                                            {{ system: 'Follow the device', light: 'Light', dark: 'Dark' }[appearance]}
                                        </option>
                                    ))}
                                </Select>
                            </Field>
                        </div>
                    </Panel>

                    <Panel
                        title="Colours"
                        description="Every shadcn/ui colour token. Accepts hex, rgb, hsl, or oklch."
                        actions={
                            <div className="flex items-center gap-1">
                                <Button
                                    variant="ghost"
                                    size="sm"
                                    title="Copy this theme as CSS"
                                    onClick={() =>
                                        navigator.clipboard
                                            .writeText(themeCss(theme, tokens, fonts))
                                            .then(() => toast('Theme copied as CSS.', { tone: 'info' }))
                                    }
                                >
                                    <Copy aria-hidden />
                                    <span className="sr-only sm:not-sr-only">Copy CSS</span>
                                </Button>
                                <ModeSwitch mode={mode} onChange={setMode} />
                            </div>
                        }
                    >
                        {(errors.light || errors.dark) && (
                            <p className="mb-4 text-sm text-destructive">{errors.light ?? errors.dark}</p>
                        )}
                        <div className="space-y-2">
                            {groups.map((group, index) => (
                                <details key={group.label} open={index === 0} className="group rounded-md border">
                                    <summary className="flex cursor-pointer list-none items-center justify-between gap-3 px-3 py-2.5 text-sm font-medium">
                                        <span>
                                            {group.label}
                                            <span className="block text-xs font-normal text-muted-foreground">
                                                {group.hint}
                                            </span>
                                        </span>
                                        <span className="flex shrink-0 -space-x-1">
                                            {group.tokens.slice(0, 4).map((token) => (
                                                <span
                                                    key={token}
                                                    className="size-4 rounded-full border border-background"
                                                    style={{ background: theme[mode][token] }}
                                                />
                                            ))}
                                        </span>
                                    </summary>
                                    <div className="grid gap-3 border-t p-3 sm:grid-cols-2">
                                        {group.tokens
                                            .filter((token) => tokens.includes(token))
                                            .map((token) => (
                                                <ColorInput
                                                    key={`${mode}-${token}`}
                                                    token={token}
                                                    value={theme[mode][token] ?? ''}
                                                    onChange={(value) => setToken(token, value)}
                                                />
                                            ))}
                                    </div>
                                </details>
                            ))}
                        </div>
                    </Panel>
                </div>

                <div className="order-first lg:order-last">
                    <div className="space-y-4 lg:sticky lg:top-6">
                        <div className="flex items-center justify-between gap-3">
                            <h2 className="text-sm font-semibold">Live preview</h2>
                            <ModeSwitch mode={mode} onChange={setMode} />
                        </div>
                        <ThemePreview theme={theme} fonts={fonts} mode={mode} />
                        <ContrastReport tokens={theme[mode]} />
                    </div>
                </div>
            </div>

            <div className="fixed inset-x-0 bottom-0 z-20 flex flex-wrap items-center justify-end gap-2 border-t bg-background/95 px-4 py-3 backdrop-blur md:left-56 lg:static lg:mt-6 lg:justify-start lg:border-0 lg:bg-transparent lg:p-0 lg:backdrop-blur-none">
                {dirty && (
                    <span className="mr-auto flex animate-fade-in items-center gap-1.5 text-xs text-muted-foreground lg:order-last lg:mr-0 lg:ml-2">
                        <span className="size-1.5 rounded-full bg-warning" aria-hidden />
                        Unsaved changes
                    </span>
                )}
                <Button
                    variant="ghost"
                    onClick={() => {
                        if (
                            window.confirm(
                                'Go back to the default Tradehall theme? Your colours and fonts will be replaced.',
                            )
                        ) {
                            leave();
                            router.delete('/settings/branding/theme');
                        }
                    }}
                >
                    Reset
                </Button>
                <Button variant="outline" disabled={!dirty} onClick={() => setTheme(saved)}>
                    Undo changes
                </Button>
                <Button onClick={() => save()} disabled={saving || !dirty}>
                    {saving ? 'Saving…' : 'Save theme'}
                </Button>
            </div>
            <ThemePasteDialog
                open={paste.open}
                initial={paste.text}
                current={theme}
                fonts={fonts}
                onClose={() => setPaste({ open: false, text: '' })}
                onApply={(next, andSave) => {
                    setTheme(next);
                    setPaste({ open: false, text: '' });
                    if (andSave) {
                        save(next);
                    } else {
                        toast('Theme applied. Check it over, then save.', { tone: 'info' });
                    }
                }}
            />
        </SettingsLayout>
    );
}

function ModeSwitch({ mode, onChange }: { mode: Mode; onChange: (mode: Mode) => void }) {
    return (
        <div role="radiogroup" aria-label="Mode to edit" className="inline-flex rounded-md bg-muted p-0.5 text-xs">
            {(['light', 'dark'] as const).map((option) => (
                <button
                    key={option}
                    type="button"
                    role="radio"
                    aria-checked={mode === option}
                    onClick={() => onChange(option)}
                    className={cn(
                        'rounded px-3 py-1.5 font-medium capitalize text-muted-foreground',
                        mode === option && 'bg-card text-foreground shadow-xs',
                    )}
                >
                    {option}
                </button>
            ))}
        </div>
    );
}

function BrandColor({ value, onChange }: { value: string; onChange: (color: string) => void }) {
    const hex = toHex(value) ?? '#b45309';

    return (
        <div className="flex items-center gap-3">
            <input
                type="color"
                value={hex}
                onChange={(event) => onChange(event.target.value)}
                aria-label="Pick your brand colour"
                className="h-11 w-14 shrink-0 cursor-pointer rounded-md border border-input bg-card p-1"
            />
            <div className="text-sm">
                <div className="font-medium">{hex}</div>
                <div className="text-muted-foreground">
                    Text on it switches between white and black to stay readable.
                </div>
            </div>
        </div>
    );
}

function ColorInput({ token, value, onChange }: { token: string; value: string; onChange: (value: string) => void }) {
    const [text, setText] = useState(value);
    const hex = toHex(value);

    useEffect(() => setText(value), [value]);

    return (
        <div>
            <Label
                htmlFor={`token-${token}`}
                className="mb-1.5 block font-mono text-xs font-normal text-muted-foreground"
            >
                {token}
            </Label>
            <div className="flex items-center gap-2">
                <span
                    className="relative size-10 shrink-0 overflow-hidden rounded-md border border-input sm:size-9"
                    style={{ background: value }}
                >
                    <input
                        type="color"
                        value={hex ?? '#000000'}
                        onChange={(event) => onChange(event.target.value)}
                        aria-label={`Pick ${token}`}
                        className="absolute inset-0 size-full cursor-pointer opacity-0"
                    />
                </span>
                <Input
                    id={`token-${token}`}
                    value={text}
                    spellCheck={false}
                    autoCapitalize="off"
                    onChange={(event) => setText(event.target.value)}
                    onBlur={() => text.trim() !== value && onChange(text.trim())}
                    className="font-mono text-sm"
                />
            </div>
        </div>
    );
}

function ContrastReport({ tokens }: { tokens: Tokens }) {
    const results = checks.map((check) => ({
        ...check,
        ratio: contrast(tokens[check.background], tokens[check.text]),
    }));
    const failing = results.filter((result) => result.ratio !== null && result.ratio < 4.5);

    return (
        <details className="rounded-md border bg-card text-sm" open={failing.length > 0}>
            <summary className="flex cursor-pointer list-none items-center justify-between px-3 py-2.5">
                <span className="font-medium">Readability</span>
                {failing.length > 0 ? (
                    <Badge tone="warn">{failing.length} hard to read</Badge>
                ) : (
                    <Badge tone="good">All readable</Badge>
                )}
            </summary>
            <ul className="divide-y border-t">
                {results.map((result) => (
                    <li key={result.label} className="flex items-center justify-between gap-3 px-3 py-2">
                        <span className="text-muted-foreground">{result.label}</span>
                        <span
                            className={cn(
                                'font-mono text-xs',
                                result.ratio !== null && result.ratio < 4.5 && 'font-semibold text-destructive',
                            )}
                        >
                            {result.ratio === null ? 'n/a' : `${result.ratio.toFixed(1)}:1`}
                        </span>
                    </li>
                ))}
            </ul>
            <p className="border-t px-3 py-2 text-xs text-muted-foreground">
                Aim for 4.5:1 or more so text is easy to read.
            </p>
        </details>
    );
}
