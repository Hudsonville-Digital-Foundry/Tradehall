import type { ComponentProps } from 'react';

import { cn } from '@/lib/utils';

/** A grey block standing in for content that's on its way. */
export function Skeleton({ className, ...props }: ComponentProps<'div'>) {
    return <div aria-hidden className={cn('animate-shimmer rounded-md bg-muted', className)} {...props} />;
}

/** A key or key combination, such as ⌘K. */
export function Kbd({ className, ...props }: ComponentProps<'kbd'>) {
    return (
        <kbd
            className={cn(
                'inline-flex h-5 min-w-5 items-center justify-center rounded border border-b-2 bg-muted px-1 font-sans text-[11px] font-medium text-muted-foreground',
                className,
            )}
            {...props}
        />
    );
}
