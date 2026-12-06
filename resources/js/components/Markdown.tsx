import { cn } from '@/lib/utils';

const prose = [
    'min-w-0 text-sm leading-relaxed break-words text-foreground',
    '[&>:first-child]:mt-0 [&>:last-child]:mb-0',
    '[&_a]:text-primary [&_a]:underline [&_strong]:font-semibold [&_del]:text-muted-foreground',
    '[&_h1]:mt-6 [&_h1]:mb-2 [&_h1]:text-lg [&_h1]:font-semibold',
    '[&_h2]:mt-6 [&_h2]:mb-2 [&_h2]:text-base [&_h2]:font-semibold',
    '[&_h3]:mt-4 [&_h3]:mb-1 [&_h3]:font-semibold [&_h4]:mt-4 [&_h4]:mb-1 [&_h4]:font-medium',
    '[&_p]:my-3 [&_ul]:my-3 [&_ul]:list-disc [&_ul]:pl-6 [&_ol]:my-3 [&_ol]:list-decimal [&_ol]:pl-6 [&_li]:my-1',
    '[&_li>ul]:my-1 [&_li>ol]:my-1',
    '[&_blockquote]:my-3 [&_blockquote]:border-l-2 [&_blockquote]:border-border [&_blockquote]:pl-3 [&_blockquote]:text-muted-foreground',
    '[&_hr]:my-6 [&_hr]:border-border',
    '[&_code]:rounded [&_code]:bg-muted [&_code]:px-1 [&_code]:text-[0.85em]',
    '[&_pre]:my-3 [&_pre]:overflow-x-auto [&_pre]:rounded-md [&_pre]:bg-muted [&_pre]:p-3 [&_pre]:text-xs [&_pre_code]:bg-transparent [&_pre_code]:p-0',
    '[&_table]:my-3 [&_table]:block [&_table]:max-w-full [&_table]:overflow-x-auto [&_table]:border-collapse [&_table]:text-left',
    '[&_td]:border [&_td]:border-border [&_td]:px-2 [&_td]:py-1 [&_th]:border [&_th]:border-border [&_th]:bg-muted [&_th]:px-2 [&_th]:py-1 [&_th]:font-medium',
].join(' ');

/**
 * Markdown the server rendered to HTML (raw HTML and script links are stripped there), styled with
 * theme tokens so it follows the owner's theme in light and dark mode. Wide tables and code scroll
 * sideways on their own so a phone screen never scrolls the whole page.
 */
export default function Markdown({ html, className }: { html: string; className?: string }) {
    return <div className={cn(prose, className)} dangerouslySetInnerHTML={{ __html: html }} />;
}
