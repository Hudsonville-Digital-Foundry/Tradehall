import { useAppearance, type Appearance } from '@/lib/appearance';
import { cn } from '@/lib/utils';

const options: { value: Appearance; label: string; icon: string }[] = [
    {
        value: 'light',
        label: 'Light',
        icon: 'M12 4V2m0 20v-2m8-8h2M2 12h2m13.66-5.66 1.41-1.41M4.93 19.07l1.41-1.41m0-11.32L4.93 4.93m14.14 14.14-1.41-1.41M16 12a4 4 0 1 1-8 0 4 4 0 0 1 8 0Z',
    },
    { value: 'dark', label: 'Dark', icon: 'M21 12.8A9 9 0 1 1 11.2 3a7 7 0 0 0 9.8 9.8Z' },
    { value: 'system', label: 'System', icon: 'M4 5h16v11H4zM8 20h8m-4-4v4' },
];

/** Light, dark, or follow the device, for this browser. */
export default function AppearanceToggle({ className }: { className?: string }) {
    const [appearance, setAppearance] = useAppearance();

    return (
        <div
            role="radiogroup"
            aria-label="Appearance"
            className={cn('inline-flex rounded-md border border-current/15 p-0.5', className)}
        >
            {options.map((option) => (
                <button
                    key={option.value}
                    type="button"
                    role="radio"
                    aria-checked={appearance === option.value}
                    title={option.label}
                    onClick={() => setAppearance(option.value)}
                    className={cn(
                        'flex size-8 items-center justify-center rounded opacity-70 hover:opacity-100',
                        appearance === option.value && 'bg-current/15 opacity-100',
                    )}
                >
                    <svg
                        viewBox="0 0 24 24"
                        className="size-4"
                        fill="none"
                        stroke="currentColor"
                        strokeWidth={2}
                        strokeLinecap="round"
                        strokeLinejoin="round"
                        aria-hidden
                    >
                        <path d={option.icon} />
                    </svg>
                    <span className="sr-only">{option.label}</span>
                </button>
            ))}
        </div>
    );
}
