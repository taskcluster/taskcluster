import React from 'react';
import { act, screen } from '@testing-library/react';
import render from '../../../utils/renderWithTheme';
import { MemoryRouter } from 'react-router-dom';
import { HelmetProvider } from 'react-helmet-async';
import ViewClientAuditHistory from './index';

vi.mock('../../../utils/client', () => ({
  getClientAuditHistory: vi.fn().mockResolvedValue({
    auditHistory: [
      {
        actionType: 'updated',
        entityType: 'role',
        entityId: 'project:example ',
        created: '2026-01-01T00:00:00.000Z',
      },
    ],
  }),
}));

it('marks padding in the entity ID', async () => {
  render(
    <HelmetProvider>
      <MemoryRouter keyLength={0}>
        <ViewClientAuditHistory
          match={{ params: { clientId: 'static/example' } }}
        />
      </MemoryRouter>
    </HelmetProvider>
  );

  await act(async () => {});

  const cell = screen.getByText('project:example', { exact: false });

  expect(cell.textContent).toBe('project:example ');
  expect(Array.from(cell.children).map(pad => pad.textContent)).toEqual([' ']);
});
