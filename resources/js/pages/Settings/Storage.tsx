import { router, useForm } from '@inertiajs/react';
import type { FormEvent } from 'react';

import { Choice, Code, Notice } from '@/components/SettingsParts';
import { Badge, Button, Checkbox, Field, Input, Panel } from '@/components/ui';
import SettingsLayout from '@/layouts/SettingsLayout';

type Location = 'local' | 'bucket';

interface Props {
    settings: {
        uploads: Location;
        bucket: {
            endpoint: string;
            region: string;
            bucket: string;
            access_key_id: string;
            path_style: boolean;
            prefix: string;
        };
        has_secret: boolean;
        uploads_from_env: boolean;
        bucket_from_env: boolean;
    };
    local_uploads: number;
}

const providers = [
    { name: 'Cloudflare R2', endpoint: 'https://<account-id>.r2.cloudflarestorage.com', region: 'auto' },
    { name: 'Backblaze B2', endpoint: 'https://s3.<region>.backblazeb2.com', region: 'us-west-004' },
    { name: 'MinIO or RustFS', endpoint: 'https://minio.example.com', region: 'us-east-1', path: true },
    { name: 'Amazon S3', endpoint: '', region: 'us-east-1' },
];

export default function Storage({ settings, local_uploads }: Props) {
    const form = useForm({
        uploads: settings.uploads,
        endpoint: settings.bucket.endpoint,
        region: settings.bucket.region,
        bucket: settings.bucket.bucket,
        access_key_id: settings.bucket.access_key_id,
        secret_access_key: '',
        path_style: settings.bucket.path_style,
        prefix: settings.bucket.prefix,
    });
    const { data, setData, errors, processing } = form;
    const locked = settings.bucket_from_env;
    const configured = settings.bucket.bucket !== '';

    function submit(event: FormEvent) {
        event.preventDefault();
        form.put('/settings/storage', { preserveScroll: true, onSuccess: () => setData('secret_access_key', '') });
    }

    function test() {
        form.post('/settings/storage/test', { preserveScroll: true });
    }

    return (
        <SettingsLayout
            title="File storage"
            description="Where Tradehall keeps uploaded files, such as ticket attachments, and backups you send to a bucket."
        >
            <form onSubmit={submit} className="space-y-6">
                <Panel
                    title="Bucket"
                    description="Any S3-compatible bucket: Amazon S3, Cloudflare R2, Backblaze B2, MinIO, RustFS, and others."
                    actions={configured && <Badge tone="good">Set up</Badge>}
                >
                    <div className="space-y-4">
                        {locked && (
                            <Notice>
                                The environment sets the bucket (<Code>TRADEHALL_S3_*</Code>), so it can't be changed
                                here.
                            </Notice>
                        )}
                        {errors.bucket && <Notice tone="error">{errors.bucket}</Notice>}

                        <div className="grid gap-4 sm:grid-cols-2">
                            <Field label="Bucket name">
                                <Input
                                    value={data.bucket}
                                    onChange={(e) => setData('bucket', e.target.value)}
                                    disabled={locked}
                                    autoComplete="off"
                                />
                            </Field>
                            <Field label="Region" error={errors.region} hint="Use auto for Cloudflare R2.">
                                <Input
                                    value={data.region}
                                    onChange={(e) => setData('region', e.target.value)}
                                    disabled={locked}
                                    placeholder="auto"
                                />
                            </Field>
                        </div>
                        <Field
                            label="Endpoint"
                            error={errors.endpoint}
                            hint="Leave empty for Amazon S3. Other providers give you an S3 API URL."
                        >
                            <Input
                                value={data.endpoint}
                                onChange={(e) => setData('endpoint', e.target.value)}
                                disabled={locked}
                                inputMode="url"
                                placeholder="https://<account-id>.r2.cloudflarestorage.com"
                            />
                        </Field>
                        <div className="grid gap-4 sm:grid-cols-2">
                            <Field label="Access key ID" error={errors.access_key_id}>
                                <Input
                                    value={data.access_key_id}
                                    onChange={(e) => setData('access_key_id', e.target.value)}
                                    disabled={locked}
                                    autoComplete="off"
                                />
                            </Field>
                            <Field
                                label="Secret access key"
                                error={errors.secret_access_key}
                                hint={settings.has_secret ? 'Saved. Leave empty to keep it.' : undefined}
                            >
                                <Input
                                    type="password"
                                    value={data.secret_access_key}
                                    onChange={(e) => setData('secret_access_key', e.target.value)}
                                    disabled={locked}
                                    autoComplete="new-password"
                                    placeholder={settings.has_secret ? '••••••••' : ''}
                                />
                            </Field>
                        </div>
                        <Field
                            label="Folder in the bucket"
                            error={errors.prefix}
                            hint="Optional. Tradehall keeps everything under this folder, so one bucket can serve several installs."
                        >
                            <Input
                                value={data.prefix}
                                onChange={(e) => setData('prefix', e.target.value)}
                                disabled={locked}
                                placeholder="tradehall"
                            />
                        </Field>
                        <label className="flex items-start gap-3 text-sm">
                            <Checkbox
                                checked={data.path_style}
                                onChange={(e) => setData('path_style', e.target.checked)}
                                disabled={locked}
                                className="mt-0.5"
                            />
                            <span>
                                <span className="font-medium text-foreground">Path-style URLs</span>
                                <span className="block text-muted-foreground">
                                    Turn on for MinIO and RustFS, which put the bucket in the path.
                                </span>
                            </span>
                        </label>

                        <details className="rounded-md border px-3 py-2 text-sm">
                            <summary className="cursor-pointer font-medium text-foreground">Example settings</summary>
                            <dl className="mt-2 grid gap-x-4 gap-y-1 text-xs sm:grid-cols-[9rem_1fr]">
                                {providers.map((p) => (
                                    <div key={p.name} className="contents">
                                        <dt className="font-medium text-muted-foreground">{p.name}</dt>
                                        <dd className="[overflow-wrap:anywhere] text-foreground">
                                            {p.endpoint ? <Code>{p.endpoint}</Code> : 'No endpoint'}, region{' '}
                                            <Code>{p.region}</Code>
                                            {p.path && ', path-style on'}
                                        </dd>
                                    </div>
                                ))}
                            </dl>
                        </details>

                        <div className="flex flex-wrap gap-2">
                            <Button
                                type="button"
                                variant="outline"
                                onClick={test}
                                disabled={processing || !data.bucket}
                            >
                                Test connection
                            </Button>
                        </div>
                    </div>
                </Panel>

                <Panel title="Uploads" description="Files people attach to tickets and other records.">
                    <div className="space-y-3">
                        {settings.uploads_from_env && (
                            <Notice>
                                The environment sets this (<Code>TRADEHALL_UPLOADS</Code>).
                            </Notice>
                        )}
                        <Choice
                            name="uploads"
                            checked={data.uploads === 'local'}
                            onChange={() => setData('uploads', 'local')}
                            disabled={settings.uploads_from_env}
                            title="Storage volume"
                            detail="Files stay on the server, in storage/app/files. Back up the volume along with the database."
                        />
                        <Choice
                            name="uploads"
                            checked={data.uploads === 'bucket'}
                            onChange={() => setData('uploads', 'bucket')}
                            disabled={settings.uploads_from_env || (!configured && !data.bucket)}
                            title="Bucket"
                            detail="New uploads go to the bucket. Files already in the storage volume keep opening from there."
                        />
                        {errors.uploads && <p className="text-sm text-destructive">{errors.uploads}</p>}

                        {settings.uploads === 'bucket' && local_uploads > 0 && (
                            <div className="flex flex-wrap items-center justify-between gap-3 rounded-md border bg-muted/50 px-3 py-2 text-sm">
                                <span>
                                    {local_uploads} {local_uploads === 1 ? 'file is' : 'files are'} still in the storage
                                    volume.
                                </span>
                                <Button
                                    type="button"
                                    variant="outline"
                                    onClick={() => router.post('/settings/storage/copy', {}, { preserveScroll: true })}
                                >
                                    Copy them to the bucket
                                </Button>
                            </div>
                        )}
                    </div>
                </Panel>

                <div className="flex justify-end">
                    <Button type="submit" disabled={processing}>
                        Save
                    </Button>
                </div>
            </form>
        </SettingsLayout>
    );
}
