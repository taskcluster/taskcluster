import { fireEvent, screen, within } from '@testing-library/react';
import { MemoryRouter, useLocation } from 'react-router-dom';
import { describe, expect, it } from 'vitest';
import renderWithTheme from '../../utils/renderWithTheme';
import WorkerTable, { type WorkerTask } from '.';

const tasks: WorkerTask[] = [
  {
    taskId: 'aaa',
    runId: 0,
    state: 'completed',
    started: '2026-01-01T00:00:00.000Z',
    resolved: '2026-01-01T01:00:00.000Z',
    name: 'first',
  },
  {
    taskId: 'bbb',
    runId: 1,
    state: 'running',
    started: '2026-01-02T00:00:00.000Z',
    name: 'second',
  },
];

function LocationProbe({ onSearch }: { onSearch: (search: string) => void }) {
  onSearch(useLocation().search);

  return null;
}

function renderTable(search = '', rows = tasks) {
  let currentSearch = '';

  renderWithTheme(
    <MemoryRouter initialEntries={[`/worker${search}`]}>
      <WorkerTable tasks={rows} />
      <LocationProbe
        onSearch={s => {
          currentSearch = s;
        }}
      />
    </MemoryRouter>
  );

  return () => currentSearch;
}

const taskIds = () =>
  screen
    .getAllByRole('row')
    .slice(1)
    .map(row => within(row).getAllByRole('cell')[2].textContent);

describe('WorkerTable', () => {
  it('sorts by most recently started by default', () => {
    renderTable();
    expect(taskIds()).toEqual(['bbb', 'aaa']);
  });

  it('falls back to the default sort on invalid query params', () => {
    renderTable('?sortBy=nope&sortDirection=asc');
    expect(taskIds()).toEqual(['bbb', 'aaa']);
  });

  it('reads the sort from the query', () => {
    renderTable('?sortBy=started&sortDirection=asc');
    expect(taskIds()).toEqual(['aaa', 'bbb']);
  });

  it('stores the sort in the query, keeping other params', () => {
    const getSearch = renderTable('?foo=bar');
    fireEvent.click(screen.getByText('Task ID'));

    expect(getSearch()).toBe('?foo=bar&sortBy=taskId&sortDirection=desc');
    expect(taskIds()).toEqual(['bbb', 'aaa']);
  });

  it('links names to the run with the full name as title', () => {
    renderTable();
    expect(screen.getByTitle('first').getAttribute('href')).toBe(
      '/tasks/aaa/runs/0'
    );
  });

  it('renders tasks without a name', () => {
    renderTable('', [...tasks, { taskId: 'ccc', runId: 0 }]);
    const row = screen.getByText('ccc').closest('tr') as HTMLElement;
    expect(within(row).getAllByRole('cell')[1].textContent).toBe('n/a');
    expect(taskIds()).toEqual(['bbb', 'aaa', 'ccc']);
  });
});
