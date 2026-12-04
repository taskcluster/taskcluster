import { expect, it, vi } from 'vitest';
import render from '../../utils/renderWithTheme';
import AuthConsent from '.';

it('should render AuthConsent page', () => {
  const { asFragment } = render(
    <AuthConsent
      transactionID="transactionID"
      registeredClientId="registeredClientId"
      clientId="clientId"
      onExpirationChange={vi.fn()}
      onInputChange={vi.fn()}
      onScopesChange={vi.fn()}
      formData={{
        expires: new Date('2022-02-02'),
        description: 'description',
        scopes: ['scopes'],
      }}
    />
  );

  expect(asFragment()).toMatchSnapshot();
});
