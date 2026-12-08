import { Cell, Panel, Table } from '@/components/ui';
import { formatDate, formatMoney } from '@/lib/format';

import { methodLabels, type Payment } from './types';

/** The payments an invoice has taken, with what is still due. Memo shows only when staff loaded it. */
export default function Payments({ payments, balance, open }: { payments: Payment[]; balance: string; open: boolean }) {
    if (payments.length === 0) {
        return null;
    }

    const staff = payments.some((payment) => payment.memo !== undefined);

    return (
        <Panel
            title="Payments"
            className="mt-6"
            actions={
                open && <span className="text-sm font-medium text-foreground">{formatMoney(balance)} still due</span>
            }
        >
            <Table headers={['Date', 'Method', 'Reference', 'Amount']} hideOnPhones={[3]}>
                {payments.map((payment) => (
                    <tr key={payment.id}>
                        <Cell>{formatDate(payment.paid_on)}</Cell>
                        <Cell>
                            {methodLabels[payment.method] ?? payment.method}
                            {staff && (payment.memo || payment.recorded_by) && (
                                <span className="mt-0.5 block text-xs text-muted-foreground">
                                    {payment.memo}
                                    {payment.memo && payment.recorded_by && ' · '}
                                    {payment.recorded_by && `Recorded by ${payment.recorded_by}`}
                                </span>
                            )}
                        </Cell>
                        <Cell>
                            {payment.reference &&
                                (payment.method === 'check' ? `#${payment.reference}` : payment.reference)}
                        </Cell>
                        <Cell className="text-right">{formatMoney(payment.amount)}</Cell>
                    </tr>
                ))}
            </Table>
        </Panel>
    );
}
