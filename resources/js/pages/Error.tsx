import { Head, Link } from '@inertiajs/react';

interface Props {
    error: {
        status: number;
        message: string;
    };
}

export default function Error({ error }: Props) {
    return (
        <div className="flex min-h-screen items-center justify-center bg-stone-50 px-6 text-stone-900">
            <Head title={String(error.status)} />
            <main className="text-center">
                <p className="text-5xl font-semibold text-stone-300">{error.status}</p>
                <p className="mt-2 text-sm text-stone-600">{error.message}</p>
                <Link href="/" className="mt-6 inline-block text-sm text-amber-800 hover:underline">
                    Back to the dashboard
                </Link>
            </main>
        </div>
    );
}
