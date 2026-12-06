import { useForm } from '@inertiajs/react';

import { Button, Dialog, Field, Input, Select, Textarea } from '@/components/ui';
import { formatMoney } from '@/lib/format';

import type { Invoice } from './types';

/** Records a check, cash, or bank transfer against an invoice. Less than the balance is a partial payment. */
export default function RecordPayment({
    invoice,
    balance,
    today,
    open,
    onClose,
}: {
    invoice: Invoice;
    balance: string;
    today: string;
    open: boolean;
    onClose: () => void;
}) {
    const form = useForm({
        amount: Number(balance).toFixed(2),
        method: 'check',
        reference: '',
        paid_on: today,
        memo: '',
    });

    const partial = Number(form.data.amount) > 0 && Number(form.data.amount) < Number(balance);

    const submit = () =>
        form.post(`/invoices/${invoice.id}/payments`, {
            preserveScroll: true,
            onSuccess: () => {
                form.reset();
                onClose();
            },
        });

    return (
        <Dialog
            open={open}
            onClose={onClose}
            title={`Record a payment on ${invoice.number}`}
            description={`${formatMoney(balance)} is due. Enter less to record a partial payment.`}
            footer={
                <>
                    <Button variant="ghost" onClick={onClose}>
                        Cancel
                    </Button>
                    <Button disabled={form.processing} onClick={submit}>
                        {partial ? 'Record partial payment' : 'Record payment'}
                    </Button>
                </>
            }
        >
            <form
                className="grid gap-4 sm:grid-cols-2"
                onSubmit={(event) => {
                    event.preventDefault();
                    submit();
                }}
            >
                <Field label="Amount" error={form.errors.amount}>
                    <Input
                        type="number"
                        inputMode="decimal"
                        step="0.01"
                        min="0.01"
                        max={balance}
                        value={form.data.amount}
                        onChange={(event) => form.setData('amount', event.target.value)}
                        aria-invalid={!!form.errors.amount}
                        data-autofocus
                    />
                </Field>
                <Field label="Method" error={form.errors.method}>
                    <Select value={form.data.method} onChange={(event) => form.setData('method', event.target.value)}>
                        <option value="check">Check</option>
                        <option value="cash">Cash</option>
                        <option value="bank_transfer">ACH or bank transfer</option>
                        <option value="other">Other</option>
                    </Select>
                </Field>
                <Field
                    label={form.data.method === 'check' ? 'Check number' : 'Reference'}
                    error={form.errors.reference}
                    hint="Optional. The client sees it."
                >
                    <Input
                        value={form.data.reference}
                        onChange={(event) => form.setData('reference', event.target.value)}
                        aria-invalid={!!form.errors.reference}
                    />
                </Field>
                <Field label="Received on" error={form.errors.paid_on}>
                    <Input
                        type="date"
                        max={today}
                        value={form.data.paid_on}
                        onChange={(event) => form.setData('paid_on', event.target.value)}
                        aria-invalid={!!form.errors.paid_on}
                    />
                </Field>
                <div className="sm:col-span-2">
                    <Field
                        label="Memo"
                        error={form.errors.memo}
                        hint="Optional. Staff only, never shown to the client."
                    >
                        <Textarea
                            rows={2}
                            value={form.data.memo}
                            onChange={(event) => form.setData('memo', event.target.value)}
                        />
                    </Field>
                </div>
                <button type="submit" hidden />
            </form>
        </Dialog>
    );
}
