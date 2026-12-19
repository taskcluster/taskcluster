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
  user: null,
  getCredentials: vi.fn().mockResolvedValue(undefined),
  authorize: vi.fn(),
  unauthorize: vi.fn(),
};

const bindings = [{ exchange: 'exchange/foo/v1/thing', pattern: '#' }];

const renderPage = async () => {
  const result = render(
    <HelmetProvider>
      <MemoryRouter keyLength={0}>
        <AuthContext.Provider value={auth}>
          <PulseMessages
            location={{ search: `?${stringify({ bindings })}` }}
            history={{ replace: vi.fn() }}
          />
        </AuthContext.Provider>
      </MemoryRouter>
    </HelmetProvider>
  );

  await act(async () => {});
  return result;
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
});
