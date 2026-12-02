import { fireEvent, render, screen } from '@testing-library/react';
import { describe, expect, it } from 'vitest';
import UserSession from '../../auth/UserSession';
import { AuthContext, type AuthContextValue } from '../../utils/Auth';
import Button, { type ButtonProps } from '.';

function renderButton(props: Partial<ButtonProps>, signedIn = false) {
  const auth: AuthContextValue = {
    user: signedIn
      ? UserSession.create({ identityProviderId: 'manual', profile: {} })
      : null,
    getCredentials: null,
    authorize: () => {},
    unauthorize: () => {},
  };

  return render(
    <AuthContext.Provider value={auth}>
      <Button {...props}>Delete</Button>
    </AuthContext.Provider>
  );
}

describe('Button', () => {
  it('renders without a wrapper when there is no tooltip', () => {
    const { container } = renderButton({});
    const button = screen.getByRole('button', { name: 'Delete' });

    expect(button.parentElement).toBe(container);
    expect(button.hasAttribute('disabled')).toBe(false);
  });

  it('is disabled when auth is required and the user is signed out', () => {
    renderButton({ tooltip: 'Delete Role', requiresAuth: true });

    expect(
      screen
        .getByRole('button', { name: 'Delete Role (Auth Required)' })
        .hasAttribute('disabled')
    ).toBe(true);
  });

  it('is enabled when auth is required and the user is signed in', () => {
    renderButton({ tooltip: 'Delete Role', requiresAuth: true }, true);

    expect(
      screen
        .getByRole('button', { name: 'Delete Role' })
        .hasAttribute('disabled')
    ).toBe(false);
  });

  it('stays disabled explicitely disabled and signed in', () => {
    renderButton({ requiresAuth: true, disabled: true }, true);

    expect(screen.getByRole('button').hasAttribute('disabled')).toBe(true);
  });

  it('shows the tooltip on a disabled button', async () => {
    renderButton({ tooltip: 'Delete Role', requiresAuth: true });

    fireEvent.mouseOver(screen.getByRole('button').parentElement as Element);
    expect((await screen.findByRole('tooltip')).textContent).toBe(
      'Delete Role (Auth Required)'
    );
  });
});
