import { Badge } from '@/components/ui';

export type Status = 'sent' | 'logged' | 'failed';

const labels: Record<Status, { label: string; variant: 'success' | 'secondary' | 'destructive' }> = {
    sent: { label: 'Sent', variant: 'success' },
    logged: { label: 'Logged', variant: 'secondary' },
    failed: { label: 'Failed', variant: 'destructive' },
};

export function StatusBadge({ status }: { status: Status }) {
    const { label, variant } = labels[status] ?? labels.logged;

    return <Badge variant={variant}>{label}</Badge>;
}

export function HeldNotice() {
    return (
        <p className="mb-4 rounded-md border border-info/30 bg-info/10 px-3 py-2 text-sm text-info">
            This is a demo, so Tradehall never delivers email. What it would have sent is kept here instead.
        </p>
    );
}
