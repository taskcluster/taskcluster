import { fireEvent, screen, waitFor } from '@testing-library/react';
import { MemoryRouter } from 'react-router-dom';
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';
import renderWithTheme from '../../../utils/renderWithTheme';
import { AuthContext } from '../../../utils/Auth';
import {
  TaskclusterClientContext,
  type TaskclusterClientFactory,
} from '../../../utils/TaskclusterClient';
import UserSession from '../../../auth/UserSession';
import CliLogin from '.';

vi.mock('../../../components/Dashboard', () => ({
  default: ({ children }: { children: React.ReactNode }) => children,
}));

const user = UserSession.create({
  identityProviderId: 'manual',
  credentials: { clientId: 'static/me', accessToken: 'secret' },
});
const otherUser = UserSession.create({
  identityProviderId: 'manual',
  credentials: { clientId: 'static/other', accessToken: 'secret' },
});
const client = {
  currentScopes: vi.fn(),
  createClient: vi.fn(),
};
const replace = vi.fn();

function cliLogin(callbackUrl: string, signedIn = user) {
  const search = new URLSearchParams([
    ['callback_url', callbackUrl],
    ['name', 'cli-abc'],
    ['description', 'Temporary client'],
    ['expires', '1 day'],
    ['scope', 'queue:create-task:*'],
    ['scope', 'auth:create-client:*'],
  ]);

  return (
    <MemoryRouter initialEntries={[`/auth/clients/create?${search}`]}>
      <AuthContext.Provider
        value={{
          user: signedIn,
          getCredentials: null,
          authorize: () => {},
          unauthorize: () => {},
        }}>
        <TaskclusterClientContext.Provider
          value={(() => client) as TaskclusterClientFactory}>
          <CliLogin />
        </TaskclusterClientContext.Provider>
      </AuthContext.Provider>
    </MemoryRouter>
  );
}

function renderCliLogin(callbackUrl: string) {
  return renderWithTheme(cliLogin(callbackUrl));
}

