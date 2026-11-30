import React from 'react';
import { act, screen } from '@testing-library/react';
import render from '../../../utils/renderWithTheme';
import { MemoryRouter } from 'react-router-dom';
import { HelmetProvider } from 'react-helmet-async';
import ViewAuditHistory from './index';

vi.mock('../../../utils/client', () => ({
  getAuditHistory: vi.fn().mockResolvedValue({
    auditHistory: [
      {
        actionType: 'updated',
        clientId: 'static/example',
        created: '2026-01-01T00:00:00.000Z',
      },
    ],
  }),
}));

it('marks padding in the role ID in the app bar title', async () => {
  render(
    <HelmetProvider>
      <MemoryRouter keyLength={0}>
        <ViewAuditHistory
          match={{
            params: {
              entityType: 'role',
              entityId: encodeURIComponent(' project:example '),
            },
          }}
        />
      </MemoryRouter>
    </HelmetProvider>
  );

  await act(async () => {});

  const title = screen.getByRole('heading', { level: 6 });

  expect(title.textContent).toBe('Audit History -  project:example ');
  expect(
    Array.from(title.querySelectorAll('span span')).map(pad => pad.textContent)
  ).toEqual([' ', ' ']);
});
