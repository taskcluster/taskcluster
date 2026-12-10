import { fireEvent, screen, waitFor } from '@testing-library/react';
import copyToClipboard from 'copy-to-clipboard';
import { describe, expect, it, vi } from 'vitest';
import renderWithTheme from '../../utils/renderWithTheme';
import DateTableCell, { type DateTableCellProps } from '.';

vi.mock('copy-to-clipboard', () => ({ default: vi.fn(async () => true) }));

function renderCell(props: DateTableCellProps) {
  return renderWithTheme(
    <table>
      <tbody>
        <tr>
          <DateTableCell {...props} />
        </tr>
      </tbody>
    </table>
  );
}

describe('DateTableCell', () => {
  it('renders n/a without a copy button when there is no date', () => {
    renderCell({ date: null });

    expect(screen.getByText('n/a')).toBeTruthy();
    expect(screen.queryByRole('button')).toBeNull();
  });

  it('copies the date on click', async () => {
    const date = '2026-01-01T00:00:00.000Z';

    renderCell({ date });

    const button = screen.getByRole('button');

    expect(button.getAttribute('title')).toBe(`${date} (Copy)`);
    fireEvent.click(button);
    expect(copyToClipboard).toHaveBeenCalledWith(date);
    await waitFor(() =>
      expect(button.getAttribute('title')).toBe(`${date} (Copied!)`)
    );
  });

  it('does not show copied when the copy fails', async () => {
    const date = '2026-01-02T00:00:00.000Z';

    vi.mocked(copyToClipboard).mockResolvedValueOnce(false);
    renderCell({ date });

    const button = screen.getByRole('button');

    fireEvent.click(button);
    expect(copyToClipboard).toHaveBeenCalledWith(date);
    await Promise.resolve();
    expect(button.getAttribute('title')).toBe(`${date} (Copy)`);
  });
});
