import React from 'react';
import { act, fireEvent, screen } from '@testing-library/react';
import render from '../../../utils/renderWithTheme';
import { MemoryRouter } from 'react-router-dom';
import { HelmetProvider } from 'react-helmet-async';
import { TaskclusterClientContext } from '../../../utils/TaskclusterClient';
import ViewHook from './index';

vi.mock('../../../utils/exchangesList', () => ({
  default: vi.fn().mockResolvedValue({}),
}));
vi.mock('../../../components/HookForm', () => ({
  default: ({ onCreateHook }) => (
    <button
      type="button"
      onClick={() =>
        onCreateHook({
          hookGroupId: 'project-test',
          hookId: 'nightly/linux',
          payload: {},
        })
      }>
      create
    </button>
  ),
}));

it('redirects to the new hook with the hook ID encoded', async () => {
  const client = { createHook: vi.fn().mockResolvedValue({}) };
  const history = { push: vi.fn() };

  await act(async () => {
    render(
      <HelmetProvider>
        <MemoryRouter keyLength={0}>
          <TaskclusterClientContext.Provider value={() => client}>
            <ViewHook isNewHook history={history} match={{ params: {} }} />
          </TaskclusterClientContext.Provider>
        </MemoryRouter>
      </HelmetProvider>
    );
  });

  await act(async () => {
    fireEvent.click(screen.getByText('create'));
  });

  expect(client.createHook).toHaveBeenCalledWith(
    'project-test',
    'nightly/linux',
    {}
  );
  expect(history.push).toHaveBeenCalledWith(
    '/hooks/project-test/nightly%2Flinux'
  );
});
