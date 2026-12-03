import { screen } from '@testing-library/react';
import { describe, expect, it } from 'vitest';
import renderWithTheme from '../../../../utils/renderWithTheme';
import RightCell from './RightCell';

describe('RightCell', () => {
  it('renders the title and description as markdown', () => {
    renderWithTheme(
      <RightCell
        schema={{ title: 'A `title`', description: 'A *description*' }}
      />
    );

    expect(screen.getByText('title').tagName).toBe('CODE');
    expect(screen.getByText('description').tagName).toBe('EM');
  });

  it('renders the other keywords as chips', () => {
    const { container } = renderWithTheme(
      <RightCell
        schema={{
          type: 'object',
          properties: {},
          pattern: '^a$',
          enum: ['a', 'b'],
          default: [],
          examples: {},
        }}
      />
    );

    expect(
      [...container.querySelectorAll('.MuiChip-label')].map(c => c.textContent)
    ).toEqual(['pattern: ^a$', 'enum: a,b', 'default: [ ]', 'examples: { }']);
  });

  it('shows required names that are not properties', () => {
    const { container } = renderWithTheme(
      <RightCell
        schema={{ properties: { a: {} }, required: ['a', 'b', 'c'] }}
      />
    );

    expect(
      [...container.querySelectorAll('.MuiChip-label')].map(c => c.textContent)
    ).toEqual(['required: b, c']);
  });

  it.each([
    ['oneOf', [['a'], ['b', 'c']], 'requires exactly one of: a, b and c'],
    ['anyOf', [['a'], ['b']], 'requires at least one of: a, b'],
    ['allOf', [['a'], ['b']], 'requires all of: a, b'],
    ['not', [['a', 'b']], 'must not have all of: a, b'],
  ])('describes %s requirements', (keyword, options, label) => {
    renderWithTheme(
      <RightCell schema={{}} requirements={[{ keyword, options }]} />
    );

    expect(screen.getByText(label)).toBeTruthy();
  });

  it('describes complex keywords in a tooltip', () => {
    renderWithTheme(
      <RightCell schema={{ additionalProperties: { type: 'string' } }} />
    );

    expect(
      screen.getByLabelText(/^Additional properties must match/).textContent
    ).toBe('additionalProperties');
  });
});
