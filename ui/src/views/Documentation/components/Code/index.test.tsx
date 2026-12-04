import { render } from '@testing-library/react';
import { describe, expect, it } from 'vitest';
import { SiteSpecificContext } from '../../../../components/SiteSpecific';
import { substituteSiteSpecific } from '../../../../utils/siteSpecific';
import Code from '.';

describe('Code', () => {
  it('leaves placeholders alone outside a SiteSpecific card', () => {
    const { container } = render(<Code>%root_url%</Code>);

    expect(container.textContent).toBe('%root_url%');
  });

  it('substitutes placeholders inside a SiteSpecific card', () => {
    const { container } = render(
      <SiteSpecificContext.Provider
        value={text =>
          substituteSiteSpecific(text, { root_url: 'https://tc.example.com' })
        }>
        <Code>%root_url%</Code>
      </SiteSpecificContext.Provider>
    );

    expect(container.textContent).toBe('https://tc.example.com');
  });
});
