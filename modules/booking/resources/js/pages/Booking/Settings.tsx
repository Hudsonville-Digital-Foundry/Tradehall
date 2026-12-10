import { useForm } from '@inertiajs/react';
import { useState } from 'react';

import { Button, Checkbox, Field, Input, Panel, Select, Textarea } from '@/components/ui';
import SettingsLayout from '@/layouts/SettingsLayout';

import { duration, type Service } from './shared';

interface Window {
    start: string;
    end: string;
}

interface Props {
    options: {
        enabled: boolean;
        timezone: string;
        hours: Window[];
        buffer_minutes: number;
        notice_hours: number;
        window_days: number;
        notify_email: string;
        blocked_dates: BlockedDate[] | null;
    };
    services: Service[];
    public_url: string;
    feed_url: string;
    timezones: string[];
}

interface BlockedDate {
    date: string;
    label: string;
}

const weekdays = ['Sunday', 'Monday', 'Tuesday', 'Wednesday', 'Thursday', 'Friday', 'Saturday'];

function iso(year: number, month: number, day: number) {
    return `${year}-${String(month).padStart(2, '0')}-${String(day).padStart(2, '0')}`;
}

// nthWeekday finds, for example, the fourth Thursday of November (n = 4) or the last Monday of May (n = -1).
function nthWeekday(year: number, month: number, weekday: number, n: number) {
    if (n > 0) {
        const first = new Date(year, month - 1, 1).getDay();
        return 1 + ((weekday - first + 7) % 7) + (n - 1) * 7;
    }
    const lastDay = new Date(year, month, 0).getDate();
    const last = new Date(year, month - 1, lastDay).getDay();
    return lastDay - ((last - weekday + 7) % 7);
}

// usHolidays lists common US business holidays in the next twelve months.
function usHolidays(today: Date): BlockedDate[] {
    const from = iso(today.getFullYear(), today.getMonth() + 1, today.getDate());
    const until = iso(today.getFullYear() + 1, today.getMonth() + 1, today.getDate());
    const list: BlockedDate[] = [];
    for (const year of [today.getFullYear(), today.getFullYear() + 1]) {
        const thanksgiving = nthWeekday(year, 11, 4, 4);
        list.push(
            { date: iso(year, 1, 1), label: "New Year's Day" },
            { date: iso(year, 5, nthWeekday(year, 5, 1, -1)), label: 'Memorial Day' },
            { date: iso(year, 7, 4), label: 'Independence Day' },
            { date: iso(year, 9, nthWeekday(year, 9, 1, 1)), label: 'Labor Day' },
            { date: iso(year, 11, thanksgiving), label: 'Thanksgiving' },
            { date: iso(year, 11, thanksgiving + 1), label: 'Day after Thanksgiving' },
            { date: iso(year, 12, 24), label: 'Christmas Eve' },
            { date: iso(year, 12, 25), label: 'Christmas' },
            { date: iso(year, 12, 31), label: "New Year's Eve" },
        );
    }
    return list.filter((holiday) => holiday.date >= from && holiday.date < until);
}

