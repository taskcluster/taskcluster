import type { ReactNode } from 'react';
import Box from '@mui/material/Box';
import { styled } from '@mui/material/styles';

export interface TableLayoutProps {
  rows: { left: ReactNode; right: ReactNode }[];
}

const Cell = styled('div')(({ theme }) => ({
  width: '50%',
  minWidth: 0,
  boxSizing: 'border-box',
  borderTop: `${theme.spacing(0.125)} solid ${theme.palette.divider}`,
  overflowX: 'auto',
}));

export default function TableLayout({ rows }: TableLayoutProps) {
  return (
    <Box role="table" sx={{ bgcolor: 'background.paper' }}>
      {rows.map(({ left, right }, i) => (
        // biome-ignore lint/suspicious/noArrayIndexKey: row order is fully determined by the input schema. Rows are never reordered or filtered between renders
        <Box role="row" key={`row-${i}`} sx={{ display: 'flex' }}>
          <Cell role="rowheader" sx={{ pl: 1 }}>
            {left}
          </Cell>
          <Cell role="cell">{right}</Cell>
        </Box>
      ))}
    </Box>
  );
}
