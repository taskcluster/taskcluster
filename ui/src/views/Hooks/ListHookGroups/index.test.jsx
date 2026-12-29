import React from 'react';
import { act, fireEvent } from '@testing-library/react';
import render from '../../../utils/renderWithTheme';
import { MemoryRouter } from 'react-router-dom';
import { HelmetProvider } from 'react-helmet-async';
import { TaskclusterClientContext } from '../../../utils/TaskclusterClient';
import ListHookGroups from './index';

const client = {
  listHookGroups: vi.fn().mockResolvedValue({ groups: ['hg1', 'hg2'] }),
  searchHooks: vi.fn().mockResolvedValue({
    hooks: [
      {
        hookGroupId: 'hg1',
        hookId: 'matching-hook',
        schedule: [],
        bindings: [],
      },
    ],
  }),
  listLastFires: vi.fn().mockResolvedValue({ lastFires: [] }),
};

it('should render ListHookGroupss page', async () => {
  const { asFragment } = render(
    <HelmetProvider>
      <MemoryRouter keyLength={0}>
        <TaskclusterClientContext.Provider value={() => client}>
          <ListHookGroups
            location={{ search: '?' }}
            history={{ push: vi.fn() }}
          />
        </TaskclusterClientContext.Provider>
      </MemoryRouter>
    </HelmetProvider>
  );

  await act(async () => {});

  expect(asFragment()).toMatchSnapshot();
});

it('should search hooks server-side when a search term is present', async () => {
  client.searchHooks.mockClear();

  const { asFragment } = render(
    <HelmetProvider>
      <MemoryRouter keyLength={0}>
        <TaskclusterClientContext.Provider value={() => client}>
          <ListHookGroups
            location={{ search: '?search=match' }}
            history={{ push: vi.fn() }}
          />
        </TaskclusterClientContext.Provider>
      </MemoryRouter>
    </HelmetProvider>
  );

  await act(async () => {});

  expect(client.searchHooks).toHaveBeenCalledWith({ q: 'match' });
  expect(asFragment().textContent).toContain('matching-hook');
});

it('loads more search results using the continuation token', async () => {
  client.searchHooks.mockReset();
  client.searchHooks
    .mockResolvedValueOnce({
      hooks: [
        {
          hookGroupId: 'hg1',
          hookId: 'first-hook',
          schedule: [],
          bindings: [],
        },
      ],
      continuationToken: 'next-page',
    })
    .mockResolvedValueOnce({
      hooks: [
        {
          hookGroupId: 'hg1',
          hookId: 'second-hook',
          schedule: [],
          bindings: [],
        },
      ],
    });

  const { getByText, findByText } = render(
    <HelmetProvider>
      <MemoryRouter keyLength={0}>
        <TaskclusterClientContext.Provider value={() => client}>
          <ListHookGroups
            location={{ search: '?search=match' }}
            history={{ push: vi.fn() }}
          />
        </TaskclusterClientContext.Provider>
      </MemoryRouter>
    </HelmetProvider>
  );

  await act(async () => {});
  await findByText('first-hook');
  fireEvent.click(getByText('Load More'));
  await act(async () => {});
  await findByText('second-hook');
  expect(client.searchHooks).toHaveBeenLastCalledWith({
    q: 'match',
    continuationToken: 'next-page',
  });
});
