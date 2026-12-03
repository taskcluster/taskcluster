import { screen } from '@testing-library/react';
import { describe, expect, it } from 'vitest';
import renderWithTheme from '../../../../utils/renderWithTheme';
import HeaderWithAnchor from '.';

describe('HeaderWithAnchor', () => {
  it('renders an h1 by default', () => {
    renderWithTheme(<HeaderWithAnchor>Static Clients</HeaderWithAnchor>);

    const heading = screen.getByRole('heading', { level: 1 });
    expect(heading.id).toBe('static-clients');
    expect(heading.parentElement?.className).toContain('MuiTypography-h4');
  });

  it('renders the requested heading level', () => {
    renderWithTheme(<HeaderWithAnchor type="h3">Functions</HeaderWithAnchor>);

    const heading = screen.getByRole('heading', { level: 3 });
    expect(heading.parentElement?.className).toContain('MuiTypography-h6');
  });

  it('derives the id from nested text', () => {
    renderWithTheme(
      <HeaderWithAnchor type="h2">
        <code>putUrl</code> Upload Method
      </HeaderWithAnchor>
    );

    expect(screen.getByRole('heading').id).toBe('put-url-upload-method');
    expect(screen.getByRole('link').getAttribute('href')).toBe(
      '#put-url-upload-method'
    );
  });

  it('uses the given id for the anchor', () => {
    renderWithTheme(
      <HeaderWithAnchor id="custom">Some Title</HeaderWithAnchor>
    );

    expect(screen.getByRole('heading').id).toBe('custom');
    expect(screen.getByRole('link').getAttribute('href')).toBe('#custom');
  });
});
