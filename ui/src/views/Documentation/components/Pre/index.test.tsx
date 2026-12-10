import { describe, expect, it } from 'vitest';
import { SiteSpecificContext } from '../../../../components/SiteSpecific';
import renderWithTheme from '../../../../utils/renderWithTheme';
import { substituteSiteSpecific } from '../../../../utils/siteSpecific';
import Pre from '.';

describe('Pre', () => {
  it('highlights a block with a known language', () => {
    const { container } = renderWithTheme(
      <Pre>
        <code className="language-yaml">{'key: value\n'}</code>
      </Pre>
    );

    expect(container.querySelector('.hljs-attr')?.textContent).toBe('key:');
  });

  it.each(['language-nope', undefined])(
    'renders className=%s as plain text',
    className => {
      const { container } = renderWithTheme(
        <Pre>
          <code className={className}>{'key: value\n'}</code>
        </Pre>
      );

      expect(container.querySelector('[class*="hljs-"]')).toBeNull();
      expect(container.textContent).toBe('key: value\n');
    }
  );

  it('substitutes placeholders that highlighting would split', () => {
    const { container } = renderWithTheme(
      <SiteSpecificContext.Provider
        value={text =>
          substituteSiteSpecific(text, { root_url: 'https://tc.example.com' })
        }>
        <Pre>
          <code className="language-sql">{'SELECT %root_url%'}</code>
        </Pre>
      </SiteSpecificContext.Provider>
    );

    expect(container.textContent).toBe('SELECT https://tc.example.com');
  });
});
