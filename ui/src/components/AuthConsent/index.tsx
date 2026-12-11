import type { ChangeEvent, ReactNode } from 'react';
import { addYears, isPast, isValid } from 'date-fns';
import Box from '@mui/material/Box';
import Card from '@mui/material/Card';
import CardActions from '@mui/material/CardActions';
import CardContent from '@mui/material/CardContent';
import CardHeader from '@mui/material/CardHeader';
import Divider from '@mui/material/Divider';
import FormControlLabel from '@mui/material/FormControlLabel';
import Stack from '@mui/material/Stack';
import Switch from '@mui/material/Switch';
import Typography from '@mui/material/Typography';
import Alert from '@mui/material/Alert';
import Accordion from '@mui/material/Accordion';
import AccordionSummary from '@mui/material/AccordionSummary';
import AccordionDetails from '@mui/material/AccordionDetails';
import TextField from '@mui/material/TextField';
import type { SxProps, Theme } from '@mui/material/styles';
import ExpandMoreIcon from 'mdi-react/ExpandMoreIcon';
import DateDistance from '../DateDistance';
import DatePicker, { type DatePickerProps } from '../DatePicker';
import WhitespaceHighlight from '../WhitespaceHighlight';
import logo from '../../images/brandLogo.png';

export interface AuthConsentFormData {
  expires: DatePickerProps['value'];
  description: string;
  scopes: string[];
}

export interface AuthConsentProps {
  requester: string;
  requesterDetail?: ReactNode;
  clientId: string;
  onExpirationChange: DatePickerProps['onChange'];
  onInputChange: (event: ChangeEvent<HTMLInputElement>) => void;
  onScopesChange: (scopes: string[]) => void;
  onClientIdChange?: (clientId: string) => void;
  deleteOnExpiration?: boolean;
  onDeleteOnExpirationChange?: (deleteOnExpiration: boolean) => void;
  missingScopes?: string[];
  actions: ReactNode;
  formData: AuthConsentFormData;
}

const monospace = 'Consolas, "Liberation Mono", Menlo, Courier, monospace';

const scopeListSx: SxProps<Theme> = {
  m: 0,
  mt: 1,
  py: 1,
  px: 1.5,
  listStyle: 'none',
  maxHeight: 250,
  overflow: 'auto',
  border: 1,
  borderColor: 'divider',
  borderRadius: 1,
  fontFamily: monospace,
  fontSize: '0.875rem',
  lineHeight: 1.8,
  whiteSpace: 'pre',
};

function ScopeList({ scopes }: { scopes: string[] }) {
  return (
    <Box component="ul" sx={scopeListSx}>
      {scopes.map(scope => (
        <li key={scope}>
          <WhitespaceHighlight text={scope} />
        </li>
      ))}
    </Box>
  );
}

function toExpiryDate(expires: AuthConsentFormData['expires']) {
  const date = expires ? new Date(expires) : null;
  return date && isValid(date) ? date : null;
}

export function isValidExpiry(expires: AuthConsentFormData['expires']) {
  const date = toExpiryDate(expires);
  return date !== null && !isPast(date);
}

export function cleanScopes(scopes: string[]) {
  return [...new Set(scopes.filter(scope => scope.trim()))];
}

function scopeCount(count: number) {
  if (count === 0) {
    return 'No scopes';
  }

  return count === 1 ? '1 scope' : `${count} scopes`;
}

export default function AuthConsent({
  requester,
  requesterDetail,
  clientId,
  onExpirationChange,
  onInputChange,
  onScopesChange,
  onClientIdChange,
  deleteOnExpiration = true,
  onDeleteOnExpirationChange,
  missingScopes = [],
  actions,
  formData: { expires, description, scopes },
}: AuthConsentProps) {
  const grantedScopes = cleanScopes(scopes);
  const expiryDate = toExpiryDate(expires);

  return (
    <Card sx={{ maxWidth: 860, mx: 'auto', mt: 2 }}>
      <CardHeader
        avatar={<img alt="Logo" height={40} src={logo} />}
        title={requester}
        slotProps={{ title: { variant: 'subtitle1' } }}
        subheader={
          <>
            <span>
              is requesting access to client ID <code>{clientId}</code>
            </span>
            {requesterDetail && (
              <Typography variant="caption" component="div" sx={{ mt: 0.5 }}>
                {requesterDetail}
              </Typography>
            )}
          </>
        }
      />
      <CardContent sx={{ pt: 0 }}>
        <Typography variant="subtitle2" component="h2">
          {scopeCount(grantedScopes.length)}
          {expiryDate && (
            <>
              ,{' '}
              {isPast(expiryDate) ? (
                <Box component="span" sx={{ color: 'error.main' }}>
                  expiry is in the past
                </Box>
              ) : (
                <>
                  expires <DateDistance from={expiryDate} />
                </>
              )}
            </>
          )}
        </Typography>
        {grantedScopes.length > 0 && <ScopeList scopes={grantedScopes} />}
        {missingScopes.length > 0 && (
          <Alert
            severity="warning"
            icon={false}
            sx={{ mt: 2, '& .MuiAlert-message': { flex: 1, minWidth: 0 } }}>
            The requested scopes were narrowed down to the ones you have. These
            were dropped or reduced:
            <ScopeList scopes={missingScopes} />
          </Alert>
        )}
      </CardContent>
      <Accordion elevation={0} disableGutters sx={{ bgcolor: 'transparent' }}>
        <AccordionSummary expandIcon={<ExpandMoreIcon />}>
          <Typography variant="body2">Edit client details</Typography>
        </AccordionSummary>
        <AccordionDetails>
          <Stack spacing={3}>
            {onClientIdChange && (
              <TextField
                variant="outlined"
                label="Client ID"
                onChange={({ target: { value } }) => onClientIdChange(value)}
                fullWidth
                spellCheck={false}
                value={clientId}
              />
            )}
            <TextField
              variant="outlined"
              label="Description"
              name="description"
              onChange={onInputChange}
              fullWidth
              multiline
              minRows={3}
              value={description}
            />
            <DatePicker
              variant="outlined"
              label="Expires"
              name="expires"
              value={expires}
              onChange={onExpirationChange}
              maxDate={addYears(new Date(), 1001)}
            />
            {onDeleteOnExpirationChange && (
              <FormControlLabel
                label="Delete on expiration"
                control={
                  <Switch
                    checked={deleteOnExpiration}
                    onChange={(_, checked) =>
                      onDeleteOnExpirationChange(checked)
                    }
                  />
                }
              />
            )}
            <TextField
              variant="outlined"
              label="Scopes"
              helperText="Enter each scope on its own line"
              onChange={({ target: { value } }) =>
                onScopesChange(value.split('\n'))
              }
              fullWidth
              multiline
              spellCheck={false}
              placeholder="new-scope:for-something:*"
              value={scopes.join('\n')}
              // MUI's auto-sizing textarea hides the horizontal scrollbar
              slotProps={{
                input: { inputComponent: 'textarea' },
                htmlInput: { rows: 8 },
              }}
              sx={{
                '& textarea': {
                  fontFamily: monospace,
                  whiteSpace: 'pre',
                },
              }}
            />
          </Stack>
        </AccordionDetails>
      </Accordion>
      <Divider />
      <CardActions sx={{ justifyContent: 'space-between', px: 2, py: 1.5 }}>
        {actions}
      </CardActions>
    </Card>
  );
}
