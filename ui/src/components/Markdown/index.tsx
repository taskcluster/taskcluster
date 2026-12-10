import { type HTMLAttributes, useMemo } from 'react';
import MarkdownIt, { type MarkdownIt as MarkdownItInstance } from 'markdown-it';
import hljs from 'highlight.js';
import { alpha, styled, type SxProps, type Theme } from '@mui/material/styles';
import 'highlight.js/styles/atom-one-dark.css';

const AUTO_LANGUAGES = [
  'bash',
  'diff',
  'dockerfile',
  'go',
  'javascript',
  'json',
  'powershell',
  'python',
  'rust',
  'shell',
  'sql',
  'typescript',
  'xml',
  'yaml',
];

const createParser = ({ html }: { html: boolean }) => {
  const md: MarkdownItInstance = new MarkdownIt({
    html,
    linkify: true,
    highlight: (code, language) => {
      let highlighted: string;

      if (!language) {
        highlighted = hljs.highlightAuto(code, AUTO_LANGUAGES).value;
      } else if (hljs.getLanguage(language)) {
        highlighted = hljs.highlight(code, {
          language,
          ignoreIllegals: true,
        }).value;
      } else {
        highlighted = md.utils.escapeHtml(code);
      }

      return `<pre><code class="hljs">${highlighted}</code></pre>`;
    },
  });

  md.renderer.rules.code_block = (tokens, idx) =>
    `<pre><code class="hljs">${md.utils.escapeHtml(tokens[idx].content)}</code></pre>\n`;
  md.renderer.rules.link_open = (tokens, idx, options, _env, self) => {
    tokens[idx].attrSet('target', '_blank');
    tokens[idx].attrSet('rel', 'noopener noreferrer');

    return self.renderToken(tokens, idx, options);
  };

  return md;
};

const markdown = createParser({ html: false });
const markdownHtml = createParser({ html: true });

const Root = styled('span')(({ theme }) => ({
  fontFamily: theme.typography.fontFamily,
  fontSize: '1em',
  color: theme.palette.text.primary,
  '& > p': {
    margin: 0,
  },
  '& pre': {
    margin: `${theme.spacing(3)} 0`,
    padding: '12px 18px',
    borderRadius: 3,
    overflow: 'auto',
  },
  '& code': {
    display: 'inline-block',
    lineHeight: 1.6,
    fontFamily: 'Consolas, "Liberation Mono", Menlo, Courier, monospace',
    padding: '3px 6px',
    fontSize: '0.875em',
  },
  '& h1': {
    ...theme.typography.h3,
    color: theme.palette.text.secondary,
    margin: '0.7em 0',
  },
  '& h2': {
    ...theme.typography.h4,
    color: theme.palette.text.secondary,
    margin: '1em 0 0.7em',
  },
  '& h3': {
    ...theme.typography.h5,
    color: theme.palette.text.secondary,
    margin: '1em 0 0.7em',
  },
  '& h4': {
    ...theme.typography.h6,
    color: theme.palette.text.secondary,
    margin: '1em 0 0.7em',
  },
  '& p, & ul, & ol': {
    lineHeight: 1.6,
  },
  '& h1 code, & h2 code, & h3 code, & h4 code': {
    fontSize: 'inherit',
    lineHeight: 'inherit',
    wordBreak: 'break-word',
  },
  '& table': {
    width: '100%',
    display: 'block',
    overflowX: 'auto',
    overflowY: 'hidden',
    borderCollapse: 'collapse',
    borderSpacing: 0,
  },
  '& thead': {
    fontSize: '0.875em',
    fontWeight: theme.typography.fontWeightMedium,
    color: theme.palette.text.secondary,
  },
  '& tbody': {
    fontSize: '0.875em',
    lineHeight: 1.5,
    color: theme.palette.text.primary,
  },
  '& td': {
    borderBottom: `1px solid ${theme.palette.divider}`,
    padding: theme.spacing(1, 2, 1, 1),
    textAlign: 'left',
  },
  '& td:last-child': {
    paddingRight: theme.spacing(3),
  },
  '& td code': {
    fontSize: '.8125em',
    lineHeight: 1.6,
  },
  '& th': {
    whiteSpace: 'pre',
    borderBottom: `1px solid ${theme.palette.divider}`,
    fontWeight: theme.typography.fontWeightMedium,
    padding: theme.spacing(0, 2, 0, 1),
    textAlign: 'left',
  },
  '& th:last-child': {
    paddingRight: theme.spacing(3),
  },
  '& tr': {
    height: 48,
  },
  '& thead tr': {
    height: 64,
  },
  '& strong': {
    fontWeight: theme.typography.fontWeightMedium,
  },
  '& blockquote': {
    borderLeft: `5px solid ${theme.palette.text.hint}`,
    padding: theme.spacing(0.5, 3),
    margin: `${theme.spacing(3)} 0`,
  },
  '& img': {
    maxWidth: '100%',
  },
  '& a': {
    color: 'inherit',
    ...theme.mixins.link,
  },
  '& :not(pre) > code': {
    backgroundColor:
      theme.palette.mode === 'dark' ? alpha('#fff', 0.1) : alpha('#000', 0.1),
  },
}));

export interface MarkdownProps
  extends Omit<
    HTMLAttributes<HTMLSpanElement>,
    'children' | 'dangerouslySetInnerHTML'
  > {
  /** The content to render as Markdown. */
  children: string;
  /** Render raw HTML in the content. Only use with trusted content. */
  allowHtml?: boolean;
  /** Render inline elements only. */
  inline?: boolean;
  sx?: SxProps<Theme>;
}

/**
 * Render Markdown, with syntax-highlighted code blocks.
 */
export default function Markdown({
  children,
  allowHtml = false,
  inline = false,
  ...props
}: MarkdownProps) {
  const html = useMemo(() => {
    const md = allowHtml ? markdownHtml : markdown;

    return inline ? md.renderInline(children) : md.render(children);
  }, [children, allowHtml, inline]);

  return (
    <Root
      {...props}
      // biome-ignore lint/security/noDangerouslySetInnerHtml: markdown-it output (sanitized unless allowHtml)
      dangerouslySetInnerHTML={{ __html: html }}
    />
  );
}
