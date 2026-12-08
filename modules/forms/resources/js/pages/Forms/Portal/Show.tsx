import { Link, useForm } from '@inertiajs/react';
import { Plus, X } from 'lucide-react';

import Markdown from '@/components/Markdown';
import { Button, PageHeader, Panel, inputClass } from '@/components/ui';
import AppLayout from '@/layouts/AppLayout';
import { formatDate, formatDateTime } from '@/lib/format';

import Answers, { Help } from '../Answers';
import {
    type AnswerValue,
    type AttachedRecord,
    type FormRequest,
    type Question,
    type UploadedFile,
    answeredCount,
} from '../types';

interface Props {
    request: FormRequest;
    message_html: string;
    questions: Question[];
    record: AttachedRecord | null;
    intro: string;
}

export default function PortalForm({ request, message_html, questions, record, intro }: Props) {
    const filesUrl = `/portal/forms/${request.id}/files/`;

    return (
        <AppLayout title={request.title}>
            <PageHeader
                title={request.title}
                description={
                    <>
                        {record?.portal_href && (
                            <>
                                For{' '}
                                <Link href={record.portal_href} className="text-primary hover:underline">
                                    {record.title}
                                </Link>
                                {request.due_on && ' · '}
                            </>
                        )}
                        {request.due_on && `Please fill in by ${formatDate(request.due_on)}`}
                    </>
                }
            />
            <div className="max-w-3xl space-y-6">
                {message_html && (
                    <div className="rounded-lg border border-info/20 bg-info/10 p-4">
                        <Markdown html={message_html} />
                    </div>
                )}
                {intro && <Markdown html={intro} />}
                {request.status === 'submitted' ? (
                    <Panel
                        title="Your answers"
                        description={
                            request.submitted_at
                                ? `Sent ${formatDateTime(request.submitted_at)}. To change anything, reply on the project or open a ticket and we'll reopen it.`
                                : undefined
                        }
                    >
                        <Answers questions={questions} answers={request.answers} filesUrl={filesUrl} />
                    </Panel>
                ) : (
                    <Fill request={request} questions={questions} filesUrl={filesUrl} />
                )}
            </div>
        </AppLayout>
    );
}

function startingValue(question: Question, saved: AnswerValue | undefined): AnswerValue {
    if (saved !== undefined && saved !== null) {
        return saved;
    }
    switch (question.type) {
        case 'multi_select':
            return [];
        case 'checkbox':
            return false;
        case 'table':
            return question.rows?.length ? question.rows : [(question.options ?? []).map(() => '')];
        case 'file':
            return null;
        default:
            return '';
    }
}

function Fill({ request, questions, filesUrl }: { request: FormRequest; questions: Question[]; filesUrl: string }) {
    const form = useForm<{ answers: Record<string, AnswerValue>; files: Record<string, File[]> }>({
        answers: Object.fromEntries(
            questions
                .filter((question) => question.type !== 'section' && question.type !== 'file')
                .map((question) => [question.key, startingValue(question, request.answers[question.key])]),
        ),
        files: {},
    });
    const { data, errors, processing } = form;
    const fieldErrors = errors as Record<string, string>;
    const [answered, asked] = answeredCount(questions, { ...request.answers, ...data.answers });

    const setAnswer = (key: string, value: AnswerValue) => form.setData('answers', { ...data.answers, [key]: value });
    const send = (path: 'draft' | 'submission') =>
        form.post(`/portal/forms/${request.id}/${path}`, {
            preserveScroll: path === 'draft',
            onSuccess: () => form.setData('files', {}),
        });

    return (
        <form
            onSubmit={(e) => {
                e.preventDefault();
                send('submission');
            }}
            className="space-y-6"
        >
            <Panel>
                <div className="space-y-6">
                    {questions.map((question) =>
                        question.type === 'section' ? (
                            <section key={question.key} className="border-b border-border pt-2 pb-3 first:pt-0">
                                <h2 className="text-lg font-semibold text-foreground">{question.label}</h2>
                                <Help question={question} className="mt-2" />
                            </section>
                        ) : (
                            <div key={question.key}>
                                <label
                                    htmlFor={`q-${question.key}`}
                                    className="block text-sm font-medium text-foreground"
                                >
                                    {question.label}
                                    {question.required && <span className="text-destructive"> *</span>}
                                </label>
                                <Help question={question} className="mt-1 text-muted-foreground" />
                                <div className="mt-2">
                                    {question.type === 'file' ? (
                                        <FileInput
                                            question={question}
                                            saved={(request.answers[question.key] as UploadedFile[] | null) ?? []}
                                            filesUrl={filesUrl}
                                            onChange={(files) =>
                                                form.setData('files', { ...data.files, [question.key]: files })
                                            }
                                        />
                                    ) : (
                                        <AnswerInput
                                            question={question}
                                            value={data.answers[question.key]}
                                            onChange={(value) => setAnswer(question.key, value)}
                                        />
                                    )}
                                </div>
                                {fieldErrors[`answers.${question.key}`] && (
                                    <p className="mt-1 text-sm text-destructive">
                                        {fieldErrors[`answers.${question.key}`]}
                                    </p>
                                )}
                            </div>
                        ),
                    )}
                </div>
            </Panel>
            {fieldErrors.form && <p className="text-sm text-destructive">{fieldErrors.form}</p>}
            {Object.keys(fieldErrors).some((key) => key.startsWith('answers.')) && (
                <p className="text-sm text-destructive">Some answers need a look. They're marked above.</p>
            )}
            <div className="sticky bottom-0 -mx-4 flex flex-wrap items-center gap-3 border-t border-border bg-background/95 px-4 py-3 backdrop-blur sm:mx-0 sm:rounded-lg sm:border">
                <Button type="submit" disabled={processing}>
                    Send answers
                </Button>
                <Button type="button" variant="outline" disabled={processing} onClick={() => send('draft')}>
                    Save and finish later
                </Button>
                <span className="text-xs text-muted-foreground">
                    {answered} of {asked} answered
                    {request.updated_at !== request.created_at && ` · saved ${formatDateTime(request.updated_at)}`}
                </span>
            </div>
        </form>
    );
}

