import { Form } from '@inertiajs/react';
import { Paperclip } from 'lucide-react';

import Markdown from '@/components/Markdown';
import { Button, Field, inputClass } from '@/components/ui';
import { formatDateTime } from '@/lib/format';

import type { Comment, ProjectFile } from './types';

/**
 * A project's discussion: messages from staff and the client, with their files. filesUrl is where
 * files download from, ending in a slash. Staff can post internal notes the client never sees.
 */
export default function Discussion({
    comments,
    action,
    filesUrl,
    staff,
}: {
    comments: Comment[];
    /** Where new messages post. Leave it out for people who can only read. */
    action?: string;
    filesUrl: string;
    staff: boolean;
}) {
    return (
        <div className="space-y-4">
            {comments.length === 0 && (
                <p className="text-sm text-muted-foreground">
                    {staff
                        ? 'No messages yet. Anything you post here without "Staff only" shows in the client portal.'
                        : 'No messages yet. Ask a question, add details, or share files with the team here.'}
                </p>
            )}
            <ol className="space-y-3">
                {comments.map((comment) => (
                    <li
                        key={comment.id}
                        className={`rounded-lg border p-3 ${comment.internal ? 'border-warning/30 bg-warning/10' : comment.user.client_id ? 'border-border bg-card' : 'border-info/20 bg-info/10'}`}
                    >
                        <div className="mb-1 flex flex-wrap items-baseline justify-between gap-2 text-sm">
                            <span className="font-medium">
                                {comment.user.name}
                                {comment.internal && (
                                    <span className="ml-2 text-xs font-normal text-primary">Staff only</span>
                                )}
                            </span>
                            <span className="text-xs text-muted-foreground">{formatDateTime(comment.created_at)}</span>
                        </div>
                        {comment.body_html ? (
                            <Markdown html={comment.body_html} />
                        ) : (
                            comment.body && (
                                <p className="text-sm whitespace-pre-line text-foreground">{comment.body}</p>
                            )
                        )}
                        {comment.files && comment.files.length > 0 && (
                            <ul className="mt-2 flex flex-wrap gap-2">
                                {comment.files.map((file) => (
                                    <li key={file.id}>
                                        <FileLink file={file} href={`${filesUrl}${file.id}`} />
                                    </li>
                                ))}
                            </ul>
                        )}
                    </li>
                ))}
            </ol>
            {action && (
                <Form
                    action={action}
                    method="post"
                    resetOnSuccess
                    options={{ preserveScroll: true }}
                    className="space-y-3"
                >
                    {({ errors, processing }) => {
                        const fileError = Object.entries(errors).find(([key]) => key.startsWith('files'))?.[1];

                        return (
                            <>
                                <Field label="Message" error={errors.body}>
                                    <textarea name="body" rows={3} className={inputClass} />
                                </Field>
                                <Field label="Files" error={fileError} hint="Up to 10 files, 25 MB each.">
                                    <input type="file" name="files[]" multiple className={inputClass} />
                                </Field>
                                <div className="flex flex-wrap items-center gap-4">
                                    <Button type="submit" disabled={processing}>
                                        Post
                                    </Button>
                                    {staff && (
                                        <label className="flex items-center gap-2 text-sm text-foreground">
                                            <input type="checkbox" name="internal" value="true" /> Staff only
                                        </label>
                                    )}
                                </div>
                            </>
                        );
                    }}
                </Form>
            )}
        </div>
    );
}

export function FileLink({ file, href }: { file: ProjectFile; href: string }) {
    return (
        <a
            href={href}
            className="flex max-w-full items-center gap-2 rounded-md border bg-background px-2.5 py-1.5 text-sm text-foreground hover:bg-muted"
        >
            <Paperclip className="size-4 shrink-0 text-muted-foreground" aria-hidden />
            <span className="min-w-0 truncate">{file.name}</span>
            <span className="shrink-0 text-xs text-muted-foreground">{formatSize(file.size)}</span>
        </a>
    );
}

/** Every file shared in the discussion, newest first. */
export function filesOf(comments: Comment[]): ProjectFile[] {
    return comments.flatMap((comment) => comment.files ?? []).reverse();
}

export function formatSize(bytes: number): string {
    if (bytes < 1024) {
        return `${bytes} B`;
    }
    if (bytes < 1024 * 1024) {
        return `${Math.round(bytes / 1024)} KB`;
    }

    return `${(bytes / 1024 / 1024).toFixed(1)} MB`;
}
