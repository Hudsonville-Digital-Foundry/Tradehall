import { Link, usePage } from '@inertiajs/react';
import { ArrowLeft, ArrowRight, Eye, EyeOff } from 'lucide-react';
import { useState, type ReactNode } from 'react';

import { Badge, Button, Panel, PageHeader } from '@/components/ui';
import AppLayout from '@/layouts/AppLayout';
import { formatDateTime, formatMoney, titleCase } from '@/lib/format';
import { cn } from '@/lib/utils';
import type { Activity, SharedProps } from '@/types';

type Tone = 'neutral' | 'attention' | 'good';

interface Stat {
    kind: 'stat';
    label: string;
    value: number | string;
    format: 'number' | 'money' | 'hours';
    detail: string | null;
    href: string | null;
    tone: Tone;
}

interface ListItem {
    title: string;
    detail: string;
    href: string;
    badge: { label: string; tone: Tone } | null;
}

interface List {
    kind: 'list';
    title: string;
    href: string | null;
    empty: string;
    items: ListItem[];
}

type Widget = Stat | List;

interface RecentActivity extends Activity {
    client: { id: number; name: string } | null;
}

interface Props {
    widgets: Widget[];
    /** The person's own arrangement: widget names in order, and the ones they hid. */
    layout: Layout;
    clients: number;
    activity: RecentActivity[];
    update: { version: string; name: string } | null;
    backup_problem: string | null;
    update_problem: string;
    can_install: boolean;
}

