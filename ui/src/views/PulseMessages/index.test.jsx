import React from 'react';
import { act, fireEvent, screen } from '@testing-library/react';
import render from '../../utils/renderWithTheme';
import { MemoryRouter } from 'react-router-dom';
import { HelmetProvider } from 'react-helmet-async';
import { stringify } from 'qs';
import { AuthContext } from '../../utils/Auth';
import PulseMessages from './index';

const { subscribeMock, handlersList, teardowns } = vi.hoisted(() => {
  const handlersList = [];
  const teardowns = [];
  const subscribeMock = vi.fn((_bindings, handlers) => {
    handlersList.push(handlers);
    const teardown = vi.fn();
    teardowns.push(teardown);
    return teardown;
  });
  return { subscribeMock, handlersList, teardowns };
});

vi.mock('../../utils/pulseListener', () => ({
  default: subscribeMock,
}));

vi.mock('../../utils/exchangesList', () => ({
  default: vi.fn().mockResolvedValue([]),
}));

const auth = {
  getCredentials: vi.fn().mockResolvedValue(undefined),
  authorize: vi.fn(),
  unauthorize: vi.fn(),
};

const bindings = [{ exchange: 'exchange/foo/v1/thing', pattern: '#' }];

const makeUser = (clientId, accessToken = 'token') => ({
  credentials: { clientId, accessToken },
});

const page = user => (
  <HelmetProvider>
    <MemoryRouter keyLength={0}>
      <AuthContext.Provider value={{ ...auth, user }}>
        <PulseMessages
          location={{ search: `?${stringify({ bindings })}` }}
          history={{ replace: vi.fn() }}
        />
      </AuthContext.Provider>
    </MemoryRouter>
  </HelmetProvider>
);

const renderPage = async (user = null) => {
  const result = render(page(user));

  await act(async () => {});
  return {
    ...result,
    rerenderPage: async nextUser => {
      result.rerender(page(nextUser));
      await act(async () => {});
    },
  };
};

beforeEach(() => {
  subscribeMock.mockClear();
  handlersList.length = 0;
  teardowns.length = 0;
});

