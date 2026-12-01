import { describe, expect, it } from 'vitest';
import renderWithTheme from '../../utils/renderWithTheme';
import Markdown, { type MarkdownProps } from '.';

function render(props: MarkdownProps) {
  return renderWithTheme(<Markdown {...props} />).container.firstElementChild;
}

describe('Markdown', () => {
  it('highlights code with a known language', () => {
    const root = render({ children: '```yaml\nkey: value\n```' });
    const code = root?.querySelector('pre > code.hljs');

    expect(code?.querySelector('.hljs-attr')?.textContent).toBe('key:');
  });

  it('auto-detects the language of unlabelled code', () => {
    const root = render({ children: '```\nif True:\n    give(baguette)\n```' });
    const code = root?.querySelector('pre > code.hljs');

    expect(code?.querySelector('.hljs-keyword')?.textContent).toBe('if');
    expect(code?.querySelector('.hljs-literal')?.textContent).toBe('True');
  });

  it.each([
    ['with an unknown language', '```nope\n<b>x</b>\n```'],
    ['indented', '    <b>x</b>'],
  ])('renders code %s as escaped plain text', (_, children) => {
    const code = render({ children })?.querySelector('pre > code.hljs');
    expect(code?.innerHTML).toBe('&lt;b&gt;x&lt;/b&gt;\n');
  });

  it('opens links in a new tab', () => {
    const link = render({ children: 'see https://example.com' })?.querySelector(
      'a'
    );

    expect(link?.getAttribute('href')).toBe('https://example.com');
    expect(link?.getAttribute('target')).toBe('_blank');
    expect(link?.getAttribute('rel')).toBe('noopener noreferrer');
  });

  it('does not render javascript: links', () => {
    const root = render({ children: '[x](javascript:alert(1))' });
    expect(root?.querySelector('a')).toBeNull();
  });

  it('escapes HTML unless allowHtml is set', () => {
    const children = '<em>hi</em>';

    expect(render({ children })?.querySelector('em')).toBeNull();
    expect(
      render({ children, allowHtml: true })?.querySelector('em')?.textContent
    ).toBe('hi');
  });

  it('renders only inline elements when inline is set', () => {
    const root = render({ children: 'a `b`\n\n- c', inline: true });

    expect(root?.querySelector('p, ul')).toBeNull();
    expect(root?.querySelector('code')?.textContent).toBe('b');
  });
});
