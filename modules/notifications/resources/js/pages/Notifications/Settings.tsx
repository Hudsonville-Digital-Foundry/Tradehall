import { router, useForm, usePage } from '@inertiajs/react';
import { useEffect, useState } from 'react';

import { Badge, Button, Checkbox, Panel } from '@/components/ui';
import SettingsLayout from '@/layouts/SettingsLayout';

interface Kind {
    key: string;
    label: string;
    on: boolean;
}

interface Device {
    id: number;
    name: string;
    endpoint_hash: string;
    last_sent_at: string | null;
    last_error: string | null;
    created_at: string;
}

interface Props {
    kinds: Kind[];
    assigned_only: boolean;
    devices: Device[];
    public_key: string;
}

// What this browser can do about notifications.
type Support = 'checking' | 'ready' | 'needs-home-screen' | 'unsupported' | 'blocked';

function isAppleMobile() {
    return (
        /iPhone|iPad|iPod/.test(navigator.userAgent) ||
        (navigator.userAgent.includes('Macintosh') && navigator.maxTouchPoints > 1)
    );
}

function isStandalone() {
    return (
        window.matchMedia('(display-mode: standalone)').matches ||
        (navigator as { standalone?: boolean }).standalone === true
    );
}

function supportOf(): Support {
    const capable = 'serviceWorker' in navigator && 'PushManager' in window && 'Notification' in window;
    if (!capable) {
        return isAppleMobile() && !isStandalone() ? 'needs-home-screen' : 'unsupported';
    }
    if (Notification.permission === 'denied') {
        return 'blocked';
    }

    return 'ready';
}

function deviceName() {
    const ua = navigator.userAgent;
    const platform = /iPhone/.test(ua)
        ? 'iPhone'
        : /iPad/.test(ua) || (ua.includes('Macintosh') && navigator.maxTouchPoints > 1)
          ? 'iPad'
          : /Android/.test(ua)
            ? 'Android'
            : /Macintosh/.test(ua)
              ? 'Mac'
              : /Windows/.test(ua)
                ? 'Windows'
                : 'Computer';
    const browser = /Edg\//.test(ua)
        ? 'Edge'
        : /Firefox\//.test(ua)
          ? 'Firefox'
          : /Chrome\//.test(ua)
            ? 'Chrome'
            : 'Safari';

    return isStandalone() ? `${platform} (Home Screen app)` : `${platform}, ${browser}`;
}

function keyBytes(base64url: string) {
    const padded = (base64url + '='.repeat((4 - (base64url.length % 4)) % 4)).replace(/-/g, '+').replace(/_/g, '/');
    const raw = atob(padded);

    return Uint8Array.from(raw, (c) => c.charCodeAt(0));
}

async function hashOf(endpoint: string) {
    const digest = await crypto.subtle.digest('SHA-256', new TextEncoder().encode(endpoint));

    return Array.from(new Uint8Array(digest), (b) => b.toString(16).padStart(2, '0')).join('');
}

async function currentSubscription() {
    const registration = await navigator.serviceWorker.getRegistration('/');

    return registration ? registration.pushManager.getSubscription() : null;
}

function sendSubscription(subscription: PushSubscription, onFinish?: () => void) {
    router.post(
        '/settings/notifications/devices',
        { ...(subscription.toJSON() as Record<string, unknown>), name: deviceName() },
        { preserveScroll: true, onFinish },
    );
}

function when(value: string | null) {
    return value ? new Date(value).toLocaleString() : 'Not yet';
}

