import { Form } from '@inertiajs/react';
import { useState } from 'react';

import { Button, Field, Panel, inputClass } from '@/components/ui';
import SettingsLayout from '@/layouts/SettingsLayout';
import type { ReplyChannel } from '@/types';

interface ProfileProps {
    name: string;
    email: string;
    /** Set for client logins, which choose how they hear back on tickets. */
    contact: { phone: string; reply_channel: ReplyChannel } | null;
    /** Set for staff: whether they have a passcode for taking support calls. */
    has_call_passcode: boolean | null;
}

export default function Profile({ profile }: { profile: ProfileProps }) {
    const [email, setEmail] = useState(profile.email);
    const emailChanged = email.trim().toLowerCase() !== profile.email;

    return (
        <SettingsLayout title="Profile" description="How you appear to your team and clients, and how you log in.">
            <Panel>
                <Form action="/settings/profile" method="put" className="max-w-lg space-y-4">
                    {({ errors, processing }) => (
                        <>
                            <Field label="Name" error={errors.name}>
                                <input
                                    name="name"
                                    defaultValue={profile.name}
                                    autoComplete="name"
                                    className={inputClass}
                                />
                            </Field>
                            <Field label="Email" error={errors.email}>
                                <input
                                    name="email"
                                    type="email"
                                    value={email}
                                    onChange={(event) => setEmail(event.target.value)}
                                    autoComplete="username"
                                    className={inputClass}
                                />
                            </Field>
                            {emailChanged && (
                                <Field label="Current password" error={errors.current_password}>
                                    <input
                                        name="current_password"
                                        type="password"
                                        autoComplete="current-password"
                                        className={inputClass}
                                    />
                                    <span className="mt-1 block text-xs text-muted-foreground">
                                        You log in with your email, so changing it needs your password.
                                    </span>
                                </Field>
                            )}
                            {profile.contact && (
                                <>
                                    <Field label="Mobile number" error={errors.phone}>
                                        <input
                                            name="phone"
                                            type="tel"
                                            defaultValue={profile.contact.phone}
                                            autoComplete="tel"
                                            className={inputClass}
                                        />
                                    </Field>
                                    <Field label="Hear back on support tickets by" error={errors.reply_channel}>
                                        <select
                                            name="reply_channel"
                                            defaultValue={profile.contact.reply_channel}
                                            className={inputClass}
                                        >
                                            <option value="email">Email</option>
                                            <option value="text">Text message</option>
                                        </select>
                                        <span className="mt-1 block text-xs text-muted-foreground">
                                            For tickets you open here. If you text or email us, we answer the same way,
                                            and you can switch on any ticket.
                                        </span>
                                    </Field>
                                </>
                            )}
                            {profile.has_call_passcode !== null && (
                                <Field label="Phone passcode" error={errors.call_passcode}>
                                    <input
                                        name="call_passcode"
                                        type="password"
                                        inputMode="numeric"
                                        autoComplete="off"
                                        maxLength={8}
                                        placeholder={
                                            profile.has_call_passcode ? 'Leave blank to keep yours' : '4 to 8 digits'
                                        }
                                        className={inputClass}
                                    />
                                    <span className="mt-1 block text-xs text-muted-foreground">
                                        You enter this on the phone, then #, to take a forwarded support call or start a
                                        call back.
                                    </span>
                                    {profile.has_call_passcode && (
                                        <label className="mt-2 flex items-center gap-2 text-sm">
                                            <input
                                                type="checkbox"
                                                name="remove_call_passcode"
                                                value="true"
                                                className="size-4"
                                            />
                                            Remove my passcode
                                        </label>
                                    )}
                                </Field>
                            )}
                            <Button type="submit" disabled={processing}>
                                Save profile
                            </Button>
                        </>
                    )}
                </Form>
            </Panel>
        </SettingsLayout>
    );
}
