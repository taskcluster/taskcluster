import React from 'react';
import { act, fireEvent, screen } from '@testing-library/react';
import render from '../../../utils/renderWithTheme';
import { MemoryRouter } from 'react-router-dom';
import { HelmetProvider } from 'react-helmet-async';
import { TaskclusterClientContext } from '../../../utils/TaskclusterClient';
import WMViewErrorCenter from './index';

const deferred = () => {
  let resolve;
  let reject;
  const promise = new Promise((res, rej) => {
    resolve = res;
    reject = rej;
  });

  return { promise, resolve, reject };
};

const statsFor = (pool = 'proj/worker', total = 3) => ({
  totals: {
    total,
    daily: { '2022-02-16': total },
    hourly: { '2022-02-17T12:00:00.000Z': total },
    workerPool: { [pool]: total },
    title: { 'Some error': total },
    code: { ERR: total },
  },
});

const renderErrorCenter = client =>
  render(
    <HelmetProvider>
      <MemoryRouter keyLength={0}>
        <TaskclusterClientContext.Provider value={() => client}>
          <WMViewErrorCenter />
        </TaskclusterClientContext.Provider>
      </MemoryRouter>
    </HelmetProvider>
  );

it('loads stats with no bounds and default labels initially', async () => {
  const client = {
    workerPoolErrorStats: vi.fn().mockResolvedValue(statsFor()),
  };

  await act(async () => {
    renderErrorCenter(client);
  });

  expect(client.workerPoolErrorStats).toHaveBeenCalledTimes(1);
  expect(client.workerPoolErrorStats).toHaveBeenCalledWith();
  expect(screen.getByText('Total errors 7d')).toBeTruthy();
  expect(screen.getByText('Last 7 days')).toBeTruthy();
  expect(
    screen.getByText('Errors by Worker Pool (retained errors)')
  ).toBeTruthy();
  expect(screen.queryByRole('button', { name: 'Clear range' })).toBeNull();
});

it('reloads with ISO bounds, shows custom labels, and keeps controls while loading', async () => {
  const fromPending = deferred();
  const client = {
    workerPoolErrorStats: vi
      .fn()
      .mockResolvedValueOnce(statsFor())
      .mockImplementationOnce(() => fromPending.promise)
      .mockResolvedValueOnce(statsFor()),
  };

  await act(async () => {
    renderErrorCenter(client);
  });

  await act(async () => {
    fireEvent.change(screen.getByLabelText('From'), {
      target: { value: '2022-02-16T10:00' },
    });
  });

  expect(client.workerPoolErrorStats).toHaveBeenLastCalledWith({
    from: '2022-02-16T09:00:00.000Z',
  });
  expect(screen.getByLabelText('From')).toBeTruthy();
  expect(screen.getByLabelText('To')).toBeTruthy();
  expect(screen.getByRole('button', { name: 'Clear range' })).toBeTruthy();

  await act(async () => {
    fromPending.resolve(statsFor());
  });

  expect(screen.getByText('Total errors (range)')).toBeTruthy();
  expect(screen.getByText('Selected range (daily)')).toBeTruthy();
  expect(
    screen.getByText('Errors by Worker Pool (selected range)')
  ).toBeTruthy();

  await act(async () => {
    fireEvent.change(screen.getByLabelText('To'), {
      target: { value: '2022-02-17T12:30' },
    });
  });

  expect(client.workerPoolErrorStats).toHaveBeenLastCalledWith({
    from: '2022-02-16T09:00:00.000Z',
    to: '2022-02-17T11:30:00.000Z',
  });
});

it('omits a cleared bound while keeping the other bound', async () => {
  const client = {
    workerPoolErrorStats: vi.fn().mockResolvedValue(statsFor()),
  };

  await act(async () => {
    renderErrorCenter(client);
  });

  await act(async () => {
    fireEvent.change(screen.getByLabelText('From'), {
      target: { value: '2022-02-16T10:00' },
    });
  });
  await act(async () => {
    fireEvent.change(screen.getByLabelText('To'), {
      target: { value: '2022-02-17T12:30' },
    });
  });
  await act(async () => {
    fireEvent.change(screen.getByLabelText('From'), {
      target: { value: '' },
    });
  });

  expect(client.workerPoolErrorStats).toHaveBeenLastCalledWith({
    to: '2022-02-17T11:30:00.000Z',
  });
  expect(
    screen.getByText('Errors by Worker Pool (selected range)')
  ).toBeTruthy();
  expect(screen.getByRole('button', { name: 'Clear range' })).toBeTruthy();
});

