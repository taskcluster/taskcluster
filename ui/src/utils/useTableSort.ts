import { useState, type ReactNode } from 'react';
import compare from './sort';

export interface TableSort {
  /** The `id` of the header to sort on. */
  id: string;
  direction: 'asc' | 'desc';
}

export interface TableHeader<T> {
  id: string;
  label: ReactNode;
  /**
   * The value this column sorts on. Defaults to `item[id]`, `null` if unsortable
   */
  sortValue?: ((item: T) => unknown) | null;
}

export interface TableSortProps {
  initialSort?: TableSort;
  /**
   * Makes the sort controlled (e.g. to persist it in the URL). `onSortChange`
   * is then responsible for updating `sort`
   */
  sort?: TableSort | null;
  onSortChange?: (sort: TableSort) => void;
}

const sortValueOf = <T>(header: TableHeader<T>) =>
  header.sortValue === undefined
    ? (item: T) => (item as Record<string, unknown>)[header.id]
    : header.sortValue;

export const isSortable = <T>(header: TableHeader<T>) =>
  Boolean(sortValueOf(header));

export default function useTableSort<T>(
  items: T[],
  headers: TableHeader<T>[] | undefined,
  { initialSort, sort: controlledSort, onSortChange }: TableSortProps
) {
  const [internalSort, setInternalSort] = useState(initialSort);
  const sort =
    controlledSort === undefined ? internalSort : (controlledSort ?? undefined);
  const sortHeader = headers?.find(header => header.id === sort?.id);
  const sortValue = sortHeader && sortValueOf(sortHeader);
  const sorted =
    sort && sortValue
      ? [...items].sort((a, b) => {
          const result = compare(sortValue(a), sortValue(b));

          return sort.direction === 'desc' ? -result : result;
        })
      : items;
  const toggleSort = (id: string) => {
    const next: TableSort =
      sort?.id === id
        ? { id, direction: sort.direction === 'desc' ? 'asc' : 'desc' }
        : { id, direction: 'desc' };

    if (controlledSort === undefined) {
      setInternalSort(next);
    }

    onSortChange?.(next);
  };

  return { sorted, sort, toggleSort };
}
