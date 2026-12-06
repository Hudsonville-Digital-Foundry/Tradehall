import { Link } from '@inertiajs/react';
import { cva, type VariantProps } from 'class-variance-authority';
import type { ComponentProps } from 'react';

import { cn } from '@/lib/utils';

export const buttonVariants = cva(
    "inline-flex shrink-0 items-center justify-center gap-2 rounded-md text-sm font-medium whitespace-nowrap transition-[color,background-color,box-shadow] outline-none focus-visible:ring-[3px] focus-visible:ring-ring/50 disabled:pointer-events-none disabled:opacity-50 [&_svg]:pointer-events-none [&_svg]:shrink-0 [&_svg:not([class*='size-'])]:size-4",
    {
        variants: {
            variant: {
                default: 'bg-primary text-primary-foreground shadow-xs hover:bg-primary/90',
                primary: 'bg-primary text-primary-foreground shadow-xs hover:bg-primary/90',
                destructive: 'bg-destructive text-destructive-foreground shadow-xs hover:bg-destructive/90',
                outline:
                    'border border-input bg-card text-foreground shadow-xs hover:bg-accent hover:text-accent-foreground',
                secondary: 'bg-secondary text-secondary-foreground shadow-xs hover:bg-secondary/80',
                ghost: 'hover:bg-accent hover:text-accent-foreground',
                link: 'text-primary underline-offset-4 hover:underline',
            },
            size: {
                default: 'h-10 px-4 py-2 has-[>svg]:px-3 sm:h-9',
                sm: 'h-9 gap-1.5 px-3 has-[>svg]:px-2.5 sm:h-8',
                lg: 'h-11 px-6 has-[>svg]:px-4',
                icon: 'size-10 sm:size-9',
            },
        },
        defaultVariants: { variant: 'default', size: 'default' },
    },
);

export type ButtonVariant = NonNullable<VariantProps<typeof buttonVariants>['variant']>;

export function Button({
    className,
    variant,
    size,
    type = 'button',
    ...props
}: ComponentProps<'button'> & VariantProps<typeof buttonVariants>) {
    return (
        <button
            data-slot="button"
            type={type}
            className={cn(buttonVariants({ variant, size, className }))}
            {...props}
        />
    );
}

/** An Inertia link that looks like a button. */
export function ButtonLink({
    className,
    variant,
    size,
    ...props
}: ComponentProps<typeof Link> & VariantProps<typeof buttonVariants>) {
    return <Link data-slot="button" className={cn(buttonVariants({ variant, size, className }))} {...props} />;
}
