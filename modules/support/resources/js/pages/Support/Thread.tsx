import Markdown from '@/components/Markdown';
import { Field, inputClass } from '@/components/ui';
import { formatDateTime } from '@/lib/format';

import type { Attachment, Reply } from './types';

/** The conversation. attachmentsUrl is where a reply's files download from, ending in a slash. */
export default function Thread({ replies, attachmentsUrl }: { replies: Reply[]; attachmentsUrl: string }) {
    return (
        <ol className="space-y-4">
            {replies.map((reply) => (
                <li
                    key={reply.id}
                    className={`rounded-lg border p-4 ${reply.internal ? 'border-warning/30 bg-warning/10' : reply.user.client_id ? 'border-border bg-card' : 'border-info/20 bg-info/10'}`}
                >
                    <div className="mb-2 flex items-baseline justify-between text-sm">
                        <span className="font-medium">
                            {reply.user.name}
                            {reply.internal && (
                                <span className="ml-2 text-xs font-normal text-primary">Internal note</span>
                            )}
                        </span>
                        <span className="text-xs text-muted-foreground">{formatDateTime(reply.created_at)}</span>
                    </div>
                    {reply.body_html ? (
                        <Markdown html={reply.body_html} />
                    ) : (
                        <p className="text-sm whitespace-pre-line text-foreground">{reply.body}</p>
                    )}
                    {reply.attachments && reply.attachments.length > 0 && (
                        <ul className="mt-3 flex flex-wrap gap-2">
                            {reply.attachments.map((file) => (
                                <li key={file.id}>
                                    <AttachmentLink file={file} href={`${attachmentsUrl}${file.id}`} />
                                </li>
                            ))}
                        </ul>
                    )}
                </li>
            ))}
        </ol>
    );
}

function AttachmentLink({ file, href }: { file: Attachment; href: string }) {
    return (
        <a
            href={href}
            className="flex max-w-full items-center gap-2 rounded-md border bg-background px-2.5 py-1.5 text-sm text-foreground hover:bg-muted"
        >
            <svg
                viewBox="0 0 24 24"
                fill="none"
                stroke="currentColor"
                strokeWidth="2"
                strokeLinecap="round"
                strokeLinejoin="round"
                className="size-4 shrink-0 text-muted-foreground"
                aria-hidden
            >
                <path d="m21.44 11.05-9.19 9.19a6 6 0 0 1-8.49-8.49l8.57-8.57A4 4 0 1 1 18 8.84l-8.59 8.57a2 2 0 0 1-2.83-2.83l8.49-8.48" />
            </svg>
            <span className="min-w-0 truncate">{file.name}</span>
            <span className="shrink-0 text-xs text-muted-foreground">{formatSize(file.size)}</span>
        </a>
    );
}

/** The file picker on reply and new-request forms. */
export function AttachmentsField({ errors }: { errors: Record<string, string> }) {
    const error = Object.entries(errors).find(([key]) => key === 'attachments' || key.startsWith('attachments.'))?.[1];

    return (
        <Field label="Attachments" error={error} hint="Up to 5 files, 10 MB each.">
            <input type="file" name="attachments[]" multiple className={inputClass} />
        </Field>
    );
}

function formatSize(bytes: number): string {
    if (bytes < 1024) {
        return `${bytes} B`;
    }
    if (bytes < 1024 * 1024) {
        return `${Math.round(bytes / 1024)} KB`;
    }

    return `${(bytes / 1024 / 1024).toFixed(1)} MB`;
}
