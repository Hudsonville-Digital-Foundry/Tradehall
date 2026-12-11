import { ChevronLeft, ChevronRight, Download, ExternalLink, FileText, Paperclip, X } from 'lucide-react';
import { useCallback, useEffect, useMemo, useRef, useState } from 'react';
import { createPortal } from 'react-dom';

import { useLiveHighlight } from '@/lib/live-highlight';
import { EmailStatus } from '@/components/EmailActivity';
import Markdown from '@/components/Markdown';
import { Field, inputClass } from '@/components/ui';
import { formatDateTime } from '@/lib/format';
import { useScrollLock } from '@/lib/scroll-lock';
import type { EmailTracking, TrackedEmail } from '@/types';

import type { Attachment, Reply } from './types';

const imageTypes = ['image/jpeg', 'image/png', 'image/gif', 'image/webp'];

const isImage = (file: Attachment) => imageTypes.includes(file.content_type);
const isPreviewable = (file: Attachment) => isImage(file) || file.content_type === 'application/pdf';

/** What staff see of each emailed reply: its delivery, opens, and clicks, keyed by reply ID. */
export interface ReplyEmails {
    tracking: EmailTracking;
    byReply: Record<string, TrackedEmail[]>;
}

/** The conversation. attachmentsUrl is where a reply's files download from, ending in a slash. */
export default function Thread({
    replies,
    attachmentsUrl,
    emails,
}: {
    replies: Reply[];
    attachmentsUrl: string;
    emails?: ReplyEmails;
}) {
    const previewable = useMemo(
        () => replies.flatMap((reply) => (reply.attachments ?? []).filter(isPreviewable)),
        [replies],
    );
    const [open, setOpen] = useState<number | null>(null);
    const highlight = useLiveHighlight(replies, (reply) => reply.id);
    const show = (file: Attachment) => setOpen(previewable.findIndex((f) => f.id === file.id));

    return (
        <>
            <ol className="space-y-4">
                {replies.map((reply) => {
                    const files = reply.attachments ?? [];
                    const images = files.filter(isImage);
                    const others = files.filter((file) => !isImage(file));

                    return (
                        <li
                            key={reply.id}
                            className={`rounded-lg border p-4 ${highlight(reply)} ${reply.internal ? 'border-warning/30 bg-warning/10' : reply.user.client_id ? 'border-border bg-card' : 'border-info/20 bg-info/10'}`}
                        >
                            <div className="mb-2 flex items-baseline justify-between text-sm">
                                <span className="font-medium">
                                    {reply.user.name}
                                    {reply.internal && (
                                        <span className="ml-2 text-xs font-normal text-primary">Internal note</span>
                                    )}
                                </span>
                                <span className="text-xs text-muted-foreground">
                                    {formatDateTime(reply.created_at)}
                                </span>
                            </div>
                            {reply.body_html ? (
                                <Markdown html={reply.body_html} />
                            ) : (
                                <p className="text-sm whitespace-pre-line text-foreground">{reply.body}</p>
                            )}
                            {images.length > 0 && (
                                <ul className="mt-3 flex flex-wrap gap-2">
                                    {images.map((file) => (
                                        <li key={file.id}>
                                            <button
                                                type="button"
                                                onClick={() => show(file)}
                                                className="group block overflow-hidden rounded-md border bg-muted focus-visible:ring-2 focus-visible:ring-ring focus-visible:outline-none"
                                                title={file.name}
                                            >
                                                <img
                                                    src={`${attachmentsUrl}${file.id}/thumbnail`}
                                                    alt={file.name}
                                                    loading="lazy"
                                                    className="h-24 w-32 object-cover transition-transform duration-200 group-hover:scale-105"
                                                />
                                                <span className="sr-only">Preview {file.name}</span>
                                            </button>
                                        </li>
                                    ))}
                                </ul>
                            )}
                            {others.length > 0 && (
                                <ul className="mt-3 flex flex-wrap gap-2">
                                    {others.map((file) => (
                                        <li key={file.id}>
                                            <AttachmentChip
                                                file={file}
                                                href={`${attachmentsUrl}${file.id}`}
                                                onPreview={isPreviewable(file) ? () => show(file) : undefined}
                                            />
                                        </li>
                                    ))}
                                </ul>
                            )}
                            {(emails?.byReply[reply.id] ?? []).length > 0 && (
                                <ul className="mt-3 space-y-1 border-t pt-2">
                                    {emails!.byReply[reply.id].map((email) => (
                                        <li key={email.id} className="flex flex-wrap items-center gap-2 text-xs">
                                            <span className="text-muted-foreground">Emailed to {email.recipient}</span>
                                            <EmailStatus email={email} tracking={emails!.tracking} />
                                        </li>
                                    ))}
                                </ul>
                            )}
                        </li>
                    );
                })}
            </ol>
            {open !== null && previewable[open] && (
                <Lightbox
                    files={previewable}
                    index={open}
                    attachmentsUrl={attachmentsUrl}
                    onChange={setOpen}
                    onClose={() => setOpen(null)}
                />
            )}
        </>
    );
}

const chipClass =
    'flex max-w-full items-center gap-2 rounded-md border bg-background px-2.5 py-1.5 text-sm text-foreground hover:bg-muted';

