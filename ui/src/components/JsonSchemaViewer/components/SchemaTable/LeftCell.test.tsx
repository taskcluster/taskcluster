import { fireEvent, screen } from '@testing-library/react';
import { describe, expect, it, vi } from 'vitest';
import renderWithTheme from '../../../../utils/renderWithTheme';
import LeftCell from './LeftCell';

describe('LeftCell', () => {
  it('renders the name, type and required symbol', () => {
    const { container } = renderWithTheme(
      <LeftCell name="a" type="string" required depth={1} />
    );

    expect(container.textContent).toBe('a:string*');
    expect(screen.getByLabelText('Required property')).toBeTruthy();
    expect(screen.queryByRole('button')).toBeNull();
  });

  it.each([
    ['closeArray', ']'],
    ['object', '{'],
    ['oneOf', '// One of'],
    ['or', '// or'],
    [['string', 'null'], 'string,null'],
  ])('renders the %s type as %s', (type, expected) => {
    const { container } = renderWithTheme(<LeftCell type={type} depth={0} />);

    expect(container.textContent).toBe(expected);
  });

  it('shows a missing type', () => {
    renderWithTheme(<LeftCell depth={0} />);

    expect(
      screen.getByLabelText(/^Type of schema is not specified/)
    ).toBeTruthy();
  });

  it('toggles $refs', () => {
    const onToggle = vi.fn();
    const { rerender } = renderWithTheme(
      <LeftCell name="a" type="$ref" depth={0} onToggle={onToggle} />
    );
    const button = () => screen.getByRole('button', { name: 'a: $ref' });

    expect(button().getAttribute('aria-expanded')).toBe('false');
    fireEvent.click(button());
    expect(onToggle).toHaveBeenCalled();

    rerender(
      <LeftCell name="a" type="$ref" depth={0} expanded onToggle={onToggle} />
    );
    expect(button().getAttribute('aria-expanded')).toBe('true');
  });
});
