import { render, screen } from '@testing-library/react';
import { MemoryRouter } from 'react-router-dom';
import { describe, expect, it } from 'vitest';
import { AuthContext, type AuthContextValue } from '../../utils/Auth';
import Fab, { type FabProps } from '.';

const signedOut: AuthContextValue = {
  user: null,
  getCredentials: null,
  authorize: () => {},
  unauthorize: () => {},
};

function renderFab(props: FabProps) {
  return render(
    <MemoryRouter>
      <AuthContext.Provider value={signedOut}>
        <Fab {...props}>
          <svg />
        </Fab>
      </AuthContext.Provider>
    </MemoryRouter>
  );
}

describe('Fab', () => {
  it('is disabled when auth is required and the user is signed out', () => {
    renderFab({ tooltip: 'Create Role', requiresAuth: true });

    expect(
      screen
        .getByRole('button', { name: 'Create Role (Auth Required)' })
        .hasAttribute('disabled')
    ).toBe(true);
  });

  it('renders a labelled link with `to`', () => {
    renderFab({ tooltip: 'View Task', to: '/tasks/abc' });

    expect(
      screen.getByRole('link', { name: 'View Task' }).getAttribute('href')
    ).toBe('/tasks/abc');
  });
});
