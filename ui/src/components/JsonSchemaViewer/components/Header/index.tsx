import Box from '@mui/material/Box';
import Button from '@mui/material/Button';
import Typography from '@mui/material/Typography';
import Markdown from '../../../Markdown';
import type { JsonSchema } from '../../types';

export interface HeaderProps {
  schema: JsonSchema;
  sourceMode: boolean;
  toggleMode: () => void;
}

export default function Header({
  schema,
  sourceMode,
  toggleMode,
}: HeaderProps) {
  return (
    <Box
      sx={{
        bgcolor: 'background.paper',
        color: 'text.primary',
        py: 1.5,
        px: 1,
      }}>
      <Typography component="div" variant="h6">
        {schema.title && <Markdown inline>{schema.title}</Markdown>}
        <Button
          sx={{ m: 1 }}
          color="secondary"
          size="small"
          onClick={toggleMode}>
          {sourceMode ? 'hide' : 'show'} source
        </Button>
      </Typography>
      {schema.description && (
        <Typography component="div" variant="subtitle2">
          <Markdown>{schema.description}</Markdown>
        </Typography>
      )}
    </Box>
  );
}
