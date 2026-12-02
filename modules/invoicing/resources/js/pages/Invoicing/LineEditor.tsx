import { Button, Field, inputClass } from '@/components/ui';

export interface EditableLine {
    description: string;
    quantity: string;
    unit_price: string;
}

export const blankLine: EditableLine = { description: '', quantity: '1', unit_price: '' };

export function linesTotal(lines: EditableLine[]): number {
    return lines.reduce((sum, line) => sum + Number(line.quantity) * Number(line.unit_price || 0), 0);
}

interface Props {
    lines: EditableLine[];
    errors: Record<string, string | undefined>;
    onChange: (lines: EditableLine[]) => void;
}

export default function LineEditor({ lines, errors, onChange }: Props) {
    function setLine(index: number, field: keyof EditableLine, value: string) {
        onChange(lines.map((line, i) => (i === index ? { ...line, [field]: value } : line)));
    }

    return (
        <div className="space-y-2">
            <div className="grid grid-cols-[1fr_6rem_8rem_2rem] gap-2 text-xs font-medium tracking-wide text-stone-500 uppercase">
                <span>Description</span>
                <span>Qty</span>
                <span>Price</span>
            </div>
            {lines.map((line, index) => (
                <div key={index} className="grid grid-cols-[1fr_6rem_8rem_2rem] items-start gap-2">
                    <Field label="" error={errors[`lines.${index}.description`]}>
                        <input
                            aria-label="Description"
                            value={line.description}
                            onChange={(e) => setLine(index, 'description', e.target.value)}
                            className={inputClass}
                        />
                    </Field>
                    <Field label="" error={errors[`lines.${index}.quantity`]}>
                        <input
                            aria-label="Quantity"
                            value={line.quantity}
                            inputMode="decimal"
                            onChange={(e) => setLine(index, 'quantity', e.target.value)}
                            className={inputClass}
                        />
                    </Field>
                    <Field label="" error={errors[`lines.${index}.unit_price`]}>
                        <input
                            aria-label="Price"
                            value={line.unit_price}
                            inputMode="decimal"
                            placeholder="0.00"
                            onChange={(e) => setLine(index, 'unit_price', e.target.value)}
                            className={inputClass}
                        />
                    </Field>
                    <button
                        type="button"
                        aria-label="Remove line"
                        className="mt-7 text-stone-400 hover:text-red-700 disabled:invisible"
                        disabled={lines.length === 1}
                        onClick={() => onChange(lines.filter((_, i) => i !== index))}
                    >
                        ×
                    </button>
                </div>
            ))}
            {errors.lines && <p className="text-sm text-red-700">{errors.lines}</p>}
            <Button type="button" variant="secondary" onClick={() => onChange([...lines, { ...blankLine }])}>
                Add line
            </Button>
        </div>
    );
}
