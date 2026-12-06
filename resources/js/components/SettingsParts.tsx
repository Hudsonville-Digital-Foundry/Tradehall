/** Small pieces the File storage and Backups settings pages share. */
import type { ReactNode } from 'react';

import { cn } from '@/lib/utils';

export function Choice({
    name,
    checked,
    onChange,
    disabled,
    title,
    detail,
}: {
    name: string;
    checked: boolean;
    onChange: () => void;
    disabled?: boolean;
    title: string;
    detail: string;
}) {
    return (
        <label
            className={cn(
                'flex cursor-pointer items-start gap-3 rounded-md border p-3 text-sm transition-colors',
                checked ? 'border-primary bg-primary/5' : 'hover:bg-muted/50',
                disabled && 'cursor-not-allowed opacity-60',
            )}
        >
            <input
                type="radio"
                name={name}
                checked={checked}
                onChange={onChange}
                disabled={disabled}
                className="mt-0.5 size-4 accent-primary"
            />
            <span>
                <span className="block font-medium text-foreground">{title}</span>
                <span className="block text-muted-foreground">{detail}</span>
            </span>
        </label>
    );
}

export function Notice({ tone = 'info', children }: { tone?: 'info' | 'error'; children: ReactNode }) {
    return (
        <p
            className={cn(
                'rounded-md border px-3 py-2 text-sm',
                tone === 'error'
                    ? 'border-destructive/30 bg-destructive/10 text-destructive'
                    : 'bg-muted/50 text-muted-foreground',
            )}
        >
            {children}
        </p>
    );
}

export function Code({ children }: { children: ReactNode }) {
    return <code className="rounded bg-muted px-1 py-0.5 text-xs [overflow-wrap:anywhere]">{children}</code>;
}
