import { fireEvent, render, screen } from '@testing-library/react';
import { MemoryRouter, useLocation } from 'react-router-dom';
import { describe, expect, it } from 'vitest';
import UserSession from '../../auth/UserSession';
import { AuthContext, type AuthContextValue } from '../../utils/Auth';
import Button, { type ButtonProps } from '.';

function Location() {
  return <output>{useLocation().pathname}</output>;
}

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
    <MemoryRouter>
      <AuthContext.Provider value={auth}>
        <Button {...props}>Delete</Button>
        <Location />
      </AuthContext.Provider>
    </MemoryRouter>
  );
}

describe('Button', () => {
  it('renders without a wrapper when there is no tooltip', () => {
    renderButton({});
    const button = screen.getByRole('button', { name: 'Delete' });

    expect(button.parentElement?.tagName).toBe('DIV');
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

  it('renders a single link with `to`', () => {
    renderButton({ to: '/tasks' });
    const link = screen.getByRole('link', { name: 'Delete' });

    expect(link.getAttribute('href')).toBe('/tasks');
    expect(screen.queryByRole('button')).toBeNull();

    fireEvent.click(link);

    expect(screen.getByRole('status').textContent).toBe('/tasks');
  });

  it('takes a disabled link out of the tab order', () => {
    renderButton({ to: '/tasks', disabled: true });
    const link = screen.getByRole('link', { name: 'Delete' });

    expect(link.getAttribute('aria-disabled')).toBe('true');
    expect(link.getAttribute('tabindex')).toBe('-1');
  });
});
