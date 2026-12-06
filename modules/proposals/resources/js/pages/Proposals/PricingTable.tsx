import { Cell, Table } from '@/components/ui';
import { formatMoney } from '@/lib/format';

import type { ProposalLine } from './types';

export default function PricingTable({ lines, total }: { lines: ProposalLine[]; total: string }) {
    return (
        <>
            <Table headers={['Item', 'Qty', 'Price', 'Amount']} hideOnPhones={[2, 3]}>
                {lines.map((line) => (
                    <tr key={line.id}>
                        <Cell>{line.description}</Cell>
                        <Cell>{Number(line.quantity)}</Cell>
                        <Cell>{formatMoney(line.unit_price)}</Cell>
                        <Cell className="text-right">{formatMoney(line.amount)}</Cell>
                    </tr>
                ))}
            </Table>
            <div className="mt-3 flex justify-end gap-6 border-t pt-3 text-base font-semibold text-foreground">
                <span>Total</span>
                <span>{formatMoney(total)}</span>
            </div>
        </>
    );
}
