import { describe, expect, it } from 'vitest';
import formatBytes from './formatBytes';

describe('formatBytes', () => {
  it('formats bytes', () => {
    expect(formatBytes(0)).toBe('0 B');
    expect(formatBytes(1)).toBe('1 B');
    expect(formatBytes(512)).toBe('512 B');
    expect(formatBytes(999)).toBe('999 B');
  });

  it('formats kilobytes', () => {
    expect(formatBytes(1000)).toBe('1 kB');
    expect(formatBytes(1500)).toBe('1.5 kB');
  });

  it('formats megabytes', () => {
    expect(formatBytes(1_000_000)).toBe('1 MB');
    expect(formatBytes(2_500_000)).toBe('2.5 MB');
  });

  it('formats gigabytes and larger', () => {
    expect(formatBytes(1e9)).toBe('1 GB');
    expect(formatBytes(1e12)).toBe('1 TB');
    expect(formatBytes(1e15)).toBe('1 PB');
  });

  it('drops fractional digit when value is large', () => {
    expect(formatBytes(150_543)).toBe('151 kB');
  });

  it('moves to the next unit when rounding reaches 1000', () => {
    expect(formatBytes(999_499)).toBe('999 kB');
    expect(formatBytes(999_500)).toBe('1 MB');
    expect(formatBytes(999_999)).toBe('1 MB');
    expect(formatBytes(999_999_999)).toBe('1 GB');
  });
});
