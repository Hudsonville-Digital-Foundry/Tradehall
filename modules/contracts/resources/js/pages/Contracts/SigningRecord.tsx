import { formatDateTime } from '@/lib/format';

import { signatureFont } from './SignatureFields';
import type { Contract } from './types';

/** Who signed and the evidence the signature rests on, or where the contract stands. */
export default function SigningRecord({ contract, intact }: { contract: Contract; intact?: boolean }) {
    if (contract.status === 'signed') {
        return (
            <div className="space-y-3 text-sm">
                <div
                    style={{ fontFamily: signatureFont }}
                    className="border-b border-foreground/60 pb-1 text-3xl text-foreground italic"
                >
                    {contract.signer_name}
                </div>
                <dl className="grid grid-cols-[max-content_1fr] gap-x-3 gap-y-1 text-xs">
                    <dt className="text-muted-foreground">Signed</dt>
                    <dd>{contract.signed_at && formatDateTime(contract.signed_at)}</dd>
                    <dt className="text-muted-foreground">Account</dt>
                    <dd className="break-all">{contract.signer_email}</dd>
                    <dt className="text-muted-foreground">IP address</dt>
                    <dd>{contract.signer_ip}</dd>
                    <dt className="text-muted-foreground">SHA-256</dt>
                    <dd className="font-mono break-all">{contract.document_hash}</dd>
                </dl>
                {intact === false && (
                    <p className="text-xs font-medium text-destructive">
                        The text no longer matches the fingerprint taken at signing.
                    </p>
                )}
            </div>
        );
    }

    const lines: Record<Contract['status'], string> = {
        draft: 'Not sent yet. You can still edit it.',
        sent: contract.viewed_at
            ? `Opened ${formatDateTime(contract.viewed_at)}, not signed yet.`
            : 'Not opened by the client yet.',
        declined: `Declined${contract.declined_at ? ` ${formatDateTime(contract.declined_at)}` : ''}.`,
        withdrawn: 'Withdrawn before it was signed.',
        signed: '',
    };

    return (
        <div className="space-y-2 text-sm text-muted-foreground">
            <p>{lines[contract.status]}</p>
            {contract.decline_reason && <p className="text-foreground">“{contract.decline_reason}”</p>}
        </div>
    );
}
