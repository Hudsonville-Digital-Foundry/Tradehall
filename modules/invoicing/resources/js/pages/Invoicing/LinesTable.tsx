import { Cell, Table } from '@/components/ui';
import { formatMoney } from '@/lib/format';

import type { Invoice, InvoiceLine } from './types';

export default function LinesTable({ invoice, lines }: { invoice: Invoice; lines: InvoiceLine[] }) {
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
            <div className="mt-4 flex justify-end text-base font-semibold">Total {formatMoney(invoice.total)}</div>
        </>
    );
}
