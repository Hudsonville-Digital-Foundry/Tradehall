import Markdown from '@/components/Markdown';
import { Badge } from '@/components/ui';
import { formatDate } from '@/lib/format';

import type { AnswerValue, FormRequest, Question, UploadedFile } from './types';

/** A submitted form's answers, question by question. filesUrl ends in a slash. */
export default function Answers({
    questions,
    answers,
    filesUrl,
}: {
    questions: Question[];
    answers: FormRequest['answers'];
    filesUrl: string;
}) {
    return (
        <div className="space-y-5">
            {questions.map((question) =>
                question.type === 'section' ? (
                    <div key={question.key} className="border-b border-border pt-4 pb-1 first:pt-0">
                        <h2 className="text-base font-semibold text-foreground">{question.label}</h2>
                    </div>
                ) : (
                    <div key={question.key}>
                        <p className="text-sm font-medium text-muted-foreground">{question.label}</p>
                        <div className="mt-1 text-sm text-foreground">
                            <AnswerView question={question} value={answers[question.key]} filesUrl={filesUrl} />
                        </div>
                    </div>
                ),
            )}
        </div>
    );
}

function AnswerView({
    question,
    value,
    filesUrl,
}: {
    question: Question;
    value: AnswerValue | undefined;
    filesUrl: string;
}) {
    if (value === null || value === undefined || value === '' || (Array.isArray(value) && value.length === 0)) {
        return <span className="text-muted-foreground">No answer</span>;
    }

    switch (question.type) {
        case 'checkbox':
            return <>{value ? 'Yes' : 'No'}</>;
        case 'date':
            return <>{formatDate(asText(value))}</>;
        case 'multi_select':
            return (
                <span className="flex flex-wrap gap-1">
                    {(value as string[]).map((choice) => (
                        <Badge key={choice} variant="secondary">
                            {choice}
                        </Badge>
                    ))}
                </span>
            );
        case 'url':
            return (
                <a href={asText(value)} target="_blank" rel="noreferrer" className="break-all text-primary underline">
                    {asText(value)}
                </a>
            );
        case 'file':
            return (
                <ul className="space-y-1">
                    {(value as UploadedFile[]).map((file) => (
                        <li key={file.id}>
                            <a href={`${filesUrl}${file.id}`} className="text-primary underline">
                                {file.name}
                            </a>
                        </li>
                    ))}
                </ul>
            );
        case 'table':
            return <AnswerTable columns={question.options ?? []} rows={value as string[][]} />;
        default:
            return <p className="whitespace-pre-line">{asText(value)}</p>;
    }
}

function AnswerTable({ columns, rows }: { columns: string[]; rows: string[][] }) {
    return (
        <div className="overflow-x-auto rounded-md border border-border">
            <table className="w-full text-left text-sm">
                <thead className="bg-muted">
                    <tr>
                        {columns.map((column) => (
                            <th key={column} className="px-2 py-1.5 font-medium whitespace-nowrap">
                                {column}
                            </th>
                        ))}
                    </tr>
                </thead>
                <tbody>
                    {rows.map((row, i) => (
                        <tr key={i} className="border-t border-border align-top">
                            {columns.map((column, j) => (
                                <td key={column} className="px-2 py-1.5">
                                    {row[j]}
                                </td>
                            ))}
                        </tr>
                    ))}
                </tbody>
            </table>
        </div>
    );
}

/** A section's or question's help text, rendered from Markdown on the server. */
export function Help({ question, className }: { question: Question; className?: string }) {
    if (!question.help_html) {
        return null;
    }

    return <Markdown html={question.help_html} className={className} />;
}

function asText(value: AnswerValue): string {
    return typeof value === 'string' || typeof value === 'number' ? String(value) : '';
}