describe('CliLogin', () => {
  beforeEach(() => {
    client.currentScopes.mockResolvedValue({ scopes: ['queue:*'] });
    client.createClient.mockResolvedValue({ accessToken: 'new-token' });
    vi.stubGlobal('location', { ...window.location, replace });
  });

  afterEach(() => {
    vi.unstubAllGlobals();
    vi.clearAllMocks();
  });

  it('only offers the requested scopes the user has', async () => {
    renderCliLogin('http://localhost:1234');

    expect(await screen.findByText('static/me/cli-abc')).toBeTruthy();
    expect(screen.getByText('http://localhost:1234')).toBeTruthy();
    expect(screen.getByDisplayValue('queue:create-task:*')).toBeTruthy();
    expect(screen.queryByDisplayValue(/auth:create-client/)).toBeNull();
  });

  it('warns about the requested scopes the user does not have', async () => {
    renderCliLogin('http://localhost:1234');

    expect(
      await screen.findByText(
        'The requested scopes were narrowed down to the ones you have. These were dropped or reduced:'
      )
    ).toBeTruthy();
    expect(screen.getByText('auth:create-client:*')).toBeTruthy();
  });

  it('creates the client and sends its credentials to the callback', async () => {
    renderCliLogin('http://localhost:1234');
    fireEvent.click(await screen.findByRole('button', { name: 'Allow' }));

    await waitFor(() =>
      expect(replace).toHaveBeenCalledWith(
        'http://localhost:1234/?clientId=static%2Fme%2Fcli-abc&accessToken=new-token'
      )
    );
    expect(client.createClient).toHaveBeenCalledWith('static/me/cli-abc', {
      description: 'Temporary client',
      expires: expect.any(Date),
      scopes: ['queue:create-task:*'],
      deleteOnExpiration: true,
    });
  });

  it('uses the edited client ID', async () => {
    renderCliLogin('http://localhost:1234');
    fireEvent.change(await screen.findByLabelText('Client ID'), {
      target: { value: 'project/me/cli' },
    });
    fireEvent.click(screen.getByRole('button', { name: 'Allow' }));

    await waitFor(() =>
      expect(replace).toHaveBeenCalledWith(
        'http://localhost:1234/?clientId=project%2Fme%2Fcli&accessToken=new-token'
      )
    );
    expect(client.createClient).toHaveBeenCalledWith(
      'project/me/cli',
      expect.anything()
    );
  });

  it('can keep the client after it expires', async () => {
    renderCliLogin('http://localhost:1234');
    fireEvent.click(await screen.findByLabelText('Delete on expiration'));
    fireEvent.click(screen.getByRole('button', { name: 'Allow' }));

    await waitFor(() => expect(replace).toHaveBeenCalled());
    expect(client.createClient).toHaveBeenCalledWith(
      'static/me/cli-abc',
      expect.objectContaining({ deleteOnExpiration: false })
    );
  });

  it('blocks expiry dates in the past', async () => {
    renderCliLogin('http://localhost:1234');
    fireEvent.change(await screen.findByLabelText('Expires'), {
      target: { value: '2000-01-01T00:00' },
    });

    expect(screen.getByText('expiry is in the past')).toBeTruthy();
    expect(
      (screen.getByRole('button', { name: 'Allow' }) as HTMLButtonElement)
        .disabled
    ).toBe(true);
  });

  it('sends each scope once, stripping empty ones', async () => {
    renderCliLogin('http://localhost:1234');
    fireEvent.change(await screen.findByLabelText('Scopes'), {
      target: { value: 'queue:create-task:*\n\n  \nqueue:create-task:*\n' },
    });
    fireEvent.click(screen.getByRole('button', { name: 'Allow' }));

    await waitFor(() => expect(replace).toHaveBeenCalled());
    expect(client.createClient).toHaveBeenCalledWith(
      'static/me/cli-abc',
      expect.objectContaining({ scopes: ['queue:create-task:*'] })
    );
    expect(screen.getByText(/^1 scope,/)).toBeTruthy();
  });

  it('keeps the callback query and encodes the credentials', async () => {
    renderCliLogin('http://localhost:1234/done?session=1');
    fireEvent.change(await screen.findByLabelText('Client ID'), {
      target: { value: 'project/a+b' },
    });
    fireEvent.click(screen.getByRole('button', { name: 'Allow' }));

    await waitFor(() =>
      expect(replace).toHaveBeenCalledWith(
        'http://localhost:1234/done?session=1&clientId=project%2Fa%2Bb&accessToken=new-token'
      )
    );
  });

  it('starts over when another user signs in', async () => {
    const { rerender } = renderCliLogin('http://localhost:1234');

    expect(await screen.findByText('static/me/cli-abc')).toBeTruthy();
    client.currentScopes.mockResolvedValue({ scopes: ['hooks:*'] });
    rerender(cliLogin('http://localhost:1234', otherUser));

    expect(await screen.findByText('static/other/cli-abc')).toBeTruthy();
    expect(screen.queryByText('static/me/cli-abc')).toBeNull();
    expect(screen.getByText(/^No scopes,/)).toBeTruthy();
  });

  it('creates nothing when cancelled', async () => {
    renderCliLogin('http://localhost:1234');
    fireEvent.click(await screen.findByRole('button', { name: 'Cancel' }));

    expect(screen.getByText('Sign-in cancelled')).toBeTruthy();
    expect(client.createClient).not.toHaveBeenCalled();
    expect(replace).not.toHaveBeenCalled();
  });

  it('refuses callbacks that are not on localhost', () => {
    renderCliLogin('https://example.com');

    expect(document.body.textContent).toContain(
      'Callback URL https://example.com is not allowed.'
    );
    expect(screen.queryByRole('button', { name: 'Allow' })).toBeNull();
    expect(client.currentScopes).not.toHaveBeenCalled();
  });
});