/** A file as a chip: a preview button for a PDF, a download link for anything else. */
function AttachmentChip({ file, href, onPreview }: { file: Attachment; href: string; onPreview?: () => void }) {
    const Icon = onPreview ? FileText : Paperclip;
    const inner = (
        <>
            <Icon className="size-4 shrink-0 text-muted-foreground" aria-hidden />
            <span className="min-w-0 truncate">{file.name}</span>
            <span className="shrink-0 text-xs text-muted-foreground">{formatSize(file.size)}</span>
        </>
    );

    if (onPreview) {
        return (
            <span className="flex max-w-full items-stretch">
                <button type="button" onClick={onPreview} className={`${chipClass} rounded-r-none`}>
                    {inner}
                </button>
                <a
                    href={href}
                    className="flex items-center rounded-r-md border border-l-0 bg-background px-2 text-muted-foreground hover:bg-muted hover:text-foreground"
                    aria-label={`Download ${file.name}`}
                    title="Download"
                >
                    <Download className="size-4" aria-hidden />
                </a>
            </span>
        );
    }

    return (
        <a href={href} className={chipClass}>
            {inner}
        </a>
    );
}

/** A full-screen view of the thread's pictures and PDFs, stepping through them with the arrow keys. */
function Lightbox({
    files,
    index,
    attachmentsUrl,
    onChange,
    onClose,
}: {
    files: Attachment[];
    index: number;
    attachmentsUrl: string;
    onChange: (index: number) => void;
    onClose: () => void;
}) {
    const file = files[index];
    const url = `${attachmentsUrl}${file.id}`;
    const closeButton = useRef<HTMLButtonElement>(null);
    useScrollLock(true);
    const step = useCallback(
        (by: number) => {
            if (files.length > 1) onChange((index + by + files.length) % files.length);
        },
        [files.length, index, onChange],
    );

    useEffect(() => {
        const onKey = (event: KeyboardEvent) => {
            if (event.key === 'Escape') {
                event.stopPropagation();
                onClose();
            } else if (event.key === 'ArrowLeft') {
                step(-1);
            } else if (event.key === 'ArrowRight') {
                step(1);
            }
        };
        window.addEventListener('keydown', onKey, true);

        return () => window.removeEventListener('keydown', onKey, true);
    }, [onClose, step]);

    useEffect(() => {
        const previous = document.activeElement as HTMLElement | null;
        closeButton.current?.focus();

        return () => previous?.focus?.();
    }, []);

    const control =
        'rounded-md p-2 text-white/80 transition-colors hover:bg-white/10 hover:text-white focus-visible:ring-2 focus-visible:ring-white/60 focus-visible:outline-none';

    return createPortal(
        <div
            role="dialog"
            aria-modal="true"
            aria-label={file.name}
            className="fixed inset-0 z-50 flex animate-fade-in flex-col bg-black/95 text-white backdrop-blur-sm"
        >
            <header className="flex items-center gap-2 px-3 py-2 sm:px-4">
                <div className="min-w-0 flex-1">
                    <p className="truncate text-sm font-medium">{file.name}</p>
                    <p className="text-xs text-white/60">
                        {formatSize(file.size)}
                        {files.length > 1 && ` · ${index + 1} of ${files.length}`}
                    </p>
                </div>
                <a
                    href={`${url}/preview`}
                    target="_blank"
                    rel="noreferrer"
                    className={control}
                    title="Open in a new tab"
                >
                    <ExternalLink className="size-5" aria-hidden />
                    <span className="sr-only">Open in a new tab</span>
                </a>
                <a href={url} className={control} title="Download">
                    <Download className="size-5" aria-hidden />
                    <span className="sr-only">Download</span>
                </a>
                <button ref={closeButton} type="button" onClick={onClose} className={control} title="Close">
                    <X className="size-5" aria-hidden />
                    <span className="sr-only">Close</span>
                </button>
            </header>
            <div
                className="relative flex min-h-0 flex-1 items-center justify-center px-2 pb-[max(0.5rem,env(safe-area-inset-bottom))] sm:px-14"
                onClick={(event) => event.target === event.currentTarget && onClose()}
            >
                {isImage(file) ? (
                    <img
                        key={file.id}
                        src={`${url}/preview`}
                        alt={file.name}
                        className="max-h-full max-w-full animate-pop-in rounded object-contain shadow-2xl"
                    />
                ) : (
                    <iframe
                        key={file.id}
                        src={`${url}/preview`}
                        title={file.name}
                        className="h-full w-full max-w-5xl rounded bg-white"
                    />
                )}
                {files.length > 1 && (
                    <>
                        <button
                            type="button"
                            onClick={() => step(-1)}
                            className={`${control} absolute top-1/2 left-1 -translate-y-1/2 bg-black/40 sm:left-2`}
                        >
                            <ChevronLeft className="size-6" aria-hidden />
                            <span className="sr-only">Previous</span>
                        </button>
                        <button
                            type="button"
                            onClick={() => step(1)}
                            className={`${control} absolute top-1/2 right-1 -translate-y-1/2 bg-black/40 sm:right-2`}
                        >
                            <ChevronRight className="size-6" aria-hidden />
                            <span className="sr-only">Next</span>
                        </button>
                    </>
                )}
            </div>
        </div>,
        document.body,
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
