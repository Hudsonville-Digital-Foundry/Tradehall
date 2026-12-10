import { useState } from 'react';

import { Cell, Table } from '@/components/ui';
import { formatMoney } from '@/lib/format';

import { type ActualMonth, monthLabel } from './shared';

/** Each month's budget beside what was spent on business charges, with a table view under it. */
export function ActualsChart({ months }: { months: ActualMonth[] }) {
    const [hover, setHover] = useState<number | null>(null);
    const top = Math.max(...months.flatMap((m) => [Number(m.budgeted), Number(m.spent)]), 1) * 1.1;
    const height = 140;
    const shown = hover === null ? null : months[hover];

    return (
        <div>
            <div className="mb-3 flex flex-wrap items-center gap-4 text-xs text-muted-foreground">
                <span className="flex items-center gap-1.5">
                    <span className="inline-block size-2.5 rounded-sm bg-muted-foreground/40" /> Budgeted
                </span>
                <span className="flex items-center gap-1.5">
                    <span className="inline-block size-2.5 rounded-sm bg-primary" /> Spent
                </span>
            </div>
            <div className="relative" style={{ height }} onMouseLeave={() => setHover(null)}>
                <div className="absolute inset-x-0 bottom-0 border-t border-border" />
                <div className="absolute inset-0 flex items-end gap-3">
                    {months.map((m, i) => (
                        <div
                            key={m.month}
                            className="flex h-full flex-1 items-end justify-center gap-0.5"
                            onMouseEnter={() => setHover(i)}
                            role="img"
                            aria-label={`${monthLabel(m.month, true)}: ${formatMoney(m.budgeted)} budgeted, ${formatMoney(m.spent)} spent`}
                        >
                            <div
                                className={`w-full max-w-6 rounded-t bg-muted-foreground/40 ${hover === i ? 'opacity-80' : ''}`}
                                style={{ height: (Number(m.budgeted) / top) * height }}
                            />
                            <div
                                className={`w-full max-w-6 rounded-t bg-primary ${hover === i ? 'opacity-80' : ''}`}
                                style={{ height: (Number(m.spent) / top) * height }}
                            />
                        </div>
                    ))}
                </div>
                {shown && hover !== null && (
                    <div
                        className="pointer-events-none absolute top-0 z-10 w-52 rounded-md border bg-popover p-2 text-xs text-popover-foreground shadow-md"
                        style={{
                            left: `min(calc(${((hover + 0.5) / months.length) * 100}% + 8px), calc(100% - 13rem))`,
                        }}
                    >
                        <div className="mb-1 font-medium">{monthLabel(shown.month, true)}</div>
                        <Line label="Budgeted" value={formatMoney(shown.budgeted)} />
                        <Line label="Spent" value={formatMoney(shown.spent)} />
                        <Line label="Not in the budget" value={formatMoney(shown.unbudgeted)} />
                        {shown.waiting > 0 && <Line label="Charges to review" value={String(shown.waiting)} />}
                    </div>
                )}
            </div>
            <div className="mt-1 flex gap-3 text-[10px] text-muted-foreground">
                {months.map((m) => (
                    <div key={m.month} className="flex-1 text-center">
                        {monthLabel(m.month)}
                    </div>
                ))}
            </div>
            <details className="mt-4 text-sm">
                <summary className="cursor-pointer text-muted-foreground">Show as a table</summary>
                <div className="mt-2">
                    <Table headers={['Month', 'Budgeted', 'Spent', 'Not in the budget', 'To review']}>
                        {months.map((m) => (
                            <tr key={m.month}>
                                <Cell>{monthLabel(m.month, true)}</Cell>
                                <Cell className="tabular-nums">{formatMoney(m.budgeted)}</Cell>
                                <Cell
                                    className={`tabular-nums ${Number(m.spent) > Number(m.budgeted) ? 'text-destructive' : ''}`}
                                >
                                    {formatMoney(m.spent)}
                                </Cell>
                                <Cell className="tabular-nums">{formatMoney(m.unbudgeted)}</Cell>
                                <Cell className="tabular-nums">{m.waiting}</Cell>
                            </tr>
                        ))}
                    </Table>
                </div>
            </details>
        </div>
    );
}

function Line({ label, value }: { label: string; value: string }) {
    return (
        <div className="flex justify-between gap-2">
            <span className="text-muted-foreground">{label}</span>
            <span className="tabular-nums">{value}</span>
        </div>
    );
}
