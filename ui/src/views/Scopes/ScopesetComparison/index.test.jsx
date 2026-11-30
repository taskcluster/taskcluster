import React from 'react';
import { screen } from '@testing-library/react';
import { stringify } from 'qs';
import render from '../../../utils/renderWithTheme';
import { MemoryRouter } from 'react-router-dom';
import { HelmetProvider } from 'react-helmet-async';
import ScopesetComparison from './index';

vi.mock('../../../components/CodeEditor', () => ({ default: () => null }));

it('marks padding in scopes loaded from the URL', () => {
  const search = stringify({
    scopesA: [' queue:create-task:highest:proj-example/*'],
    scopesB: ['queue:create-task:highest:proj-example/*'],
  });

  render(
    <HelmetProvider>
      <MemoryRouter keyLength={0}>
        <ScopesetComparison
          location={{ search: `?${search}` }}
          history={{ push: vi.fn() }}
        />
      </MemoryRouter>
    </HelmetProvider>
  );

  const [padded, plain] = screen
    .getAllByText('queue:create-task:highest:proj-example/*', { exact: false })
    .sort((a, b) => b.textContent.length - a.textContent.length);

  expect(padded.textContent).toBe(' queue:create-task:highest:proj-example/*');
  expect(Array.from(padded.children).map(pad => pad.textContent)).toEqual([
    ' ',
  ]);
  expect(plain.textContent).toBe('queue:create-task:highest:proj-example/*');
  expect(plain.children).toHaveLength(0);
});