function AnswerInput({
    question,
    value,
    onChange,
}: {
    question: Question;
    value: AnswerValue | undefined;
    onChange: (value: AnswerValue) => void;
}) {
    const id = `q-${question.key}`;
    const text = typeof value === 'string' || typeof value === 'number' ? String(value) : '';

    switch (question.type) {
        case 'long_text':
            return (
                <textarea
                    id={id}
                    rows={4}
                    className={inputClass}
                    value={text}
                    onChange={(e) => onChange(e.target.value)}
                />
            );
        case 'number':
            return (
                <input
                    id={id}
                    inputMode="decimal"
                    className={`${inputClass} max-w-xs`}
                    value={text}
                    onChange={(e) => onChange(e.target.value)}
                />
            );
        case 'date':
            return (
                <input
                    id={id}
                    type="date"
                    className={`${inputClass} max-w-xs`}
                    value={text}
                    onChange={(e) => onChange(e.target.value)}
                />
            );
        case 'select':
            return (
                <select id={id} className={inputClass} value={text} onChange={(e) => onChange(e.target.value)}>
                    <option value="">Choose one</option>
                    {(question.options ?? []).map((option) => (
                        <option key={option} value={option}>
                            {option}
                        </option>
                    ))}
                </select>
            );
        case 'multi_select': {
            const chosen = Array.isArray(value) ? (value as string[]) : [];
            return (
                <div className="flex flex-wrap gap-x-4 gap-y-2">
                    {(question.options ?? []).map((option) => (
                        <label key={option} className="flex items-center gap-2 text-sm text-foreground">
                            <input
                                type="checkbox"
                                checked={chosen.includes(option)}
                                onChange={(e) =>
                                    onChange(
                                        e.target.checked ? [...chosen, option] : chosen.filter((c) => c !== option),
                                    )
                                }
                            />
                            {option}
                        </label>
                    ))}
                </div>
            );
        }
        case 'checkbox':
            return (
                <label className="flex items-center gap-2 text-sm text-foreground">
                    <input
                        id={id}
                        type="checkbox"
                        checked={value === true}
                        onChange={(e) => onChange(e.target.checked)}
                    />
                    Yes
                </label>
            );
        case 'table':
            return (
                <TableInput
                    columns={question.options ?? []}
                    rows={Array.isArray(value) ? (value as string[][]) : []}
                    onChange={onChange}
                />
            );
        default:
            return (
                <input
                    id={id}
                    type={question.type === 'email' ? 'email' : question.type === 'url' ? 'url' : 'text'}
                    className={inputClass}
                    value={text}
                    onChange={(e) => onChange(e.target.value)}
                />
            );
    }
}

/** Rows under the question's columns: a grid on wide screens, a card per row on phones. */
function TableInput({
    columns,
    rows,
    onChange,
}: {
    columns: string[];
    rows: string[][];
    onChange: (rows: string[][]) => void;
}) {
    const setCell = (i: number, j: number, cell: string) =>
        onChange(rows.map((row, r) => (r === i ? columns.map((_, c) => (c === j ? cell : (row[c] ?? ''))) : row)));

    return (
        <div className="space-y-3">
            {rows.map((row, i) => (
                <div key={i} className="rounded-md border border-border p-3">
                    <div className="mb-2 flex items-center justify-between text-xs font-medium text-muted-foreground">
                        <span>Row {i + 1}</span>
                        {rows.length > 1 && (
                            <button
                                type="button"
                                className="flex items-center gap-1 hover:text-destructive"
                                onClick={() => onChange(rows.filter((_, r) => r !== i))}
                            >
                                <X className="size-3.5" aria-hidden /> Remove
                            </button>
                        )}
                    </div>
                    <div className="grid gap-2 sm:grid-cols-2 lg:grid-cols-3">
                        {columns.map((column, j) => (
                            <label key={column} className="block">
                                <span className="mb-1 block text-xs text-muted-foreground">{column}</span>
                                <input
                                    className={inputClass}
                                    value={row[j] ?? ''}
                                    onChange={(e) => setCell(i, j, e.target.value)}
                                />
                            </label>
                        ))}
                    </div>
                </div>
            ))}
            <Button type="button" variant="outline" onClick={() => onChange([...rows, columns.map(() => '')])}>
                <Plus className="size-4" aria-hidden /> Add a row
            </Button>
        </div>
    );
}

function FileInput({
    question,
    saved,
    filesUrl,
    onChange,
}: {
    question: Question;
    saved: UploadedFile[];
    filesUrl: string;
    onChange: (files: File[]) => void;
}) {
    return (
        <div className="space-y-2">
            {saved.length > 0 && (
                <ul className="space-y-1 text-sm">
                    {saved.map((file) => (
                        <li key={file.id}>
                            <a href={`${filesUrl}${file.id}`} className="text-primary underline">
                                {file.name}
                            </a>
                        </li>
                    ))}
                </ul>
            )}
            <input
                id={`q-${question.key}`}
                type="file"
                multiple
                className={inputClass}
                onChange={(e) => onChange(Array.from(e.target.files ?? []))}
            />
            <p className="text-xs text-muted-foreground">
                Up to 10 files, 25 MB each.{saved.length > 0 && ' New files replace the ones above.'}
            </p>
        </div>
    );
}
