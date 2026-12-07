export const repo = 'https://github.com/Hudsonville-Digital-Foundry/Tradehall';

/** The public demo, which starts over every hour. */
export const demo = 'https://demo.tradehall.hudsonvilledigital.com';

/** A path inside the site, under the base path the site is published at. */
export function url(path = '') {
    const base = import.meta.env.BASE_URL.replace(/\/$/, '');
    return `${base}/${path.replace(/^\//, '')}`;
}
