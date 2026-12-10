import { useState } from 'react';
import IconButton from '@mui/material/IconButton';
import Paper from '@mui/material/Paper';
import type { SxProps, Theme } from '@mui/material/styles';
import CloseIcon from 'mdi-react/CloseIcon';
import { CONTENT_MAX_WIDTH } from '../../utils/constants';
import Markdown from '../Markdown';

export interface ErrorPanelProps {
  error?: string | Error | null;
  warning?: boolean;
  /** Fix the panel in place. Only for the main site. */
  fixed?: boolean;
  /** Fix the panel in place. Only for the documentation site. */
  fixedDocs?: boolean;
  dismissible?: boolean;
  className?: string;
}

type SxStyle = Exclude<SxProps<Theme>, readonly unknown[]>;

const fixedSx: SxStyle = theme => ({
  fontSize: theme.typography.body1.fontSize,
  position: 'fixed',
  zIndex: theme.zIndex.drawer - 1,
  width: '92%',
  maxWidth: CONTENT_MAX_WIDTH,
  overflow: 'auto',
  maxHeight: '85vh',
});
const fixedDocsSx: SxStyle = theme => ({
  width: `calc(100% - ${2 * theme.docsDrawerWidth}px - ${theme.spacing(6)})`,
  [theme.breakpoints.down('lg')]: {
    width: `calc(100% - ${theme.docsDrawerWidth}px - ${theme.spacing(6)})`,
  },
  [theme.breakpoints.down('md')]: {
    width: '92%',
  },
});

export default function ErrorPanel({
  error,
  warning,
  fixed,
  fixedDocs,
  dismissible = true,
  className,
}: ErrorPanelProps) {
  const [dismissed, setDismissed] = useState<ErrorPanelProps['error']>(null);

  if (!error || error === dismissed) {
    return null;
  }

  const palette = warning ? 'warning' : 'error';

  return (
    <Paper
      className={className}
      sx={[
        {
          display: 'flex',
          justifyContent: 'space-between',
          alignItems: 'flex-start',
          px: 2,
          mb: 3,
          bgcolor: `${palette}.dark`,
          color: `${palette}.contrastText`,
        },
        fixed || fixedDocs ? fixedSx : false,
        fixedDocs ? fixedDocsSx : false,
      ]}>
      <Markdown
        sx={{ minWidth: 0, overflow: 'auto', py: '9px', color: 'inherit' }}>
        {typeof error === 'string' ? error : error.message}
      </Markdown>
      {dismissible && (
        <IconButton
          aria-label="Close"
          color="inherit"
          size="large"
          onClick={() => setDismissed(error)}>
          <CloseIcon />
        </IconButton>
      )}
    </Paper>
  );
}
