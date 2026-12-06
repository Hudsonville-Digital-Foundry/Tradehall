import { Head, usePage } from '@inertiajs/react';
import type { ReactNode } from 'react';

import AppearanceToggle from '@/components/AppearanceToggle';
import CustomHtml from '@/components/CustomHtml';
import { Card } from '@/components/ui';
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
        <div className="flex min-h-screen flex-col items-center justify-center bg-muted px-4 py-10">
            <Head title={title} />
            <Card className="w-full max-w-sm p-6 sm:p-8">
                {brand?.logo_url && (
                    <img src={brand.logo_url} alt={brand.name} className="mb-6 max-h-12 max-w-48 object-contain" />
                )}
                <h1 className="mb-6 text-xl font-semibold text-foreground">{heading}</h1>
                {children}
            </Card>
            <CustomHtml slot="login_footer" className="mt-6 w-full max-w-sm" />
            <div className="mt-6 flex items-center gap-4 text-xs text-muted-foreground">
                {brand?.powered_by && <p>Powered by Tradehall</p>}
                <AppearanceToggle />
            </div>
        </div>
    );
}