export default function Dashboard({
    widgets,
    layout: saved,
    clients,
    activity,
    update,
    backup_problem,
    update_problem,
    can_install,
}: Props) {
    const { auth } = usePage<SharedProps>().props;
    const [layout, setLayout] = useState<Layout>(saved);
    const [editing, setEditing] = useState(false);
    const arranged = arrange(widgets, layout);
    const shown = editing ? arranged : arranged.filter((widget) => !layout.hidden.includes(nameOf(widget)));
    const stats = shown.filter((widget): widget is Stat => widget.kind === 'stat');
    const lists = shown.filter((widget): widget is List => widget.kind === 'list');
    const change = (next: Layout) => {
        setLayout(next);
        void fetch('/dashboard/layout', {
            method: 'PUT',
            headers: { Accept: 'application/json', 'Content-Type': 'application/json' },
            body: JSON.stringify(next),
        }).catch(() => undefined);
    };
    const move = (widget: Widget, by: number) => {
        const sameKind = arranged.filter((other) => other.kind === widget.kind).map(nameOf);
        const from = sameKind.indexOf(nameOf(widget));
        const to = from + by;
        if (to < 0 || to >= sameKind.length) return;
        [sameKind[from], sameKind[to]] = [sameKind[to], sameKind[from]];
        const others = arranged.filter((other) => other.kind !== widget.kind).map(nameOf);
        change({ ...layout, order: [...sameKind, ...others] });
    };
    const toggle = (widget: Widget) => {
        const name = nameOf(widget);
        change({
            ...layout,
            hidden: layout.hidden.includes(name)
                ? layout.hidden.filter((hidden) => hidden !== name)
                : [...layout.hidden, name],
        });
    };
    const controls = (widget: Widget) =>
        editing && (
            <WidgetControls
                hidden={layout.hidden.includes(nameOf(widget))}
                onLeft={() => move(widget, -1)}
                onRight={() => move(widget, 1)}
                onToggle={() => toggle(widget)}
            />
        );
    const firstName = auth.user?.name.split(' ')[0] ?? '';
    const today = new Date().toLocaleDateString('en-US', {
        weekday: 'long',
        month: 'long',
        day: 'numeric',
    });

    return (
        <AppLayout title="Dashboard">
            <PageHeader
                title={`${greeting()}, ${firstName}`}
                description={clients > 0 ? `${today} · ${clients} clients` : today}
                actions={
                    widgets.length > 0 && (
                        <div className="flex gap-2">
                            {editing && (layout.order.length > 0 || layout.hidden.length > 0) && (
                                <Button variant="ghost" onClick={() => change({ order: [], hidden: [] })}>
                                    Reset
                                </Button>
                            )}
                            <Button variant={editing ? 'default' : 'outline'} onClick={() => setEditing(!editing)}>
                                {editing ? 'Done' : 'Arrange'}
                            </Button>
                        </div>
                    )
                }
            />
            {editing && (
                <p className="-mt-3 mb-6 text-sm text-muted-foreground">
                    Move cards with the arrows and hide the ones you don't need. Hidden cards stay here, faded, until
                    you're done.
                </p>
            )}

            {backup_problem && (
                <div className="mb-6 flex flex-wrap items-center justify-between gap-2 rounded-md border border-destructive/30 bg-destructive/10 px-4 py-3 text-sm text-foreground">
                    <span>{backup_problem}.</span>
                    <Link href="/settings/backups" className="font-medium underline">
                        Check backups
                    </Link>
                </div>
            )}

            {update_problem && (
                <div className="mb-6 flex flex-wrap items-center justify-between gap-2 rounded-md border border-destructive/30 bg-destructive/10 px-4 py-3 text-sm text-foreground">
                    <span>{update_problem}.</span>
                    <Link href="/settings/updates" className="font-medium underline">
                        See what happened
                    </Link>
                </div>
            )}

            {update && (
                <div className="mb-6 flex flex-wrap items-center justify-between gap-2 rounded-md border border-info/30 bg-info/10 px-4 py-3 text-sm text-foreground">
                    <span>Tradehall {update.version} is available.</span>
                    <Link href="/settings/updates" className="font-medium underline">
                        {can_install ? "See what's new and update" : "See what's new and how to update"}
                    </Link>
                </div>
            )}

            {stats.length > 0 && (
                <div className="mb-6 grid grid-cols-2 gap-3 sm:gap-4 xl:grid-cols-4">
                    {stats.map((stat) => (
                        <Arranged key={stat.label} faded={editing && layout.hidden.includes(nameOf(stat))}>
                            <StatCard stat={stat} />
                            {controls(stat)}
                        </Arranged>
                    ))}
                </div>
            )}

            <div className="grid grid-cols-1 items-start gap-6 xl:grid-cols-3 [&>*]:min-w-0">
                <div className="grid grid-cols-1 gap-6 lg:grid-cols-2 xl:col-span-2 [&>*]:min-w-0">
                    {lists.map((list) => (
                        <Arranged key={list.title} faded={editing && layout.hidden.includes(nameOf(list))}>
                            <ListPanel list={list} />
                            {controls(list)}
                        </Arranged>
                    ))}
                </div>
                {activity.length > 0 && (
                    <Panel title="Recent activity">
                        <ol className="space-y-3">
                            {activity.map((entry) => (
                                <ActivityRow key={entry.id} entry={entry} />
                            ))}
                        </ol>
                    </Panel>
                )}
            </div>
        </AppLayout>
    );
}

interface Layout {
    order: string[];
    hidden: string[];
}

const nameOf = (widget: Widget) => (widget.kind === 'stat' ? `stat:${widget.label}` : `list:${widget.title}`);

/** Puts the widgets the person ordered first, in their order, and the rest after in the server's. */
function arrange(widgets: Widget[], layout: Layout): Widget[] {
    const rank = (widget: Widget) => {
        const at = layout.order.indexOf(nameOf(widget));
        return at === -1 ? layout.order.length + widgets.indexOf(widget) : at;
    };

    return [...widgets].sort((a, b) => rank(a) - rank(b));
}

function Arranged({ faded, children }: { faded: boolean; children: ReactNode }) {
    return <div className={cn('relative min-w-0', faded && 'opacity-40')}>{children}</div>;
}

function WidgetControls({
    hidden,
    onLeft,
    onRight,
    onToggle,
}: {
    hidden: boolean;
    onLeft: () => void;
    onRight: () => void;
    onToggle: () => void;
}) {
    const button =
        'rounded p-1 text-muted-foreground hover:bg-accent hover:text-foreground focus-visible:ring-2 focus-visible:ring-ring';

    return (
        <div className="absolute top-2 right-2 flex gap-0.5 rounded-md border bg-background/95 p-0.5 shadow-sm">
            <button type="button" className={button} onClick={onLeft} aria-label="Move earlier">
                <ArrowLeft className="size-3.5" aria-hidden />
            </button>
            <button type="button" className={button} onClick={onRight} aria-label="Move later">
                <ArrowRight className="size-3.5" aria-hidden />
            </button>
            <button type="button" className={button} onClick={onToggle} aria-label={hidden ? 'Show' : 'Hide'}>
                {hidden ? <Eye className="size-3.5" aria-hidden /> : <EyeOff className="size-3.5" aria-hidden />}
            </button>
        </div>
    );
}

