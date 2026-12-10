import { expect, it, vi } from 'vitest';
import { act, renderHook } from '@testing-library/react';
import useTableSort, { isSortable, type TableHeader } from './useTableSort';

interface Item {
  name: string;
  size: number;
  meta: { rank: number };
}

const items: Item[] = [
  { name: 'b', size: 10, meta: { rank: 2 } },
  { name: 'a', size: 2, meta: { rank: 3 } },
  { name: 'c', size: 1, meta: { rank: 1 } },
];
const headers: TableHeader<Item>[] = [
  { id: 'name', label: 'Name' },
  { id: 'size', label: 'Size' },
  { id: 'rank', label: 'Rank', sortValue: item => item.meta.rank },
  { id: 'actions', label: '', sortValue: null },
];
const names = (sorted: Item[]) => sorted.map(item => item.name);

it('keeps the items as is without a sort', () => {
  const { result } = renderHook(() => useTableSort(items, headers, {}));
  expect(result.current.sorted).toBe(items);
});

it('sorts on item[id] by default and on sortValue when given', () => {
  const { result } = renderHook(() =>
    useTableSort(items, headers, {
      initialSort: { id: 'size', direction: 'asc' },
    })
  );
  expect(names(result.current.sorted)).toEqual(['c', 'a', 'b']);

  act(() => result.current.toggleSort('rank'));
  expect(result.current.sort).toEqual({ id: 'rank', direction: 'desc' });
  expect(names(result.current.sorted)).toEqual(['a', 'b', 'c']);

  act(() => result.current.toggleSort('rank'));
  expect(result.current.sort).toEqual({ id: 'rank', direction: 'asc' });
  expect(names(result.current.sorted)).toEqual(['c', 'b', 'a']);
});

it('only marks headers with a null sortValue as unsortable', () => {
  expect(headers.map(isSortable)).toEqual([true, true, true, false]);
});

it('lets onSortChange control sort', () => {
  const onSortChange = vi.fn();
  const { result } = renderHook(() =>
    useTableSort(items, headers, {
      sort: { id: 'name', direction: 'asc' },
      onSortChange,
    })
  );

  act(() => result.current.toggleSort('name'));
  expect(onSortChange).toHaveBeenCalledWith({ id: 'name', direction: 'desc' });
  expect(result.current.sort).toEqual({ id: 'name', direction: 'asc' });
  expect(names(result.current.sorted)).toEqual(['a', 'b', 'c']);
});