export default function NotificationSettings({ kinds, assigned_only, devices, public_key }: Props) {
    const errors = usePage().props.errors as Record<string, string>;
    const [support, setSupport] = useState<Support>('checking');
    const [thisDevice, setThisDevice] = useState<string | null>(null);
    const [working, setWorking] = useState(false);
    const [problem, setProblem] = useState<string | null>(null);
    const form = useForm({
        kinds: Object.fromEntries(kinds.map((kind) => [kind.key, kind.on])) as Record<string, boolean>,
        assigned_only,
    });

    useEffect(() => {
        const found = supportOf();
        setSupport(found);
        if (found !== 'ready') {
            return;
        }
        currentSubscription()
            .then(async (subscription) => {
                if (!subscription) {
                    return;
                }
                const hash = await hashOf(subscription.endpoint);
                setThisDevice(hash);
                // The browser still has a subscription Tradehall lost, such as after a restore: send it again.
                if (Notification.permission === 'granted' && !devices.some((device) => device.endpoint_hash === hash)) {
                    sendSubscription(subscription);
                }
            })
            .catch(() => {});
    }, [devices]);

    const onHere = thisDevice !== null && devices.some((device) => device.endpoint_hash === thisDevice);

    async function turnOn() {
        setProblem(null);
        setWorking(true);
        try {
            const permission = await Notification.requestPermission();
            if (permission !== 'granted') {
                setSupport(permission === 'denied' ? 'blocked' : 'ready');
                setWorking(false);
                return;
            }
            await navigator.serviceWorker.register('/sw.js', { scope: '/' });
            const registration = await navigator.serviceWorker.ready;
            const subscription =
                (await registration.pushManager.getSubscription()) ??
                (await registration.pushManager.subscribe({
                    userVisibleOnly: true,
                    applicationServerKey: keyBytes(public_key),
                }));
            setThisDevice(await hashOf(subscription.endpoint));
            sendSubscription(subscription, () => setWorking(false));
        } catch (error) {
            setProblem(error instanceof Error ? error.message : 'This browser refused to turn notifications on.');
            setWorking(false);
        }
    }

    async function turnOffHere(device: Device) {
        const subscription = await currentSubscription().catch(() => null);
        if (subscription && (await hashOf(subscription.endpoint)) === device.endpoint_hash) {
            await subscription.unsubscribe().catch(() => false);
            setThisDevice(null);
        }
        router.delete(`/settings/notifications/devices/${device.id}`, { preserveScroll: true });
    }

    return (
        <SettingsLayout
            title="Notifications"
            description="Get notified on your phone or computer when a client needs you."
        >
            <div className="space-y-6">
                <Panel
                    title="This device"
                    actions={
                        onHere ? (
                            <Badge>On</Badge>
                        ) : support === 'ready' ? (
                            <Button size="sm" onClick={turnOn} disabled={working}>
                                Turn on notifications
                            </Button>
                        ) : null
                    }
                >
                    {support === 'checking' && <p className="text-sm text-muted-foreground">Checking this browser…</p>}
                    {support === 'ready' && !onHere && (
                        <p className="text-sm text-muted-foreground">
                            Your browser will ask to allow notifications. On an iPhone or iPad, this works in Tradehall
                            opened from your Home Screen.
                        </p>
                    )}
                    {support === 'ready' && onHere && (
                        <p className="text-sm text-muted-foreground">
                            This device gets the notifications you turn on below. On an iPhone, you can change how they
                            show (sounds, lock screen, Focus) in the iPhone's Settings, under Notifications.
                        </p>
                    )}
                    {support === 'needs-home-screen' && (
                        <ol className="list-decimal space-y-1 pl-5 text-sm text-muted-foreground">
                            <li>Tap the Share button in Safari, then Add to Home Screen.</li>
                            <li>Open Tradehall from the new icon on your Home Screen.</li>
                            <li>Come back to Settings, Notifications, and tap Turn on notifications.</li>
                        </ol>
                    )}
                    {support === 'needs-home-screen' && (
                        <p className="mt-3 text-sm text-muted-foreground">
                            Already added it before? Remove the old icon and add it again, so your iPhone opens it as an
                            app.
                        </p>
                    )}
                    {support === 'unsupported' && (
                        <p className="text-sm text-muted-foreground">
                            This browser can't get notifications from websites.
                        </p>
                    )}
                    {support === 'blocked' && (
                        <p className="text-sm text-muted-foreground">
                            Notifications are blocked for Tradehall in this browser. Allow them in the browser's site
                            settings (on an iPhone: Settings, Notifications, then Tradehall), then come back here.
                        </p>
                    )}
                    {(problem || errors.endpoint) && (
                        <p className="mt-2 text-sm text-destructive">{problem ?? errors.endpoint}</p>
                    )}
                </Panel>

                <Panel
                    title="Your devices"
                    description="Every phone, tablet, and browser you turned notifications on in."
                    actions={
                        devices.length > 0 ? (
                            <Button
                                size="sm"
                                variant="outline"
                                onClick={() =>
                                    router.post('/settings/notifications/tests', {}, { preserveScroll: true })
                                }
                            >
                                Send a test
                            </Button>
                        ) : null
                    }
                >
                    {devices.length === 0 ? (
                        <p className="text-sm text-muted-foreground">None yet.</p>
                    ) : (
                        <ul className="divide-y">
                            {devices.map((device) => (
                                <li
                                    key={device.id}
                                    className="flex flex-wrap items-center justify-between gap-3 py-2.5 first:pt-0 last:pb-0"
                                >
                                    <div className="min-w-0">
                                        <p className="text-sm font-medium text-foreground">
                                            {device.name}
                                            {device.endpoint_hash === thisDevice && (
                                                <span className="ml-2 text-xs font-normal text-muted-foreground">
                                                    this device
                                                </span>
                                            )}
                                        </p>
                                        <p className="text-xs text-muted-foreground">
                                            Last notified: {when(device.last_sent_at)}
                                            {device.last_error && (
                                                <span className="text-destructive"> · {device.last_error}</span>
                                            )}
                                        </p>
                                    </div>
                                    <Button size="sm" variant="ghost" onClick={() => turnOffHere(device)}>
                                        Remove
                                    </Button>
                                </li>
                            ))}
                        </ul>
                    )}
                    {errors.test && <p className="mt-2 text-sm whitespace-pre-line text-destructive">{errors.test}</p>}
                </Panel>

                <Panel title="What to notify me about">
                    <form
                        className="space-y-4"
                        onSubmit={(event) => {
                            event.preventDefault();
                            form.put('/settings/notifications', { preserveScroll: true });
                        }}
                    >
                        <div className="grid gap-3 sm:grid-cols-2">
                            {kinds.map((kind) => (
                                <label key={kind.key} className="flex items-start gap-3 text-sm">
                                    <Checkbox
                                        className="mt-0.5"
                                        checked={form.data.kinds[kind.key] ?? false}
                                        onChange={(event) =>
                                            form.setData('kinds', {
                                                ...form.data.kinds,
                                                [kind.key]: event.target.checked,
                                            })
                                        }
                                    />
                                    <span className="text-foreground">{kind.label}</span>
                                </label>
                            ))}
                        </div>
                        <label className="flex items-start gap-3 border-t pt-4">
                            <Checkbox
                                className="mt-0.5"
                                checked={form.data.assigned_only}
                                onChange={(event) => form.setData('assigned_only', event.target.checked)}
                            />
                            <span className="text-sm">
                                <span className="block font-medium text-foreground">Only clients assigned to me</span>
                                <span className="text-muted-foreground">
                                    Leave out notifications about clients you aren't assigned to on their client page.
                                </span>
                            </span>
                        </label>
                        {form.errors.kinds && <p className="text-sm text-destructive">{form.errors.kinds}</p>}
                        <Button type="submit" disabled={form.processing}>
                            Save
                        </Button>
                    </form>
                </Panel>
            </div>
        </SettingsLayout>
    );
}
