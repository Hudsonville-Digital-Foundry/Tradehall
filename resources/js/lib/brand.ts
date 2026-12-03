/** CSS that sets the accent colour, and a readable text colour to put on it. */
export function brandStyle(color: string | undefined): string {
    if (!color || !/^#[0-9a-f]{3}([0-9a-f]{3})?$/i.test(color)) {
        return '';
    }

    return `:root{--brand:${color};--brand-contrast:${contrastingText(color)}}`;
}

export function contrastingText(hex: string): string {
    const value = hex.replace('#', '');
    const full =
        value.length === 3
            ? value
                  .split('')
                  .map((digit) => digit + digit)
                  .join('')
            : value;
    const [r, g, b] = [0, 2, 4].map((start) => {
        const channel = parseInt(full.slice(start, start + 2), 16) / 255;

        return channel <= 0.03928 ? channel / 12.92 : ((channel + 0.055) / 1.055) ** 2.4;
    });
    const luminance = 0.2126 * r + 0.7152 * g + 0.0722 * b;

    // White text needs 4.5:1 against the colour; otherwise near-black reads better...
    return 1.05 / (luminance + 0.05) >= 4.5 ? '#ffffff' : '#1c1917';
}
