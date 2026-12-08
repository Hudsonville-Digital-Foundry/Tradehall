import { ArrowLeft, Check, ClipboardPaste } from 'lucide-react';
import { useEffect, useState } from 'react';

import ThemePreview from '@/components/ThemePreview';
import { Button, Dialog, Skeleton, Textarea } from '@/components/ui';
import { applyPasted, type Font, type PastedTheme, type Theme } from '@/lib/theme';
import { cn } from '@/lib/utils';

type Mode = 'light' | 'dark';

/** Where the custom code page leaves a theme it found, for the theme editor to open. */
export const PASTE_HANDOFF_KEY = 'tradehall:theme-paste';

/** Whether pasted text is probably a shadcn theme or a link to one. */
export function looksLikeTheme(text: string): boolean {
    const trimmed = text.trim();

    return (
        /^https:\/\/(www\.)?(tweakcn\.com|ui\.shadcn\.com)\//.test(trimmed) ||
        (/--(background|primary|foreground)\s*:/.test(trimmed) && /[{]/.test(trimmed)) ||
        (/"cssVars"|"styles"/.test(trimmed) && /"(background|primary)"/.test(trimmed))
    );
}

/**
 * Reads a pasted theme on the server and shows it beside the current one before anything changes.
 * Applying it only fills the editor: the theme is saved with the editor's own Save button, or
 * straight away with "Apply and save".
 */
export default function ThemePasteDialog({
    open,
    initial,
    current,
    fonts,
    onClose,
    onApply,
}: {
    open: boolean;
    initial: string;
    current: Theme;
    fonts: Font[];
    onClose: () => void;
    onApply: (theme: Theme, save: boolean) => void;
}) {
    const [source, setSource] = useState(initial);
    const [reading, setReading] = useState(false);
    const [error, setError] = useState<string | null>(null);
    const [pasted, setPasted] = useState<PastedTheme | null>(null);
    const [mode, setMode] = useState<Mode>('light');

    useEffect(() => {
        if (!open) return;
        setSource(initial);
        setPasted(null);
        setError(null);
        if (initial.trim()) void read(initial);
        // eslint-disable-next-line react-hooks/exhaustive-deps
    }, [open, initial]);

    const read = async (text: string) => {
        setReading(true);
        setError(null);
        try {
            const response = await fetch('/settings/branding/theme/import', {
                method: 'POST',
                headers: { Accept: 'application/json', 'Content-Type': 'application/json' },
                body: JSON.stringify({ source: text }),
            });
            const body = await response.json().catch(() => ({}));
            if (!response.ok) {
                setPasted(null);
                setError(body.errors?.source?.[0] ?? body.message ?? 'That theme couldn’t be read.');
            } else {
                setPasted(body as PastedTheme);
            }
        } catch {
            setError('Couldn’t reach Tradehall. Check your connection and try again.');
        } finally {
            setReading(false);
        }
    };

    const next = pasted ? applyPasted(current, pasted) : null;
    const fontLabel = (key: string) => fonts.find((font) => font.key === key)?.label ?? key;

    return (
        <Dialog
            open={open}
            onClose={onClose}
            title="Paste a theme"
            className="sm:max-w-3xl"
            description={
                <>
                    From{' '}
                    <a href="https://tweakcn.com" target="_blank" rel="noreferrer" className="text-primary underline">
                        tweakcn
                    </a>{' '}
                    or{' '}
                    <a
                        href="https://ui.shadcn.com/themes"
                        target="_blank"
                        rel="noreferrer"
                        className="text-primary underline"
                    >
                        ui.shadcn.com/themes
                    </a>
                    : the CSS, the theme’s JSON, or its tweakcn link.
                </>
            }
            footer={
                next ? (
                    <>
                        <Button variant="ghost" className="mr-auto" onClick={() => setPasted(null)}>
                            <ArrowLeft aria-hidden />
                            Paste something else
                        </Button>
                        <Button variant="outline" onClick={() => onApply(next, false)}>
                            Apply to the editor
                        </Button>
                        <Button onClick={() => onApply(next, true)}>
                            <Check aria-hidden />
                            Apply and save
                        </Button>
                    </>
                ) : (
                    <>
                        <Button variant="ghost" onClick={onClose}>
                            Cancel
                        </Button>
                        <Button disabled={!source.trim() || reading} onClick={() => read(source)}>
                            {reading ? 'Reading…' : 'Preview theme'}
                        </Button>
                    </>
                )
            }
        >
            {!pasted && !reading && (
                <div className="space-y-3">
                    <Textarea
                        rows={10}
                        value={source}
                        onChange={(event) => setSource(event.target.value)}
                        onKeyDown={(event) => {
                            if (event.key === 'Enter' && (event.metaKey || event.ctrlKey) && source.trim()) {
                                event.preventDefault();
                                void read(source);
                            }
                        }}
                        placeholder={
                            ':root {\n  --background: oklch(1 0 0);\n  --primary: oklch(0.21 0.006 285.885);\n  ...\n}\n.dark { ... }\n\nor https://tweakcn.com/themes/…'
                        }
                        className="font-mono text-xs"
                        spellCheck={false}
                        aria-label="Theme CSS, JSON, or link"
                        data-autofocus
                    />
                    {error && (
                        <p role="alert" className="animate-fade-in text-sm text-destructive">
                            {error}
                        </p>
                    )}
                    <p className="text-xs text-muted-foreground">
                        Colours in hex, rgb, hsl, or oklch all work, including Tailwind 3’s bare HSL numbers.
                    </p>
                </div>
            )}

            {reading && (
                <div className="grid gap-4 sm:grid-cols-2" aria-label="Reading the theme">
                    {[0, 1].map((column) => (
                        <div key={column} className="space-y-2">
                            <Skeleton className="h-4 w-20" />
                            <Skeleton className="h-64 w-full rounded-lg" />
                        </div>
                    ))}
                </div>
            )}

            {pasted && next && !reading && (
                <div className="animate-fade-in space-y-4">
                    <div className="flex flex-wrap items-center justify-between gap-3">
                        <p className="text-sm">
                            {pasted.name ? (
                                <span className="font-medium">{pasted.name}: </span>
                            ) : (
                                <ClipboardPaste className="mr-1.5 inline size-4 text-muted-foreground" aria-hidden />
                            )}
                            {pasted.found} colours
                            {pasted.radius !== null && <>, {pasted.radius} rem corners</>}
                            {pasted.font_sans && <>, {fontLabel(pasted.font_sans)}</>}.
                        </p>
                        <ModeTabs mode={mode} onChange={setMode} />
                    </div>
                    <div className="grid gap-4 sm:grid-cols-2">
                        <figure className="space-y-1.5">
                            <figcaption className="text-xs font-medium text-muted-foreground">Now</figcaption>
                            <ThemePreview theme={current} fonts={fonts} mode={mode} />
                        </figure>
                        <figure className="space-y-1.5">
                            <figcaption className="text-xs font-medium text-primary">Pasted</figcaption>
                            <ThemePreview theme={next} fonts={fonts} mode={mode} />
                        </figure>
                    </div>
                    <Notes pasted={pasted} />
                </div>
            )}
        </Dialog>
    );
}

function Notes({ pasted }: { pasted: PastedTheme }) {
    const kept = pasted.missing.filter((token) => !pasted.derived.includes(token));
    const notes = [
        pasted.derived.length > 0 && {
            label: 'Worked out from its other colours',
            items: pasted.derived,
        },
        kept.length > 0 && { label: 'Kept from your current theme', items: kept },
        pasted.skipped.length > 0 && { label: 'Not used by Tradehall', items: pasted.skipped },
    ].filter((note): note is { label: string; items: string[] } => Boolean(note));

    if (notes.length === 0) return null;

    return (
        <dl className="space-y-2 rounded-md border bg-muted/40 p-3 text-xs">
            {notes.map((note) => (
                <div key={note.label} className="sm:flex sm:gap-3">
                    <dt className="shrink-0 font-medium text-foreground sm:w-56">{note.label}</dt>
                    <dd className="font-mono text-muted-foreground">{note.items.join(', ')}</dd>
                </div>
            ))}
        </dl>
    );
}

function ModeTabs({ mode, onChange }: { mode: Mode; onChange: (mode: Mode) => void }) {
    return (
        <div role="radiogroup" aria-label="Mode to preview" className="inline-flex rounded-md bg-muted p-0.5 text-xs">
            {(['light', 'dark'] as const).map((option) => (
                <button
                    key={option}
                    type="button"
                    role="radio"
                    aria-checked={mode === option}
                    onClick={() => onChange(option)}
                    className={cn(
                        'rounded px-3 py-1.5 font-medium text-muted-foreground capitalize transition-colors',
                        mode === option && 'bg-card text-foreground shadow-xs',
                    )}
                >
                    {option}
                </button>
            ))}
        </div>
    );
}
