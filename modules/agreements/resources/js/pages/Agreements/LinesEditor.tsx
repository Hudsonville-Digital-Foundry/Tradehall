import { Button, Input } from '@/components/ui';

import type { Line } from './shared';

/** Fixed monthly add-ons, such as backup storage or software seats. There can be none. */
export default function LinesEditor({
    lines,
    errors,
    onChange,
}: {
    lines: Line[];
    errors: Record<string, string | undefined>;
    onChange: (lines: Line[]) => void;
}) {
    const set = (index: number, field: keyof Line, value: string) =>
        onChange(lines.map((line, i) => (i === index ? { ...line, [field]: value } : line)));

    return (
        <div className="space-y-2">
            {lines.map((line, index) => {
                const error =
                    errors[`lines.${index}.description`] ??
                    errors[`lines.${index}.quantity`] ??
                    errors[`lines.${index}.unit_price`];

                return (
                    <div key={index}>
                        <div className="grid grid-cols-[1fr_5rem_7rem_auto] gap-2">
                            <Input
                                aria-label="Add-on"
                                placeholder="Such as Cloud backup, 1 TB"
                                value={line.description}
                                onChange={(event) => set(index, 'description', event.target.value)}
                            />
                            <Input
                                aria-label="Quantity"
                                inputMode="decimal"
                                value={line.quantity}
                                onChange={(event) => set(index, 'quantity', event.target.value)}
                            />
                            <Input
                                aria-label="Monthly price each"
                                inputMode="decimal"
                                placeholder="0.00"
                                value={line.unit_price}
                                onChange={(event) => set(index, 'unit_price', event.target.value)}
                            />
                            <Button
                                type="button"
                                variant="ghost"
                                onClick={() => onChange(lines.filter((_, i) => i !== index))}
                            >
                                Remove
                            </Button>
                        </div>
                        {error && <p className="mt-1 text-sm text-destructive">{error}</p>}
                    </div>
                );
            })}
            <Button
                type="button"
                size="sm"
                variant="outline"
                onClick={() => onChange([...lines, { description: '', quantity: '1', unit_price: '' }])}
            >
                Add an add-on
            </Button>
        </div>
    );
}
