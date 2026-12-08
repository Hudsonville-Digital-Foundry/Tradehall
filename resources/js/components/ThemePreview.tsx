import { useEffect, type ReactNode } from 'react';

import { Badge, Button, Field, Input } from '@/components/ui';
import { fontStylesheet, previewStyle, type Font, type Theme } from '@/lib/theme';
import { cn } from '@/lib/utils';

/** A small staff page drawn with the theme being edited, without changing the rest of this page. */
export default function ThemePreview({ theme, fonts, mode }: { theme: Theme; fonts: Font[]; mode: 'light' | 'dark' }) {
    useFontStylesheet(fontStylesheet(fonts, [theme.font_sans, theme.font_heading]));

    return (
        <div
            className={cn('overflow-hidden rounded-lg border shadow-sm transition-colors', mode === 'dark' && 'dark')}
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

function useFontStylesheet(href: string | null) {
    useEffect(() => {
        if (!href || document.querySelector(`link[href="${href}"]`)) return;

        const link = document.createElement('link');
        link.rel = 'stylesheet';
        link.href = href;
        document.head.appendChild(link);
    }, [href]);
}