function StatCard({ stat }: { stat: Stat }) {
    const attention = stat.tone === 'attention';
    const body = (
        <>
            <div className="flex items-center gap-2 text-sm text-muted-foreground">
                {attention && <span className="size-2 rounded-full bg-primary" aria-label="Needs attention" />}
                {stat.label}
            </div>
            <div className="mt-2 text-xl font-semibold text-foreground tabular-nums sm:text-2xl">
                {formatStat(stat)}
            </div>
            {stat.detail && (
                <div className={`mt-1 text-xs ${attention ? 'font-medium text-primary' : 'text-muted-foreground'}`}>
                    {stat.detail}
                </div>
            )}
        </>
    );
    const className = `block min-w-0 rounded-lg border bg-card p-3 sm:p-4 ${attention ? 'border-warning/50' : 'border-border'}`;

    return stat.href ? (
        <Link href={stat.href} className={`${className} transition-colors hover:border-ring`}>
            {body}
        </Link>
    ) : (
        <div className={className}>{body}</div>
    );
}

function ListPanel({ list }: { list: List }) {
    return (
        <Panel
            title={list.title}
            actions={
                list.href && (
                    <Link href={list.href} className="text-xs font-medium text-primary hover:underline">
                        View all
                    </Link>
                )
            }
        >
            {list.items.length === 0 ? (
                <p className="py-4 text-center text-sm text-muted-foreground">{list.empty}</p>
            ) : (
                <ul className="-my-2 divide-y divide-border">
                    {list.items.map((item) => (
                        <li key={item.href + item.title}>
                            <Link href={item.href} className="group flex items-center justify-between gap-3 py-2">
                                <span className="min-w-0">
                                    <span className="block truncate text-sm font-medium group-hover:underline">
                                        {item.title}
                                    </span>
                                    <span className="block truncate text-xs text-muted-foreground">{item.detail}</span>
                                </span>
                                {item.badge && (
                                    <span className="shrink-0 whitespace-nowrap">
                                        <Badge tone={item.badge.tone === 'attention' ? 'warn' : item.badge.tone}>
                                            {item.badge.label}
                                        </Badge>
                                    </span>
                                )}
                            </Link>
                        </li>
                    ))}
                </ul>
            )}
        </Panel>
    );
}

function ActivityRow({ entry }: { entry: RecentActivity }) {
    return (
        <li className="flex gap-3 text-sm">
            <span className="mt-1.5 size-2 shrink-0 rounded-full bg-primary" aria-hidden />
            <div className="min-w-0">
                {entry.url ? (
                    <Link href={entry.url} className="font-medium hover:underline">
                        {entry.description}
                    </Link>
                ) : (
                    <span className="font-medium">{entry.description}</span>
                )}
                <div className="text-xs text-muted-foreground">
                    {entry.client && (
                        <>
                            <Link href={`/clients/${entry.client.id}`} className="hover:underline">
                                {entry.client.name}
                            </Link>
                            {' · '}
                        </>
                    )}
                    {titleCase(entry.module)} · {formatDateTime(entry.created_at)}
                </div>
            </div>
        </li>
    );
}

function formatStat(stat: Stat): string {
    switch (stat.format) {
        case 'money':
            return formatMoney(stat.value);
        case 'hours':
            return `${Number(stat.value).toLocaleString('en-US', { maximumFractionDigits: 2 })} h`;
        default:
            return Number(stat.value).toLocaleString('en-US');
    }
}

function greeting(): string {
    const hour = new Date().getHours();

    if (hour < 12) return 'Good morning';
    if (hour < 17) return 'Good afternoon';

    return 'Good evening';
}