function BlockedDates({
    value,
    error,
    onChange,
}: {
    value: BlockedDate[];
    error?: string;
    onChange: (dates: BlockedDate[]) => void;
}) {
    const [draft, setDraft] = useState<BlockedDate>({ date: '', label: '' });
    const today = iso(new Date().getFullYear(), new Date().getMonth() + 1, new Date().getDate());
    const add = (dates: BlockedDate[]) => {
        const merged = [...value.filter((d) => !dates.some((n) => n.date === d.date)), ...dates];
        onChange(merged.sort((a, b) => a.date.localeCompare(b.date)));
    };
    const shown = value.filter((d) => d.date >= today);
    const past = value.length - shown.length;

    return (
        <div className="space-y-3">
            {shown.length === 0 && <p className="text-sm text-muted-foreground">No days are blocked.</p>}
            {shown.length > 0 && (
                <ul className="divide-y rounded-lg border">
                    {shown.map((blocked) => (
                        <li key={blocked.date} className="flex items-center justify-between gap-3 px-3 py-2 text-sm">
                            <span>
                                <span className="text-foreground">
                                    {new Date(`${blocked.date}T12:00:00`).toLocaleDateString(undefined, {
                                        weekday: 'short',
                                        month: 'short',
                                        day: 'numeric',
                                        year: 'numeric',
                                    })}
                                </span>
                                {blocked.label && <span className="ml-2 text-muted-foreground">{blocked.label}</span>}
                            </span>
                            <Button
                                type="button"
                                size="sm"
                                variant="ghost"
                                onClick={() => onChange(value.filter((d) => d.date !== blocked.date))}
                            >
                                Remove
                            </Button>
                        </li>
                    ))}
                </ul>
            )}
            {past > 0 && (
                <p className="text-xs text-muted-foreground">
                    {past} past {past === 1 ? 'date is' : 'dates are'} kept but hidden.{' '}
                    <button
                        type="button"
                        className="text-primary hover:underline"
                        onClick={() => onChange(value.filter((d) => d.date >= today))}
                    >
                        Clear them
                    </button>
                </p>
            )}
            <div className="flex flex-wrap items-end gap-3">
                <Field label="Day">
                    <Input
                        type="date"
                        className="w-44"
                        value={draft.date}
                        onChange={(event) => setDraft({ ...draft, date: event.target.value })}
                    />
                </Field>
                <Field label="Note (optional)">
                    <Input
                        className="w-56"
                        placeholder="Vacation"
                        value={draft.label}
                        onChange={(event) => setDraft({ ...draft, label: event.target.value })}
                    />
                </Field>
                <Button
                    type="button"
                    variant="outline"
                    disabled={draft.date === ''}
                    onClick={() => {
                        add([draft]);
                        setDraft({ date: '', label: '' });
                    }}
                >
                    Block day
                </Button>
                <Button type="button" variant="ghost" onClick={() => add(usHolidays(new Date()))}>
                    Add US holidays
                </Button>
            </div>
            {error && <p className="text-sm text-destructive">{error}</p>}
        </div>
    );
}

function ServiceForm({ service, onDone }: { service?: Service; onDone: () => void }) {
    const form = useForm({
        name: service?.name ?? '',
        description: service?.description ?? '',
        minutes: service?.minutes ?? 60,
        active: service?.active ?? true,
    });
    const submit = (event: React.FormEvent) => {
        event.preventDefault();
        const done = { preserveScroll: true, onSuccess: onDone };
        if (service) {
            form.put(`/settings/booking/services/${service.id}`, done);
        } else {
            form.post('/settings/booking/services', done);
        }
    };

    return (
        <form className="space-y-3 rounded-lg border p-4" onSubmit={submit}>
            <div className="grid gap-3 sm:grid-cols-[1fr_10rem]">
                <Field label="Name" error={form.errors.name}>
                    <Input value={form.data.name} onChange={(event) => form.setData('name', event.target.value)} />
                </Field>
                <Field label="Minutes" error={form.errors.minutes}>
                    <Input
                        type="number"
                        min={15}
                        max={600}
                        step={15}
                        value={form.data.minutes}
                        onChange={(event) => form.setData('minutes', Number(event.target.value))}
                    />
                </Field>
            </div>
            <Field label="Description" error={form.errors.description} hint="Shown on the booking page.">
                <Textarea
                    rows={2}
                    value={form.data.description}
                    onChange={(event) => form.setData('description', event.target.value)}
                />
            </Field>
            <label className="flex items-center gap-2 text-sm text-foreground">
                <Checkbox
                    checked={form.data.active}
                    onChange={(event) => form.setData('active', event.target.checked)}
                />
                People can book it
            </label>
            <div className="flex gap-2">
                <Button type="submit" size="sm" disabled={form.processing}>
                    {service ? 'Save' : 'Add service'}
                </Button>
                <Button type="button" size="sm" variant="ghost" onClick={onDone}>
                    Cancel
                </Button>
            </div>
        </form>
    );
}

