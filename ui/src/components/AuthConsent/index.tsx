import type { ChangeEvent } from 'react';
import { addYears } from 'date-fns';
import CardHeader from '@mui/material/CardHeader';
import Typography from '@mui/material/Typography';
import List from '@mui/material/List';
import ListItem from '@mui/material/ListItem';
import ListItemText from '@mui/material/ListItemText';
import Accordion from '@mui/material/Accordion';
import AccordionSummary from '@mui/material/AccordionSummary';
import AccordionDetails from '@mui/material/AccordionDetails';
import ExpandMoreIcon from 'mdi-react/ExpandMoreIcon';
import CheckIcon from 'mdi-react/CheckIcon';
import CloseIcon from 'mdi-react/CloseIcon';
import TextField from '@mui/material/TextField';
import Fab from '../Fab';
import DatePicker, { type DatePickerProps } from '../DatePicker';
import logo from '../../images/brandLogo.png';

export interface AuthConsentFormData {
  expires: DatePickerProps['value'];
  description: string;
  scopes: string[];
}

export interface AuthConsentProps {
  transactionID: string;
  registeredClientId: string;
  clientId: string;
  onExpirationChange: DatePickerProps['onChange'];
  onInputChange: (event: ChangeEvent<HTMLInputElement>) => void;
  onScopesChange: (scopes: string[]) => void;
  formData: AuthConsentFormData;
}

export default function AuthConsent({
  transactionID,
  registeredClientId,
  clientId,
  onExpirationChange,
  onInputChange,
  onScopesChange,
  formData: { expires, description, scopes },
}: AuthConsentProps) {
  const handleScopeTextChange = ({
    target: { value },
  }: ChangeEvent<HTMLInputElement>) => {
    onScopesChange(value.split('\n'));
  };

  return (
    <form action="/login/oauth/authorize/decision" method="post">
      <input name="transaction_id" type="hidden" value={transactionID} />
      <input name="scope" type="hidden" value={scopes.join(' ')} />
      <input name="clientId" type="hidden" value={clientId} />
      <div>
        <CardHeader
          sx={{ paddingLeft: 0 }}
          component="div"
          avatar={<img alt="Logo" height={40} src={logo} />}
          title={registeredClientId}
          subheader={
            <span>
              is requesting access to client ID <code>{clientId}</code>
            </span>
          }
        />
        <Accordion elevation={2} defaultExpanded>
          <AccordionSummary
            expandIcon={<ExpandMoreIcon />}
            aria-controls="panel1a-content"
            id="panel1a-header">
            <Typography variant="body2" component="span">
              Client Details
            </Typography>
          </AccordionSummary>
          <AccordionDetails>
            <List sx={{ width: '100%' }}>
              <ListItem>
                <ListItemText
                  primary="Description"
                  secondary={
                    <TextField
                      name="description"
                      onChange={onInputChange}
                      fullWidth
                      multiline
                      rows={5}
                      value={description}
                    />
                  }
                  slotProps={{
                    secondary: { component: 'div' },
                  }}
                />
              </ListItem>
              <ListItem>
                <ListItemText
                  primary="Expires"
                  secondary={
                    <DatePicker
                      name="expires"
                      value={expires}
                      onChange={onExpirationChange}
                      maxDate={addYears(new Date(), 1001)}
                    />
                  }
                  slotProps={{
                    secondary: { component: 'div' },
                  }}
                />
              </ListItem>
              <ListItem>
                <ListItemText
                  primary="Scopes"
                  secondary={
                    <TextField
                      helperText="Enter each scope on its own line"
                      onChange={handleScopeTextChange}
                      fullWidth
                      multiline
                      spellCheck={false}
                      placeholder="new-scope:for-something:*"
                      value={scopes.join('\n')}
                    />
                  }
                  slotProps={{
                    secondary: { component: 'div' },
                  }}
                />
              </ListItem>
            </List>
          </AccordionDetails>
        </Accordion>
      </div>
      <Fab
        type="submit"
        name="cancel"
        value="Deny"
        tooltip="Deny"
        color="secondary"
        slot={1}>
        <CloseIcon color="secondary" />
      </Fab>
      <Fab type="submit" tooltip="Allow" sx={theme => theme.mixins.successIcon}>
        <CheckIcon />
      </Fab>
    </form>
  );
}
