import React from 'react';
import { fireEvent, screen } from '@testing-library/react';
import { MemoryRouter } from 'react-router-dom';
import { HelmetProvider } from 'react-helmet-async';
import render from '../../../utils/renderWithTheme';
import { TaskclusterClientContext } from '../../../utils/TaskclusterClient';
import WMViewErrors from './index';

it('hides previous pool counts when the selected range fails', async () => {
  const client = {
    listWorkerPoolErrors: vi.fn().mockResolvedValue({ workerPoolErrors: [] }),
    workerPoolErrorStats: vi
      .fn()
      .mockResolvedValueOnce({
        totals: {
          total: 17,
          daily: {},
          hourly: {},
          title: { 'Previous error': 17 },
          code: {},
          launchConfig: {},
        },
      })
      .mockRejectedValueOnce(new Error('Invalid range')),
  };

  render(
    <HelmetProvider>
      <MemoryRouter>
        <TaskclusterClientContext.Provider value={() => client}>
          <WMViewErrors
            match={{ params: { workerPoolId: 'proj%2Fworker' } }}
            location={{ search: '' }}
          />
        </TaskclusterClientContext.Provider>
      </MemoryRouter>
    </HelmetProvider>
  );

  await screen.findByText('Previous error');
  fireEvent.change(screen.getByLabelText('From'), {
    target: { value: '2022-02-16T10:00' },
  });
  await screen.findByText(/Invalid range/);
  expect(screen.queryByText('Previous error')).toBeNull();
});
