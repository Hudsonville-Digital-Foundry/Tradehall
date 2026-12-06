import { cva, type VariantProps } from 'class-variance-authority';
import type { ComponentProps } from 'react';

import { cn } from '@/lib/utils';

export const badgeVariants = cva(
    'inline-flex w-fit shrink-0 items-center justify-center gap-1 rounded-md border px-2 py-0.5 text-xs font-medium whitespace-nowrap',
    {
        variants: {
            variant: {
                default: 'border-transparent bg-primary text-primary-foreground',
                secondary: 'border-transparent bg-secondary text-secondary-foreground',
                outline: 'text-foreground',
                destructive: 'border-transparent bg-destructive/15 text-destructive',
                success: 'border-transparent bg-success/15 text-success',
                warning: 'border-transparent bg-warning/15 text-warning',
                info: 'border-transparent bg-info/15 text-info',
            },
        },
        defaultVariants: { variant: 'default' },
    },
);

export function Badge({
    className,
    variant,
    tone,
    ...props
}: ComponentProps<'span'> &
    VariantProps<typeof badgeVariants> & {
        /** The older name for the status variants, which module pages still use. */
        tone?: 'neutral' | 'good' | 'warn' | 'bad';
    }) {
    const fromTone = tone && { neutral: 'secondary', good: 'success', warn: 'warning', bad: 'destructive' }[tone];

    return (
        <span
            data-slot="badge"
            className={cn(
                badgeVariants({ variant: variant ?? (fromTone as typeof variant) ?? 'secondary' }),
                className,
            )}
            {...props}
        />
    );
}
