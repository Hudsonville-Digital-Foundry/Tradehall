import { router } from '@inertiajs/react';
import { useEffect, useMemo, useState, type ReactNode } from 'react';

import BrandingTabs from '@/components/BrandingTabs';
import { Badge, Button, Field, Input, Label, Panel, Select, Textarea } from '@/components/ui';
import SettingsLayout from '@/layouts/SettingsLayout';
import {
    contrast,
    fontStylesheet,
    lighten,
    parseThemeCss,
    previewStyle,
    readableOn,
    toHex,
    type Font,
    type Theme,
    type Tokens,
} from '@/lib/theme';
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

    useFontStylesheet(fontStylesheet(fonts, [theme.font_sans, theme.font_heading]));

    const update = (changes: Partial<Theme>) =>
        setTheme((current) => ({ ...current, ...changes, preset: changes.preset ?? 'custom' }));
    const setToken = (token: string, value: string) =>
        setTheme((current) => ({ ...current, preset: 'custom', [mode]: { ...current[mode], [token]: value } }));

    const save = () => {
        setSaving(true);
        router.put(
            '/settings/branding/theme',
            { ...theme },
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
                            <Field label={`Corner radius: ${theme.radius} rem`} error={errors.radius}>
                                <input
                                    type="range"
                                    min={0}
                                    max={1.5}
                                    step={0.125}
                                    value={theme.radius}
                                    onChange={(event) => update({ radius: Number(event.target.value) })}
                                    className="h-10 w-full accent-primary"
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
                        actions={<ModeSwitch mode={mode} onChange={setMode} />}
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

                    <ImportCss
                        tokens={tokens}
                        onImport={(light, dark, radius) =>
                            setTheme((current) => ({
                                ...current,
                                preset: 'custom',
                                light: { ...current.light, ...light },
                                dark: { ...current.dark, ...dark },
                                radius: radius ?? current.radius,
                            }))
                        }
                    />
                </div>

                <div className="order-first lg:order-last">
                    <div className="space-y-4 lg:sticky lg:top-6">
                        <div className="flex items-center justify-between gap-3">
                            <h2 className="text-sm font-semibold">Live preview</h2>
                            <ModeSwitch mode={mode} onChange={setMode} />
                        </div>
                        <Preview theme={theme} fonts={fonts} mode={mode} />
                        <ContrastReport tokens={theme[mode]} />
                    </div>
                </div>
            </div>

            <div className="fixed inset-x-0 bottom-0 z-20 flex flex-wrap items-center justify-end gap-2 border-t bg-background/95 px-4 py-3 backdrop-blur md:left-56 lg:static lg:mt-6 lg:justify-start lg:border-0 lg:bg-transparent lg:p-0 lg:backdrop-blur-none">
                {dirty && (
                    <span className="mr-auto text-xs text-muted-foreground lg:order-last lg:mr-0 lg:ml-2">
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
                            router.delete('/settings/branding/theme');
                        }
                    }}
                >
                    Reset
                </Button>
                <Button variant="outline" disabled={!dirty} onClick={() => setTheme(saved)}>
                    Undo changes
                </Button>
                <Button onClick={save} disabled={saving || !dirty}>
                    {saving ? 'Saving…' : 'Save theme'}
                </Button>
            </div>
        </SettingsLayout>
    );
}

