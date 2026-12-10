import { Link, router, useForm } from '@inertiajs/react';
import { useState } from 'react';

import { Button, Field, Input, Panel } from '@/components/ui';
import SettingsLayout from '@/layouts/SettingsLayout';
import { formatDateTime } from '@/lib/format';

interface Calendar {
    id: number;
    name: string;
    host: string;
    owner: string;
    busy_count: number;
    synced_at: string | null;
    last_error: string | null;
}

interface Props {
    calendars: Calendar[];
    timezone: string;
}

function plural(count: number, word: string) {
    return `${count} ${word}${count === 1 ? '' : 's'}`;
}

function CalendarRow({ calendar }: { calendar: Calendar }) {
    const [editing, setEditing] = useState(false);
    const form = useForm({ name: calendar.name });
    const disconnect = () => {
        if (confirm(`Disconnect ${calendar.name}? Its busy times stop blocking bookings.`)) {
            router.delete(`/settings/calendars/${calendar.id}`, { preserveScroll: true });
        }
    };

    return (
        <div className="space-y-3 rounded-lg border p-4">
            <div className="flex flex-wrap items-start justify-between gap-3">
                <div className="min-w-0">
                    <div className="font-medium text-foreground">{calendar.name}</div>
                    <div className="text-xs text-muted-foreground">
                        {calendar.owner ? `${calendar.owner}'s` : 'Calendar'} on {calendar.host} ·{' '}
                        {plural(calendar.busy_count, 'busy time')}
                        {calendar.synced_at && <> · Read {formatDateTime(calendar.synced_at)}</>}
                    </div>
                </div>
                <div className="flex flex-wrap gap-2">
                    <Button size="sm" variant="outline" onClick={() => setEditing(!editing)}>
                        {editing ? 'Cancel' : 'Rename'}
                    </Button>
                    <Button size="sm" variant="ghost" onClick={disconnect}>
                        Disconnect
                    </Button>
                </div>
            </div>
            {calendar.last_error && (
                <p className="rounded-md bg-destructive/10 px-3 py-2 text-sm text-destructive">
                    The last read failed, so the busy times from the read before still count: {calendar.last_error}
                </p>
            )}
            {editing && (
                <form
                    className="flex flex-wrap items-end gap-3"
                    onSubmit={(event) => {
                        event.preventDefault();
                        form.put(`/settings/calendars/${calendar.id}`, {
                            preserveScroll: true,
                            onSuccess: () => setEditing(false),
                        });
                    }}
                >
                    <Field label="Name" error={form.errors.name}>
                        <Input value={form.data.name} onChange={(event) => form.setData('name', event.target.value)} />
                    </Field>
                    <Button type="submit" disabled={form.processing}>
                        Save
                    </Button>
                </form>
            )}
        </div>
    );
}

export default function BookingCalendars({ calendars, timezone }: Props) {
    const connect = useForm({ name: '', url: '' });

    return (
        <SettingsLayout
            title="Calendars"
            description="Your own calendars, whose busy times the booking page keeps free."
        >
            <div className="space-y-6">
                <Panel
                    title="Connected calendars"
                    description={`Tradehall reads each one every 15 minutes and keeps the booking page off its busy times, with your gap between bookings either side. Times are shown in ${timezone.replaceAll('_', ' ')}.`}
                    actions={
                        calendars.length > 0 && (
                            <Button
                                size="sm"
                                variant="outline"
                                onClick={() => router.post('/settings/calendars/syncs', {}, { preserveScroll: true })}
                            >
                                Read now
                            </Button>
                        )
                    }
                >
                    <div className="space-y-3">
                        {calendars.length === 0 && (
                            <p className="text-sm text-muted-foreground">No calendar is connected yet.</p>
                        )}
                        {calendars.map((calendar) => (
                            <CalendarRow key={calendar.id} calendar={calendar} />
                        ))}
                    </div>
                    <p className="mt-4 text-sm text-muted-foreground">
                        Whole days off, such as holidays, go under{' '}
                        <Link href="/settings/booking" className="text-primary hover:underline">
                            Settings › Booking
                        </Link>
                        .
                    </p>
                </Panel>
                <Panel title="Connect a calendar">
                    <div className="mb-4 space-y-2 rounded-md bg-muted px-3 py-3 text-sm text-muted-foreground">
                        <p>
                            <span className="text-foreground">Google Calendar:</span> on a computer, open Settings,
                            choose the calendar under Settings for my calendars, and copy{' '}
                            <span className="text-foreground">Secret address in iCal format</span>. Google Workspace
                            admins can turn this off; if it's missing, ask yours or use a calendar that has it.
                        </p>
                        <p>
                            <span className="text-foreground">Outlook or Microsoft 365:</span> in Outlook on the web,
                            open Settings › Calendar › Shared calendars, publish the calendar with{' '}
                            <span className="text-foreground">Can view when I'm busy</span>, and copy the ICS link. Some
                            work accounts don't allow publishing; ask your IT team if the option is missing.
                        </p>
                        <p>
                            <span className="text-foreground">Apple iCloud:</span> share the calendar as a public
                            calendar and copy its webcal:// link.
                        </p>
                        <p>
                            Events marked free, and cancelled events, don't block time. Anyone with a secret address can
                            read that calendar, so Tradehall encrypts it and never shows it again.
                        </p>
                    </div>
                    <form
                        className="grid gap-3 sm:grid-cols-[12rem_1fr_auto] sm:items-start"
                        onSubmit={(event) => {
                            event.preventDefault();
                            connect.post('/settings/calendars', {
                                preserveScroll: true,
                                onSuccess: () => connect.reset(),
                            });
                        }}
                    >
                        <Field label="Name (optional)" error={connect.errors.name} hint="Such as Personal or Work.">
                            <Input
                                value={connect.data.name}
                                onChange={(event) => connect.setData('name', event.target.value)}
                            />
                        </Field>
                        <Field label="Secret iCal address" error={connect.errors.url}>
                            <Input
                                type="password"
                                autoComplete="off"
                                placeholder="https://calendar.google.com/calendar/ical/…/basic.ics"
                                value={connect.data.url}
                                onChange={(event) => connect.setData('url', event.target.value)}
                            />
                        </Field>
                        <div className="sm:pt-6">
                            <Button type="submit" disabled={connect.processing}>
                                {connect.processing ? 'Reading…' : 'Connect'}
                            </Button>
                        </div>
                    </form>
                </Panel>
            </div>
        </SettingsLayout>
    );
}
