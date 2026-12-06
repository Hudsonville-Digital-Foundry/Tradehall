export type Tokens = Record<string, string>;

export interface Theme {
    preset: string;
    light: Tokens;
    dark: Tokens;
    radius: number;
    font_sans: string;
    font_heading: string;
    appearance: 'system' | 'light' | 'dark';
}

export interface Font {
    key: string;
    label: string;
    family: string;
    bunny: string;
}

/** Parses the CSS that ui.shadcn.com/themes and tweakcn export: :root and .dark blocks of variables. */
export function parseThemeCss(
    css: string,
    tokens: string[],
): { light: Tokens; dark: Tokens; radius?: number; found: number } {
    const light: Tokens = {};
    const dark: Tokens = {};
    let radius: number | undefined;
    let found = 0;

    for (const block of css.matchAll(/(:root|\.dark)\s*\{([^}]*)\}/g)) {
        const target = block[1] === '.dark' ? dark : light;

        for (const declaration of block[2].matchAll(/--([\w-]+)\s*:\s*([^;]+);?/g)) {
            const [, name, raw] = declaration;
            const value = raw.trim();

            if (name === 'radius') {
                const amount = parseFloat(value);
                if (!Number.isNaN(amount)) radius = value.endsWith('px') ? amount / 16 : amount;
                continue;
            }
            if (!tokens.includes(name)) continue;

            target[name] = /^[\d.]+\s+[\d.]+%\s+[\d.]+%$/.test(value) ? `hsl(${value})` : value;
            found++;
        }
    }

    return { light, dark, radius, found };
}

/** The colour as sRGB channels from 0 to 255, for any colour the browser understands. */
export function toRgb(color: string): [number, number, number] | null {
    if (typeof document === 'undefined') return null;

    const canvas = document.createElement('canvas');
    canvas.width = canvas.height = 1;
    const context = canvas.getContext('2d', { willReadFrequently: true });
    if (!context) return null;

    context.fillStyle = '#010203';
    context.fillStyle = color;
    if (context.fillStyle === '#010203' && color.toLowerCase() !== '#010203') return null;
    context.fillRect(0, 0, 1, 1);
    const [r, g, b] = context.getImageData(0, 0, 1, 1).data;

    return [r, g, b];
}

export function contrast(a: string, b: string): number | null {
    const first = toRgb(a);
    const second = toRgb(b);
    if (!first || !second) return null;

    const [lighter, darker] = [luminance(first), luminance(second)].sort((x, y) => y - x);

    return (lighter + 0.05) / (darker + 0.05);
}

function luminance([r, g, b]: [number, number, number]): number {
    const [lr, lg, lb] = [r, g, b].map((channel) => {
        const c = channel / 255;

        return c <= 0.03928 ? c / 12.92 : ((c + 0.055) / 1.055) ** 2.4;
    });

    return 0.2126 * lr + 0.7152 * lg + 0.0722 * lb;
}

/** White or near-black, whichever reads better on the colour. */
export function readableOn(color: string): string {
    const rgb = toRgb(color);
    if (!rgb) return '#ffffff';

    return 1.05 / (luminance(rgb) + 0.05) >= 4.5 ? '#ffffff' : '#1c1917';
}

/** The colour as #rrggbb for a colour picker, or null when the browser can't read it. */
export function toHex(color: string): string | null {
    const rgb = toRgb(color);

    return rgb ? `#${rgb.map((channel) => channel.toString(16).padStart(2, '0')).join('')}` : null;
}

/** Mixes the colour toward white, for a dark-mode version of a brand colour. */
export function lighten(color: string, amount: number): string {
    const rgb = toRgb(color);
    if (!rgb) return color;

    return `#${rgb
        .map((channel) =>
            Math.round(channel + (255 - channel) * amount)
                .toString(16)
                .padStart(2, '0'),
        )
        .join('')}`;
}

export function fontStylesheet(fonts: Font[], keys: string[]): string | null {
    const families = [...new Set(keys.map((key) => fonts.find((font) => font.key === key)?.bunny).filter(Boolean))];

    return families.length ? `https://fonts.bunny.net/css?family=${families.join('|')}&display=swap` : null;
}

/** The theme as inline CSS variables, for a preview that doesn't touch the rest of the page. */
export function previewStyle(theme: Theme, fonts: Font[], mode: 'light' | 'dark'): Record<string, string> {
    const style: Record<string, string> = {};

    for (const [token, value] of Object.entries(theme[mode])) {
        style[`--${token}`] = value;
    }
    style['--radius'] = `${theme.radius}rem`;
    style['--theme-font-sans'] = fonts.find((font) => font.key === theme.font_sans)?.family ?? '';
    style['--theme-font-heading'] = fonts.find((font) => font.key === theme.font_heading)?.family ?? '';
    style.fontFamily = 'var(--theme-font-sans)';

    return style;
}
