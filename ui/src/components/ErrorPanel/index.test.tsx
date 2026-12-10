import { fireEvent, screen } from '@testing-library/react';
import { describe, expect, it } from 'vitest';
import renderWithTheme from '../../utils/renderWithTheme';
import ErrorPanel, { type ErrorPanelProps } from '.';

function renderPanel(props: ErrorPanelProps) {
  const { container, rerender } = renderWithTheme(<ErrorPanel {...props} />);

  return {
    container,
    rerender: (newProps: ErrorPanelProps) =>
      rerender(<ErrorPanel {...newProps} />),
  };
}

describe('ErrorPanel', () => {
  it('renders strings and errors as markdown', () => {
    const { rerender } = renderPanel({ error: 'Missing `scope`' });
    expect(screen.getByText('scope').tagName).toBe('CODE');

    rerender({ error: new Error('Something **failed**') });
    expect(screen.getByText('failed').tagName).toBe('STRONG');
  });

  it('hides the panel until the error changes when dismissed', () => {
    const error = new Error('first');
    const { container, rerender } = renderPanel({ error });
    fireEvent.click(screen.getByRole('button', { name: 'Close' }));
    expect(container.innerHTML).toBe('');

    rerender({ error });
    expect(container.innerHTML).toBe('');

    rerender({ error: new Error('second') });
    expect(screen.getByText('second')).toBeTruthy();
  });

  it('cannot be dismissed when not dismissible', () => {
    renderPanel({ error: 'oopsie', dismissible: false });

    expect(screen.getByText('oopsie')).toBeTruthy();
    expect(screen.queryByRole('button')).toBeNull();
  });
});