describe('PulseMessages', () => {
  it('clears the error and shows listening again after a surfaced error recovers', async () => {
    await renderPage();

    fireEvent.click(screen.getByRole('button', { name: 'Start Listening' }));
    expect(subscribeMock).toHaveBeenCalledTimes(1);
    const handlers = handlersList[0];

    act(() => {
      handlers.onError(new Error('WebSocket closed unexpectedly (code 1006)'));
    });

    expect(
      screen.getByText(/WebSocket closed unexpectedly \(code 1006\)/)
    ).toBeTruthy();
    expect(
      screen.getByRole('button', { name: 'Start Listening' })
    ).toBeTruthy();

    expect(handlers.onRecovered).toEqual(expect.any(Function));
    act(() => {
      handlers.onRecovered();
    });

    expect(
      screen.queryByText(/WebSocket closed unexpectedly \(code 1006\)/)
    ).toBeNull();
    expect(screen.getByRole('button', { name: 'Stop Listening' })).toBeTruthy();
  });

  it('tears down the old subscription before starting during an outage', async () => {
    await renderPage();

    fireEvent.click(screen.getByRole('button', { name: 'Start Listening' }));
    const firstHandlers = handlersList[0];
    expect(teardowns[0]).not.toHaveBeenCalled();

    act(() => {
      firstHandlers.onError(new Error('WebSocket connection error'));
    });
    expect(
      screen.getByRole('button', { name: 'Start Listening' })
    ).toBeTruthy();

    fireEvent.click(screen.getByRole('button', { name: 'Start Listening' }));

    expect(teardowns[0]).toHaveBeenCalledTimes(1);
    expect(subscribeMock).toHaveBeenCalledTimes(2);
    expect(screen.getByRole('button', { name: 'Stop Listening' })).toBeTruthy();
    expect(screen.queryByText('WebSocket connection error')).toBeNull();
  });

  it('stays stopped after Stop during an outage', async () => {
    await renderPage();

    fireEvent.click(screen.getByRole('button', { name: 'Start Listening' }));
    fireEvent.click(screen.getByRole('button', { name: 'Stop Listening' }));

    expect(teardowns[0]).toHaveBeenCalledTimes(1);
    expect(
      screen.getByRole('button', { name: 'Start Listening' })
    ).toBeTruthy();
    expect(screen.queryByRole('button', { name: 'Stop Listening' })).toBeNull();
  });
  it('stops listening when the user signs out while listening normally', async () => {
    const { rerenderPage } = await renderPage(makeUser('client-1'));
    fireEvent.click(screen.getByRole('button', { name: 'Start Listening' }));
    expect(teardowns[0]).not.toHaveBeenCalled();

    await rerenderPage(null);

    expect(teardowns[0]).toHaveBeenCalledTimes(1);
    expect(
      screen.getByRole('button', { name: 'Start Listening' })
    ).toBeTruthy();
    expect(screen.queryByRole('button', { name: 'Stop Listening' })).toBeNull();
  });

  it('stops a reconnecting listener when the user signs out after an error', async () => {
    const { rerenderPage } = await renderPage(makeUser('client-1'));
    fireEvent.click(screen.getByRole('button', { name: 'Start Listening' }));
    const handlers = handlersList[0];
    act(() => {
      handlers.onError(new Error('WebSocket closed unexpectedly (code 1006)'));
    });
    expect(
      screen.getByRole('button', { name: 'Start Listening' })
    ).toBeTruthy();
    expect(teardowns[0]).not.toHaveBeenCalled();

    await rerenderPage(null);

    expect(teardowns[0]).toHaveBeenCalledTimes(1);
    expect(
      screen.getByRole('button', { name: 'Start Listening' })
    ).toBeTruthy();
    expect(screen.queryByRole('button', { name: 'Stop Listening' })).toBeNull();
  });

  it('stops a reconnecting listener when another user signs in after an error', async () => {
    const { rerenderPage } = await renderPage(makeUser('client-1'));
    fireEvent.click(screen.getByRole('button', { name: 'Start Listening' }));
    const handlers = handlersList[0];
    act(() => {
      handlers.onError(new Error('WebSocket connection error'));
    });

    await rerenderPage(makeUser('client-2'));

    expect(teardowns[0]).toHaveBeenCalledTimes(1);
    // A callback arriving late from the stopped listener must not restart UI.
    act(() => {
      handlers.onRecovered();
    });
    expect(
      screen.getByRole('button', { name: 'Start Listening' })
    ).toBeTruthy();
    expect(screen.queryByRole('button', { name: 'Stop Listening' })).toBeNull();
  });

  it('keeps the subscription on a credential refresh for the same client', async () => {
    const { rerenderPage } = await renderPage(
      makeUser('client-1', 'old-token')
    );
    fireEvent.click(screen.getByRole('button', { name: 'Start Listening' }));
    const handlers = handlersList[0];

    await rerenderPage(makeUser('client-1', 'new-token'));

    expect(teardowns[0]).not.toHaveBeenCalled();
    expect(screen.getByRole('button', { name: 'Stop Listening' })).toBeTruthy();

    // The same holds while an error is shown and the listener is reconnecting.
    act(() => {
      handlers.onError(new Error('WebSocket connection error'));
    });
    await rerenderPage(makeUser('client-1', 'newer-token'));
    expect(teardowns[0]).not.toHaveBeenCalled();
    expect(
      screen.getByRole('button', { name: 'Start Listening' })
    ).toBeTruthy();
  });

  it('does nothing on a user change when no subscription is active', async () => {
    const { rerenderPage } = await renderPage(makeUser('client-1'));

    await rerenderPage(null);

    expect(subscribeMock).not.toHaveBeenCalled();
    expect(teardowns).toHaveLength(0);
    expect(
      screen.getByRole('button', { name: 'Start Listening' })
    ).toBeTruthy();
  });

  it('ignores a late recovery callback after stopping on sign-out', async () => {
    const { rerenderPage } = await renderPage(makeUser('client-1'));
    fireEvent.click(screen.getByRole('button', { name: 'Start Listening' }));
    const handlers = handlersList[0];
    act(() => {
      handlers.onError(new Error('WebSocket connection error'));
    });

    await rerenderPage(null);
    expect(teardowns[0]).toHaveBeenCalledTimes(1);

    act(() => {
      handlers.onRecovered();
    });
    expect(
      screen.getByRole('button', { name: 'Start Listening' })
    ).toBeTruthy();
    expect(screen.queryByRole('button', { name: 'Stop Listening' })).toBeNull();
  });
});
