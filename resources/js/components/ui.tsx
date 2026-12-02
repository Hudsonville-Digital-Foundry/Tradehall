import { Link } from '@inertiajs/react';
import type { ComponentProps, ReactNode } from 'react';

export function PageHeader({
    title,
    description,
    actions,
}: {
    title: string;
    description?: ReactNode;
    actions?: ReactNode;
}) {
    return (
        <div className="mb-6 flex flex-wrap items-end justify-between gap-4">
            <div>
                <h1 className="text-2xl font-semibold text-stone-900">{title}</h1>
                {description && <p className="mt-1 text-sm text-stone-500">{description}</p>}
            </div>
            {actions && <div className="flex gap-2">{actions}</div>}
        </div>
    );
}

export function Panel({ title, actions, children }: { title?: string; actions?: ReactNode; children: ReactNode }) {
    return (
        <section className="rounded-lg border border-stone-200 bg-white">
            {title && (
                <header className="flex items-center justify-between border-b border-stone-200 px-4 py-3">
                    <h2 className="text-sm font-semibold text-stone-700">{title}</h2>
                    {actions}
                </header>
            )}
            <div className="p-4">{children}</div>
        </section>
    );
}

const buttonStyles = {
    primary: 'bg-amber-700 text-white hover:bg-amber-800',
    secondary: 'border border-stone-300 bg-white text-stone-700 hover:bg-stone-50',
};

export function Button({
    variant = 'primary',
    className = '',
    ...props
}: ComponentProps<'button'> & { variant?: keyof typeof buttonStyles }) {
    return (
        <button
            className={`rounded-md px-3 py-2 text-sm font-medium disabled:opacity-50 ${buttonStyles[variant]} ${className}`}
            {...props}
        />
    );
}

export function ButtonLink({
    variant = 'primary',
    className = '',
    ...props
}: ComponentProps<typeof Link> & { variant?: keyof typeof buttonStyles }) {
    return (
        <Link className={`rounded-md px-3 py-2 text-sm font-medium ${buttonStyles[variant]} ${className}`} {...props} />
    );
}

export function Field({ label, error, children }: { label: string; error?: string; children: ReactNode }) {
    return (
        <label className="block">
            <span className="mb-1 block text-sm font-medium text-stone-700">{label}</span>
            {children}
            {error && <span className="mt-1 block text-sm text-red-700">{error}</span>}
        </label>
    );
}

export const inputClass =
    'block w-full rounded-md border border-stone-300 px-3 py-2 text-sm shadow-xs focus:border-amber-600 focus:ring-1 focus:ring-amber-600 focus:outline-none';

export function Badge({
    tone = 'neutral',
    children,
}: {
    tone?: 'neutral' | 'good' | 'warn' | 'bad';
    children: ReactNode;
}) {
    const tones = {
        neutral: 'bg-stone-100 text-stone-700',
        good: 'bg-green-100 text-green-800',
        warn: 'bg-amber-100 text-amber-800',
        bad: 'bg-red-100 text-red-800',
    };

    return (
        <span className={`inline-flex rounded-full px-2 py-0.5 text-xs font-medium ${tones[tone]}`}>{children}</span>
    );
}

export function Table({ headers, children, empty }: { headers: string[]; children: ReactNode; empty?: string }) {
    const rows = Array.isArray(children) ? children.length : children ? 1 : 0;

    if (rows === 0 && empty) {
        return <p className="py-6 text-center text-sm text-stone-500">{empty}</p>;
    }

    return (
        <table className="w-full text-left text-sm">
            <thead>
                <tr className="border-b border-stone-200 text-xs tracking-wide text-stone-500 uppercase">
                    {headers.map((header) => (
                        <th key={header} className="px-2 py-2 font-medium">
                            {header}
                        </th>
                    ))}
                </tr>
            </thead>
            <tbody className="divide-y divide-stone-100">{children}</tbody>
        </table>
    );
}

export function Cell({ children, className = '' }: { children: ReactNode; className?: string }) {
    return <td className={`px-2 py-2 ${className}`}>{children}</td>;
}
