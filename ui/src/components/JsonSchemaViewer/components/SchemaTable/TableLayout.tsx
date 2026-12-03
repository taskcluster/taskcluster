import type { ReactNode } from 'react';
import Box from '@mui/material/Box';
import { styled } from '@mui/material/styles';

const Cell = styled('div')(({ theme }) => ({
  width: '50%',
  minWidth: 0,
  boxSizing: 'border-box',
  borderTop: `${theme.spacing(0.125)} solid ${theme.palette.divider}`,
  overflowX: 'auto',
}));

export function TableRow({
  left,
  right,
}: {
  left: ReactNode;
  right: ReactNode;
}) {
  return (
    <Box role="row" sx={{ display: 'flex' }}>
      <Cell role="rowheader" sx={{ pl: 1 }}>
        {left}
      </Cell>
      <Cell role="cell">{right}</Cell>
    </Box>
  );
}

export default function TableLayout({ children }: { children: ReactNode }) {
  return (
    <Box role="table" sx={{ bgcolor: 'background.paper' }}>
      {children}
    </Box>
  );
}
