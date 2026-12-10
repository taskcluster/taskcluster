import { fireEvent, screen } from '@testing-library/react';
import { MemoryRouter, useHistory, useLocation } from 'react-router-dom';
import { describe, expect, it } from 'vitest';
import renderWithTheme from '../../../utils/renderWithTheme';
import Changelog from '.';

let probe = { search: '', historyLength: 0 };

function LocationProbe() {
  probe = { search: useLocation().search, historyLength: useHistory().length };

  return null;
}

function renderChangelog(search: string) {
  renderWithTheme(
    <MemoryRouter initialEntries={[`/docs/changelog${search}`]}>
      <Changelog />
      <LocationProbe />
    </MemoryRouter>
  );
}

const sectionVersions = () =>
  screen
    .queryAllByRole('heading', { level: 1 })
    .map(heading => heading.querySelector('button')?.textContent);

describe('Changelog', () => {
  it('shows the sections matching the URL filters', () => {
    renderChangelog('?version=v44.19.0&audience=general');

    expect(sectionVersions()).toEqual(['v44.19.0']);
  });

  it('updates the URL without adding history entries', () => {
    renderChangelog('?version=v44.19.0');

    const { historyLength } = probe;

    fireEvent.change(screen.getByLabelText('Search for a keyword'), {
      target: { value: 'RELEASE FAILED' },
    });

    expect(probe.search).toBe('?version=v44.19.0&q=RELEASE+FAILED');
    expect(probe.historyLength).toBe(historyLength);
    expect(sectionVersions()).toEqual(['v44.19.0']);
  });

  it('toggles the version filter from a section heading', () => {
    renderChangelog('?version=v44.19.0&audience=general');

    fireEvent.click(screen.getByRole('button', { name: 'v44.19.0' }));

    expect(probe.search).toBe('?audience=general');
    expect(sectionVersions().length).toBeGreaterThan(1);
  });
});
