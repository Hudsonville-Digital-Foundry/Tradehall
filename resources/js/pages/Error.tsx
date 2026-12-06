import { Head, Link } from '@inertiajs/react';

interface Props {
    error: {
        status: number;
        message: string;
    };
}

export default function Error({ error }: Props) {
    return (
        <div className="flex min-h-screen items-center justify-center bg-muted px-6 text-foreground">
            <Head title={String(error.status)} />
            <main className="text-center">
                <p className="text-5xl font-semibold text-muted-foreground/60">{error.status}</p>
                <p className="mt-2 text-sm text-muted-foreground">{error.message}</p>
                <Link href="/" className="mt-6 inline-block text-sm text-primary hover:underline">
                    Back to the dashboard
                </Link>
            </main>
        </div>
    );
}
