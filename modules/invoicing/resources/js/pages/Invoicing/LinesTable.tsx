import { Cell, Table } from '@/components/ui';
import { formatMoney } from '@/lib/format';

import type { Invoice, InvoiceLine } from './types';

export default function LinesTable({
    invoice,
    lines,
}: {
    invoice: Pick<Invoice, 'total'> & { tax?: string };
    lines: InvoiceLine[];
}) {
    return (
        <>
            <Table headers={['Description', 'Qty', 'Price', 'Amount']}>
                {lines.map((line) => (
                    <tr key={line.id}>
                        <Cell>{line.description}</Cell>
                        <Cell>{Number(line.quantity)}</Cell>
                        <Cell>{formatMoney(line.unit_price)}</Cell>
                        <Cell className="text-right">{formatMoney(line.amount)}</Cell>
                    </tr>
                ))}
            </Table>
            {Number(invoice.tax ?? 0) > 0 ? (
                <dl className="mt-4 ml-auto grid w-fit grid-cols-[auto_auto] gap-x-6 gap-y-1 text-right text-sm">
                    <dt className="text-muted-foreground">Subtotal</dt>
                    <dd>{formatMoney(invoice.total)}</dd>
                    <dt className="text-muted-foreground">Tax</dt>
                    <dd>{formatMoney(invoice.tax ?? 0)}</dd>
                    <dt className="text-base font-semibold">Amount due</dt>
                    <dd className="text-base font-semibold">
                        {formatMoney((Number(invoice.total) + Number(invoice.tax ?? 0)).toFixed(2))}
                    </dd>
                </dl>
            ) : (
                <div className="mt-4 flex justify-end text-base font-semibold">Total {formatMoney(invoice.total)}</div>
            )}
        </>
    );
}
