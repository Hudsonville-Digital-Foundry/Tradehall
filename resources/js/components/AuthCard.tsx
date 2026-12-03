import { Head, usePage } from '@inertiajs/react';
import type { ReactNode } from 'react';

import { brandStyle } from '@/lib/brand';
import type { SharedProps } from '@/types';

/** The centred card that login, password, and invitation pages sit in, with the business's logo. */
export default function AuthCard({
    title,
    heading,
    children,
}: {
    title: string;
    heading: string;
    children: ReactNode;
}) {
    const { brand } = usePage<SharedProps>().props;

    return (
        <div className="flex min-h-screen flex-col items-center justify-center bg-stone-100 px-4 py-10">
            <Head title={title} />
            <style>{brandStyle(brand?.color)}</style>
            <div className="w-full max-w-sm rounded-lg border border-stone-200 bg-white p-6 shadow-sm sm:p-8">
                {brand?.logo_url && (
                    <img src={brand.logo_url} alt={brand.name} className="mb-6 max-h-12 max-w-48 object-contain" />
                )}
                <h1 className="mb-6 text-xl font-semibold text-stone-900">{heading}</h1>
                {children}
            </div>
            {brand?.powered_by && <p className="mt-6 text-xs text-stone-500">Powered by Tradehall</p>}
        </div>
    );
}
