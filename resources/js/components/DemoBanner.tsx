import { usePage } from '@inertiajs/react';
import { RotateCcw } from 'lucide-react';
import { useEffect, useState } from 'react';

import type { SharedProps } from '@/types';

function untilReset(at: string, now: number): string {
    const minutes = Math.max(0, Math.ceil((new Date(at).getTime() - now) / 60000));
    if (minutes < 60) return `${minutes} min`;
    const hours = Math.floor(minutes / 60);

    return `${hours} h ${minutes % 60} min`;
}

/** Tells demo visitors that everything they see is shared and starts over soon. */
export default function DemoBanner({ className = '' }: { className?: string }) {
    const { demo } = usePage<SharedProps>().props;
    const [now, setNow] = useState(() => Date.now());

    useEffect(() => {
        if (!demo) return;
        const timer = window.setInterval(() => setNow(Date.now()), 30000);

        return () => window.clearInterval(timer);
    }, [demo]);

    if (!demo) return null;

    const at = new Date(demo.next_reset_at).toLocaleTimeString([], { hour: 'numeric', minute: '2-digit' });

    return (
        <div
            className={`flex items-start gap-2 rounded-lg border border-info/30 bg-info/10 px-3 py-2 text-sm text-foreground ${className}`}
        >
            <RotateCcw className="mt-0.5 size-4 shrink-0 text-info" aria-hidden />
            <p>
                <span className="font-medium">Public demo.</span> Other visitors can see what you add, and everything
                starts over at {at} (in {untilReset(demo.next_reset_at, now)}). Email is never delivered (owners can
                read it under Settings, Sent email), and payments and AI agents are switched off.
            </p>
        </div>
    );
}
