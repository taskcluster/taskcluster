import { fireEvent, screen } from '@testing-library/react';
import copyToClipboard from 'copy-to-clipboard';
import { describe, expect, it, vi } from 'vitest';
import renderWithTheme from '../../utils/renderWithTheme';
import DateTableCell, { type DateTableCellProps } from '.';

vi.mock('copy-to-clipboard', () => ({ default: vi.fn(() => true) }));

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

  it('copies the date on click', () => {
    const date = '2026-01-01T00:00:00.000Z';

    renderCell({ date });

    const button = screen.getByRole('button');

    expect(button.getAttribute('title')).toBe(`${date} (Copy)`);
    fireEvent.click(button);
    expect(copyToClipboard).toHaveBeenCalledWith(date);
    expect(button.getAttribute('title')).toBe(`${date} (Copied!)`);
  });
});