function useFontStylesheet(href: string | null) {
    useEffect(() => {
        if (!href || document.querySelector(`link[href="${href}"]`)) return;

        const link = document.createElement('link');
        link.rel = 'stylesheet';
        link.href = href;
        document.head.appendChild(link);
    }, [href]);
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

function ImportCss({
    tokens,
    onImport,
}: {
    tokens: string[];
    onImport: (light: Tokens, dark: Tokens, radius?: number) => void;
}) {
    const [css, setCss] = useState('');
    const [message, setMessage] = useState<string | null>(null);

    return (
        <Panel
            title="Import a shadcn theme"
            description={
                <>
                    Paste the CSS from{' '}
                    <a
                        href="https://ui.shadcn.com/themes"
                        target="_blank"
                        rel="noreferrer"
                        className="text-primary underline"
                    >
                        ui.shadcn.com/themes
                    </a>{' '}
                    or{' '}
                    <a href="https://tweakcn.com" target="_blank" rel="noreferrer" className="text-primary underline">
                        tweakcn
                    </a>
                    , with its :root and .dark blocks.
                </>
            }
        >
            <Textarea
                rows={5}
                value={css}
                onChange={(event) => setCss(event.target.value)}
                placeholder={':root {\n  --primary: oklch(0.21 0.006 285.885);\n  ...\n}\n.dark { ... }'}
                className="font-mono text-xs"
                spellCheck={false}
            />
            <div className="mt-3 flex flex-wrap items-center gap-3">
                <Button
                    variant="outline"
                    disabled={!css.trim()}
                    onClick={() => {
                        const parsed = parseThemeCss(css, tokens);
                        if (parsed.found === 0) {
                            setMessage('No theme colours found. Paste the :root { ... } and .dark { ... } blocks.');

                            return;
                        }
                        onImport(parsed.light, parsed.dark, parsed.radius);
                        setMessage(`Imported ${parsed.found} colours. Check the preview, then save.`);
                        setCss('');
                    }}
                >
                    Import
                </Button>
                {message && <span className="text-sm text-muted-foreground">{message}</span>}
            </div>
        </Panel>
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

/** A small staff page drawn with the theme being edited, without changing the rest of this page. */
function Preview({ theme, fonts, mode }: { theme: Theme; fonts: Font[]; mode: Mode }) {
    return (
        <div
            className={cn('overflow-hidden rounded-lg border shadow-sm', mode === 'dark' && 'dark')}
            style={previewStyle(theme, fonts, mode)}
            aria-label={`Preview in ${mode} mode`}
        >
            <div className="flex min-h-[26rem] bg-background text-foreground">
                <div className="hidden w-28 shrink-0 flex-col gap-1 border-r border-sidebar-border bg-sidebar p-2 text-xs text-sidebar-foreground min-[420px]:flex">
                    <div className="mb-2 px-2 py-1 font-semibold">Your business</div>
                    <div className="rounded-md bg-sidebar-accent px-2 py-1.5 font-medium text-sidebar-accent-foreground">
                        Dashboard
                    </div>
                    <div className="rounded-md px-2 py-1.5">Clients</div>
                    <div className="rounded-md px-2 py-1.5">Invoices</div>
                    <div className="rounded-md px-2 py-1.5">Support</div>
                </div>
                <div className="min-w-0 flex-1 space-y-3 p-3">
                    <div>
                        <h1 className="text-lg font-semibold tracking-tight">Invoices</h1>
                        <p className="text-xs text-muted-foreground">Everything you've billed this month.</p>
                    </div>
                    <div className="rounded-lg border bg-card p-3 text-card-foreground shadow-xs">
                        <div className="flex items-center justify-between gap-2">
                            <h2 className="text-sm font-semibold">INV-1042</h2>
                            <Badge tone="good">Paid</Badge>
                        </div>
                        <p className="mt-1 text-xs text-muted-foreground">
                            Acme Dental · <a className="text-primary hover:underline">View invoice</a>
                        </p>
                        <div className="mt-3 flex flex-wrap gap-2">
                            <PreviewButton>Send</PreviewButton>
                            <PreviewButton variant="outline">Print</PreviewButton>
                            <PreviewButton variant="secondary">Duplicate</PreviewButton>
                        </div>
                    </div>
                    <div className="rounded-lg border bg-card p-3 shadow-xs">
                        <Field label="Client email">
                            <Input readOnly value="office@acme.test" />
                        </Field>
                        <div className="mt-3 flex flex-wrap gap-1.5">
                            <Badge tone="warn">Overdue</Badge>
                            <Badge tone="bad">Failed</Badge>
                            <Badge variant="info">Draft</Badge>
                            <Badge tone="neutral">Recurring</Badge>
                        </div>
                    </div>
                    <div className="rounded-md border border-destructive/30 bg-destructive/10 px-3 py-2 text-xs text-destructive">
                        Card declined. Ask the client to update it.
                    </div>
                </div>
            </div>
        </div>
    );
}

function PreviewButton({
    variant = 'default',
    children,
}: {
    variant?: 'default' | 'outline' | 'secondary';
    children: ReactNode;
}) {
    return (
        <Button size="sm" variant={variant} tabIndex={-1}>
            {children}
        </Button>
    );
}