it('clears the range and restores the default labels and unbounded request', async () => {
  const client = {
    workerPoolErrorStats: vi.fn().mockResolvedValue(statsFor()),
  };

  await act(async () => {
    renderErrorCenter(client);
  });

  await act(async () => {
    fireEvent.change(screen.getByLabelText('From'), {
      target: { value: '2022-02-16T10:00' },
    });
  });
  expect(
    screen.getByText('Errors by Worker Pool (selected range)')
  ).toBeTruthy();

  await act(async () => {
    fireEvent.click(screen.getByRole('button', { name: 'Clear range' }));
  });

  expect(client.workerPoolErrorStats).toHaveBeenLastCalledWith();
  expect(screen.getByText('Total errors 7d')).toBeTruthy();
  expect(screen.getByText('Last 7 days')).toBeTruthy();
  expect(
    screen.getByText('Errors by Worker Pool (retained errors)')
  ).toBeTruthy();
  expect(screen.queryByRole('button', { name: 'Clear range' })).toBeNull();
});

it('ignores a stale response from an earlier range request', async () => {
  const initial = deferred();
  const earlier = deferred();
  const later = deferred();
  const client = {
    workerPoolErrorStats: vi
      .fn()
      .mockImplementationOnce(() => initial.promise)
      .mockImplementationOnce(() => earlier.promise)
      .mockImplementationOnce(() => later.promise),
  };

  await act(async () => {
    renderErrorCenter(client);
  });

  await act(async () => {
    fireEvent.change(screen.getByLabelText('From'), {
      target: { value: '2022-02-16T10:00' },
    });
  });
  await act(async () => {
    fireEvent.change(screen.getByLabelText('To'), {
      target: { value: '2022-02-17T12:30' },
    });
  });

  await act(async () => {
    later.resolve(statsFor('fresh/pool'));
  });
  expect(screen.getByText('fresh/pool')).toBeTruthy();

  await act(async () => {
    earlier.resolve(statsFor('stale/pool'));
    initial.resolve(statsFor('initial/pool'));
  });

  expect(screen.getByText('fresh/pool')).toBeTruthy();
  expect(screen.queryByText('stale/pool')).toBeNull();
  expect(screen.queryByText('initial/pool')).toBeNull();
});

it('ignores a stale error response', async () => {
  const earlier = deferred();
  const later = deferred();
  const client = {
    workerPoolErrorStats: vi
      .fn()
      .mockResolvedValueOnce(statsFor())
      .mockImplementationOnce(() => earlier.promise)
      .mockImplementationOnce(() => later.promise),
  };

  await act(async () => {
    renderErrorCenter(client);
  });

  await act(async () => {
    fireEvent.change(screen.getByLabelText('From'), {
      target: { value: '2022-02-16T10:00' },
    });
  });
  await act(async () => {
    fireEvent.change(screen.getByLabelText('To'), {
      target: { value: '2022-02-17T12:30' },
    });
  });

  await act(async () => {
    later.resolve(statsFor('fresh/pool'));
  });

  await act(async () => {
    earlier.reject(new Error('stale failure'));
  });

  expect(screen.getByText('fresh/pool')).toBeTruthy();
  expect(screen.queryByText('stale failure')).toBeNull();
});

it('does not update state after unmount', async () => {
  const pending = deferred();
  const client = {
    workerPoolErrorStats: vi.fn(() => pending.promise),
  };
  let view;

  await act(async () => {
    view = renderErrorCenter(client);
  });
  view.unmount();
  const setStateSpy = vi.spyOn(React.Component.prototype, 'setState');

  try {
    await act(async () => {
      pending.resolve(statsFor());
    });

    expect(client.workerPoolErrorStats).toHaveBeenCalledTimes(1);
    expect(setStateSpy).not.toHaveBeenCalled();
  } finally {
    setStateSpy.mockRestore();
  }
});