export default function BookingSettings({ options, services, public_url, feed_url, timezones }: Props) {
    const [editing, setEditing] = useState<number | 'new' | null>(null);
    const form = useForm({ ...options, blocked_dates: options.blocked_dates ?? [], new_feed_token: false });
    const setHours = (day: number, window: Window) =>
        form.setData(
            'hours',
            form.data.hours.map((w, i) => (i === day ? window : w)),
        );

    return (
        <SettingsLayout
            title="Booking"
            description="The public page where people book a Tech Checkup or other time with you."
        >
            <div className="space-y-6">
                <form
                    className="space-y-6"
                    onSubmit={(event) => {
                        event.preventDefault();
                        form.put('/settings/booking', {
                            preserveScroll: true,
                            onSuccess: () => form.setData('new_feed_token', false),
                        });
                    }}
                >
                    <Panel title="Booking page">
                        <div className="space-y-4">
                            <label className="flex items-start gap-2 text-sm text-foreground">
                                <Checkbox
                                    className="mt-0.5"
                                    checked={form.data.enabled}
                                    onChange={(event) => form.setData('enabled', event.target.checked)}
                                />
                                <span>
                                    Let people book from{' '}
                                    <a
                                        href={public_url}
                                        target="_blank"
                                        rel="noreferrer"
                                        className="text-primary hover:underline"
                                    >
                                        {public_url}
                                    </a>
                                </span>
                            </label>
                            <Field
                                label="Time zone"
                                error={form.errors.timezone}
                                hint="Your hours, and the times people see, are in this zone."
                            >
                                <Select
                                    value={form.data.timezone}
                                    onChange={(event) => form.setData('timezone', event.target.value)}
                                >
                                    {timezones.map((zone) => (
                                        <option key={zone} value={zone}>
                                            {zone.replaceAll('_', ' ')}
                                        </option>
                                    ))}
                                </Select>
                            </Field>
                            <Field
                                label="Copy each booking to"
                                error={form.errors.notify_email}
                                hint="Leave empty to skip the copy."
                            >
                                <Input
                                    type="email"
                                    value={form.data.notify_email}
                                    onChange={(event) => form.setData('notify_email', event.target.value)}
                                />
                            </Field>
                        </div>
                    </Panel>
                    <Panel title="Hours" description="When bookings can start and end, each day of the week.">
                        <div className="space-y-2">
                            {weekdays.map((name, day) => {
                                const window = form.data.hours[day];
                                const open = window.start !== '';

                                return (
                                    <div key={name} className="flex flex-wrap items-center gap-3">
                                        <label className="flex w-32 items-center gap-2 text-sm text-foreground">
                                            <Checkbox
                                                checked={open}
                                                onChange={(event) =>
                                                    setHours(
                                                        day,
                                                        event.target.checked
                                                            ? { start: '09:00', end: '17:00' }
                                                            : { start: '', end: '' },
                                                    )
                                                }
                                            />
                                            {name}
                                        </label>
                                        {open ? (
                                            <div className="flex items-center gap-2">
                                                <Input
                                                    type="time"
                                                    aria-label={`${name} start`}
                                                    className="w-32"
                                                    value={window.start}
                                                    onChange={(event) =>
                                                        setHours(day, { ...window, start: event.target.value })
                                                    }
                                                />
                                                <span className="text-sm text-muted-foreground">to</span>
                                                <Input
                                                    type="time"
                                                    aria-label={`${name} end`}
                                                    className="w-32"
                                                    value={window.end}
                                                    onChange={(event) =>
                                                        setHours(day, { ...window, end: event.target.value })
                                                    }
                                                />
                                            </div>
                                        ) : (
                                            <span className="text-sm text-muted-foreground">Closed</span>
                                        )}
                                    </div>
                                );
                            })}
                            {form.errors.hours && <p className="text-sm text-destructive">{form.errors.hours}</p>}
                        </div>
                        <div className="mt-6 grid gap-4 sm:grid-cols-3">
                            <Field
                                label="Gap between bookings"
                                error={form.errors.buffer_minutes}
                                hint="Minutes, for travel."
                            >
                                <Input
                                    type="number"
                                    min={0}
                                    max={240}
                                    value={form.data.buffer_minutes}
                                    onChange={(event) => form.setData('buffer_minutes', Number(event.target.value))}
                                />
                            </Field>
                            <Field
                                label="Notice needed"
                                error={form.errors.notice_hours}
                                hint="Hours before a booking."
                            >
                                <Input
                                    type="number"
                                    min={0}
                                    max={720}
                                    value={form.data.notice_hours}
                                    onChange={(event) => form.setData('notice_hours', Number(event.target.value))}
                                />
                            </Field>
                            <Field label="Book ahead up to" error={form.errors.window_days} hint="Days.">
                                <Input
                                    type="number"
                                    min={1}
                                    max={180}
                                    value={form.data.window_days}
                                    onChange={(event) => form.setData('window_days', Number(event.target.value))}
                                />
                            </Field>
                        </div>
                    </Panel>
                    <Panel
                        title="Blocked dates"
                        description="Whole days nobody can book, such as holidays and vacation. Save to apply. Busy times from your own calendars are under Settings › Calendars."
                    >
                        <BlockedDates
                            value={form.data.blocked_dates}
                            error={form.errors.blocked_dates}
                            onChange={(dates) => form.setData('blocked_dates', dates)}
                        />
                    </Panel>
                    <Panel
                        title="Calendar feed"
                        description="Subscribe to this address in Google Calendar (Other calendars, From URL) or Apple Calendar to see bookings there."
                    >
                        <Input readOnly value={feed_url} onFocus={(event) => event.target.select()} />
                        <label className="mt-3 flex items-center gap-2 text-sm text-foreground">
                            <Checkbox
                                checked={form.data.new_feed_token}
                                onChange={(event) => form.setData('new_feed_token', event.target.checked)}
                            />
                            Make a new address when I save (the old one stops working)
                        </label>
                    </Panel>
                    <Button type="submit" disabled={form.processing}>
                        Save
                    </Button>
                </form>
                <Panel
                    title="Services"
                    description="What people can book. Each one has its own page."
                    actions={
                        editing !== 'new' && (
                            <Button size="sm" variant="outline" onClick={() => setEditing('new')}>
                                Add a service
                            </Button>
                        )
                    }
                >
                    <div className="space-y-3">
                        {editing === 'new' && <ServiceForm onDone={() => setEditing(null)} />}
                        {services.map((service) =>
                            editing === service.id ? (
                                <ServiceForm key={service.id} service={service} onDone={() => setEditing(null)} />
                            ) : (
                                <div
                                    key={service.id}
                                    className="flex flex-wrap items-start justify-between gap-3 rounded-lg border p-4"
                                >
                                    <div className="min-w-0">
                                        <div className="font-medium text-foreground">
                                            {service.name}
                                            <span className="ml-2 text-sm font-normal text-muted-foreground">
                                                {duration(service.minutes)}
                                                {!service.active && ' · Hidden'}
                                            </span>
                                        </div>
                                        <a
                                            href={`${public_url}/${service.slug}`}
                                            target="_blank"
                                            rel="noreferrer"
                                            className="text-xs text-primary hover:underline"
                                        >
                                            {public_url}/{service.slug}
                                        </a>
                                        {service.description && (
                                            <p className="mt-1 text-sm text-muted-foreground">{service.description}</p>
                                        )}
                                    </div>
                                    <Button size="sm" variant="outline" onClick={() => setEditing(service.id)}>
                                        Edit
                                    </Button>
                                </div>
                            ),
                        )}
                    </div>
                </Panel>
            </div>
        </SettingsLayout>
    );
}
