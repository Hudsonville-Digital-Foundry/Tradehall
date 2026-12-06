import { Checkbox, Field, inputClass } from '@/components/ui';

export const signatureFont = '"Snell Roundhand", "Brush Script MT", "Segoe Script", cursive';

interface Props {
    name: string;
    agree: boolean;
    errors: { name?: string; agree?: string };
    business: string;
    onName: (name: string) => void;
    onAgree: (agree: boolean) => void;
}

/** A typed-name electronic signature: the signer's full name, a preview, and their consent. */
export default function SignatureFields({ name, agree, errors, business, onName, onAgree }: Props) {
    return (
        <div className="space-y-4">
            <Field label="Type your full name to sign" error={errors.name}>
                <input
                    value={name}
                    onChange={(e) => onName(e.target.value)}
                    autoComplete="name"
                    className={inputClass}
                />
            </Field>
            <div
                aria-hidden
                style={{ fontFamily: signatureFont }}
                className="min-h-14 border-b border-foreground/60 pb-1 text-3xl text-foreground italic"
            >
                {name}
            </div>
            <label className="flex items-start gap-2 text-sm text-foreground">
                <Checkbox checked={agree} onChange={(e) => onAgree(e.target.checked)} className="mt-0.5" />
                <span>
                    I agree to sign electronically, that typing my name is my signature, and to do business with{' '}
                    {business} electronically.
                </span>
            </label>
            {errors.agree && <p className="text-sm text-destructive">{errors.agree}</p>}
            <p className="text-xs text-muted-foreground">
                Signing records your name, your account, the time, your IP address, and a fingerprint of this document.
                Everyone at your company with portal access gets a copy.
            </p>
        </div>
    );
}
