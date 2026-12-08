export type ToastTone = 'success' | 'info' | 'error';

export interface ToastMessage {
    message: string;
    tone?: ToastTone;
    /** An undo or follow-up button on the toast. */
    action?: { label: string; onClick: () => void };
}

/** Shows a short message in the corner, from anywhere. AppLayout's Toaster draws it. */
export function toast(message: string, options: Omit<ToastMessage, 'message'> = {}) {
    window.dispatchEvent(new CustomEvent<ToastMessage>('tradehall:toast', { detail: { message, ...options } }));
}
