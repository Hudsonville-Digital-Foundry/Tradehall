import { Link } from '@inertiajs/react';

import { formatDateTime, titleCase } from '@/lib/format';
import type { Activity } from '@/types';

export default function ActivityFeed({ activities, linkable = true }: { activities: Activity[]; linkable?: boolean }) {
    if (activities.length === 0) {
        return <p className="text-sm text-muted-foreground">Nothing has happened yet.</p>;
    }

    return (
        <ol className="space-y-3">
            {activities.map((activity) => (
                <li key={activity.id} className="flex gap-3 text-sm">
                    <span className="mt-1.5 size-2 shrink-0 rounded-full bg-primary" aria-hidden />
                    <div>
                        {linkable && activity.url ? (
                            <Link href={activity.url} className="font-medium hover:underline">
                                {activity.description}
                            </Link>
                        ) : (
                            <span className="font-medium">{activity.description}</span>
                        )}
                        <div className="text-xs text-muted-foreground">
                            {titleCase(activity.module)} · {formatDateTime(activity.created_at)}
                        </div>
                    </div>
                </li>
            ))}
        </ol>
    );
}
