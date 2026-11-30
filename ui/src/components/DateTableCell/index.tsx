import Box from '@mui/material/Box';
import TableCell from '@mui/material/TableCell';
import CheckIcon from 'mdi-react/CheckIcon';
import ContentCopyIcon from 'mdi-react/ContentCopyIcon';
import useCopyToClipboard from '../../utils/useCopyToClipboard';
import DateDistance from '../DateDistance';
import TableCellItem from '../TableCellItem';

export interface DateTableCellProps {
  /** An ISO 8601 date. */
  date?: string | null;
}

export default function DateTableCell({ date }: DateTableCellProps) {
  const { isCopy, copy } = useCopyToClipboard();

  if (!date) {
    return (
      <TableCell>
        <em>n/a</em>
      </TableCell>
    );
  }

  return (
    <TableCell>
      <TableCellItem
        title={`${date} (${isCopy ? 'Copied!' : 'Copy'})`}
        onClick={() => copy(date)}>
        <DateDistance from={date} />
        <Box component="span" sx={{ display: 'flex', ml: 1 }}>
          {isCopy ? <CheckIcon size={16} /> : <ContentCopyIcon size={16} />}
        </Box>
      </TableCellItem>
    </TableCell>
  );
}
