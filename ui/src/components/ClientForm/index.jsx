import React, { Component, Fragment } from 'react';
import { oneOfType, object, string, func, bool } from 'prop-types';
import { parse } from 'qs';
import { addYears } from 'date-fns';
import { withRouter } from 'react-router-dom';
import withStyles from '../../utils/withStyles';
import Typography from '@mui/material/Typography';
import classNames from 'classnames';
import List from '@mui/material/List';
import ListItem from '@mui/material/ListItem';
import ListItemButton from '@mui/material/ListItemButton';
import ListItemText from '@mui/material/ListItemText';
import Switch from '@mui/material/Switch';
import FormGroup from '@mui/material/FormGroup';
import FormControlLabel from '@mui/material/FormControlLabel';
import ContentSaveIcon from 'mdi-react/ContentSaveIcon';
import CancelIcon from 'mdi-react/CancelIcon';
import DeleteIcon from 'mdi-react/DeleteIcon';
import LinkIcon from 'mdi-react/LinkIcon';
import PowerIcon from 'mdi-react/PowerIcon';
import LockResetIcon from 'mdi-react/LockResetIcon';
import TextField from '@mui/material/TextField';
import MarkdownTextArea from '../MarkdownTextArea';
import DateDistance from '../DateDistance';
import DiffTextArea from '../DiffTextArea';
import SpeedDial from '../SpeedDial';
import SpeedDialAction from '../SpeedDialAction';
import AuditHistorySpeedDialAction from '../AuditHistorySpeedDialAction';
import DialogAction from '../DialogAction';
import DatePicker from '../DatePicker';
import Button from '../Button';
import { client } from '../../utils/prop-types';
import splitLines from '../../utils/splitLines';
import Link from '../../utils/Link';
import scopeLink from '../../utils/scopeLink';

@withRouter
@withStyles(theme => ({
  fab: {
    ...theme.mixins.fab,
  },
  saveClientSpan: {
    position: 'fixed',
    bottom: theme.spacing(2),
    right: theme.spacing(11),
  },
  expandedScopesListItem: {
    paddingTop: 0,
    paddingBottom: 0,
  },
  expandedScopesWrapper: {
    paddingRight: 0,
  },
  listItemButton: {
    ...theme.mixins.listItemButton,
  },
  saveIcon: {
    ...theme.mixins.successIcon,
  },
  connectButtonWrapper: {
    display: 'flex',
    justifyContent: 'center',
    marginTop: theme.spacing(2),
    marginBottom: theme.spacing(4),
  },
  clientDescriptionListItem: {
    marginTop: theme.spacing(1),
    marginBottom: theme.spacing(3),
  },
}))
/** A form to view/edit/create a client */
export default class ClientForm extends Component {
  static propTypes = {
    /** A client response. Not needed when creating a new client  */
    client,
    /** Set to `true` when creating a new client. */
    isNewClient: bool,
    /**
     * Set to `true` when the client is created for a CLI login
     * (a `callback_url` was given). Shows a "Connect" button instead of the
     * floating save button.
     */
    isCliLogin: bool,
    /** Callback function fired when a client is created/updated. */
    onSaveClient: func.isRequired,
    /** Callback function fired when a client is deleted. */
    onDeleteClient: func,
    /** Callback function fired when a client is disabled. */
    onDisableClient: func,
    /** Callback function fired when a client is enabled. */
    onEnableClient: func,
    /** Callback function fired when a client resets its access token. */
    onResetAccessToken: func,
    /** If true, form actions will be disabled. */
    loading: bool,
    /** Error to display when an action dialog is open. */
    dialogError: oneOfType([string, object]),
    /**
     * Callback function fired when the DialogAction component throws an error.
     * Required when viewing an existent client.
     * */
    onDialogActionError: func,
    /**
     * Callback function fired when the DialogAction component runs
     * successfully. Required when viewing an existent client.
     * */
    onDialogActionComplete: func,
    /**
     * Callback function fired when the dialog should open.
     * Required when viewing an existent client.
     */
    onDialogActionOpen: func,
    /**
     * Callback function fired when the dialog should close.
     * Required when viewing an existent client.
     */
    onDialogActionClose: func,
    /** Initial client to use for third party login */
    initialThirdPartyClient: client,
  };

  static defaultProps = {
    isNewClient: false,
    isCliLogin: false,
    client: null,
    loading: false,
    onDeleteClient: null,
    onDisableClient: null,
    onEnableClient: null,
    onResetAccessToken: null,
    dialogError: null,
    onDialogActionError: null,
    onDialogActionComplete: null,
    onDialogActionOpen: null,
    onDialogActionClose: null,
    initialThirdPartyClient: {},
  };

  query = parse(this.props.location.search.slice(1));

  state = {
    description: this.props.client.description || '',
    clientId: this.props.client.clientId || '',
    created: this.props.client.created || null,
    lastModified: this.props.client.lastModified || null,
    lastDateUsed: this.props.client.lastDateUsed || null,
    lastRotated: this.props.client.lastRotated || null,
    expires: this.props.client.expires,
    deleteOnExpiration: this.props.client.deleteOnExpiration,
    scopeText: (this.props.client.scopes || []).join('\n'),
    expandedScopes: this.props.client.expandedScopes,
    disabled: this.props.client.disabled,
  };

  componentDidUpdate(prevProps) {
    if (prevProps.client?.disabled !== this.props.client?.disabled) {
      this.setState({ disabled: this.props.client.disabled });
    }
  }

  handleDeleteClient = () => this.props.onDeleteClient(this.state.clientId);

  handleDeleteOnExpirationChange = () => {
    this.setState({ deleteOnExpiration: !this.state.deleteOnExpiration });
  };

  handleDisableClient = () => {
    this.props.onDisableClient(this.state.clientId);
  };

  handleEnableClient = () => {
    this.props.onEnableClient(this.state.clientId);
  };

  handleExpirationChange = expires => {
    this.setState({
      expires,
    });
  };

  handleInputChange = ({ target: { name, value } }) => {
    this.setState({ [name]: value });
  };

  handleResetAccessToken = () => {
    this.props.onResetAccessToken(this.state.clientId);
  };

  handleSaveClient = () => {
    const { clientId, scopeText, description, expires, deleteOnExpiration } =
      this.state;
    const scopes = splitLines(scopeText);
    const client = {
      expires,
      description,
      deleteOnExpiration,
      scopes,
    };

    this.props.onSaveClient(client, clientId);
  };

  render() {
    const {
      client,
      classes,
      isNewClient,
      isCliLogin,
      loading,
      dialogOpen,
      dialogError,
      onDialogActionClose,
      onDialogActionError,
      onDialogActionOpen,
      onDialogActionComplete,
    } = this.props;
    const {
      description,
      scopeText,
      clientId,
      created,
      lastModified,
      lastDateUsed,
      lastRotated,
      expires,
      deleteOnExpiration,
      expandedScopes,
      disabled,
    } = this.state;
    const isClientDirty =
      isNewClient ||
      description !== client.description ||
      expires !== client.expires ||
      deleteOnExpiration !== client.deleteOnExpiration ||
      scopeText !== (client.scopes || []).join('\n');

    return (
      <Fragment>
        <List>
          <ListItem>
            <FormGroup row>
              <FormControlLabel
                control={
                  <Switch
                    checked={deleteOnExpiration}
                    onChange={this.handleDeleteOnExpirationChange}
                  />
                }
                label="Delete on Expiration"
              />
            </FormGroup>
          </ListItem>
          {isNewClient && (
            <ListItem>
              <TextField
                label="Client ID"
                name="clientId"
                onChange={this.handleInputChange}
                fullWidth
                autoFocus
                value={clientId}
              />
            </ListItem>
          )}
          {!isNewClient && client && (
            <Fragment>
              <ListItem>
                <ListItemText primary="Client ID" secondary={clientId} />
              </ListItem>
              <ListItem>
                <ListItemText
                  primary="Date Created"
                  secondary={<DateDistance from={created} />}
                />
              </ListItem>
              <ListItem>
                <ListItemText
                  primary="Date Last Modified"
                  secondary={<DateDistance from={lastModified} />}
                />
              </ListItem>
              <ListItem>
                <ListItemText
                  primary="Date Last Used"
                  secondary={<DateDistance from={lastDateUsed} />}
                />
              </ListItem>
              <ListItem>
                <ListItemText
                  primary="Date Last Rotated"
                  secondary={<DateDistance from={lastRotated} />}
                />
              </ListItem>
            </Fragment>
          )}
          <ListItem>
            <ListItemText
              disableTypography
              primary={
                <Typography component="h3" variant="subtitle1">
                  Expires
                </Typography>
              }
              secondary={
                <DatePicker
                  value={expires}
                  onChange={this.handleExpirationChange}
                  maxDate={addYears(new Date(), 1001)}
                />
              }
            />
          </ListItem>
          <ListItem className={classes.clientDescriptionListItem}>
            <MarkdownTextArea
              onChange={this.handleInputChange}
              name="description"
              value={description}
              placeholder="Client description (markdown)"
              defaultTabIndex={isNewClient ? 0 : 1}
            />
          </ListItem>
          <ListItem>
            <DiffTextArea
              name="scopeText"
              onChange={this.handleInputChange}
              fullWidth
              multiline
              spellCheck={false}
              placeholder="new-scope:for-something:*"
              value={scopeText}
              initialValue={(client.scopes || []).join('\n')}
              sort
            />
          </ListItem>
          {!isNewClient && client && expandedScopes.length ? (
            <Fragment>
              <ListItem>
                <ListItemText
                  primary="Expanded Scopes"
                  secondary={
                    <span>
                      Expanded scopes are determined from the client scopes,
                      expanding roles for scopes beginning with{' '}
                      <code>assume:</code>.
                    </span>
                  }
                />
              </ListItem>
              <ListItem classes={{ root: classes.expandedScopesListItem }}>
                <ListItemText
                  disableTypography
                  className={classes.expandedScopesWrapper}
                  secondary={
                    <List dense>
                      {expandedScopes.map(scope => (
                        <Link key={scope} to={scopeLink(scope)}>
                          <ListItemButton className={classes.listItemButton}>
                            <ListItemText secondary={<code>{scope}</code>} />
                            <LinkIcon />
                          </ListItemButton>
                        </Link>
                      ))}
                    </List>
                  }
                />
              </ListItem>
            </Fragment>
          ) : null}
        </List>
        {isNewClient && isCliLogin && (
          <div className={classes.connectButtonWrapper}>
            <Button
              requiresAuth
              size="large"
              variant="contained"
              color="secondary"
              disabled={loading || !expires}
              onClick={this.handleSaveClient}>
              Connect
            </Button>
          </div>
        )}
        {isNewClient && !isCliLogin && (
          <Button
            spanProps={{ className: classes.fab }}
            tooltipProps={{ title: 'Save' }}
            requiresAuth
            disabled={loading || !isClientDirty || !expires}
            variant="circular"
            onClick={this.handleSaveClient}
            classes={{ root: classes.saveIcon }}>
            <ContentSaveIcon />
          </Button>
        )}
        {!isNewClient && (
          <Fragment>
            <Button
              variant="circular"
              onClick={this.handleSaveClient}
              spanProps={{
                className: classNames(classes.fab, classes.saveClientSpan),
              }}
              tooltipProps={{ title: 'Save' }}
              disabled={loading || !isClientDirty || !expires}
              classes={{ root: classes.saveIcon }}>
              <ContentSaveIcon />
            </Button>
            <SpeedDial>
              <AuditHistorySpeedDialAction
                entityName="client"
                entityId={this.state.clientId}
                disabled={loading}
              />
              <SpeedDialAction
                requiresAuth
                tooltipOpen
                icon={<DeleteIcon />}
                onClick={onDialogActionOpen}
                color="error"
                tooltipTitle="Delete"
                FabProps={{ disabled: loading }}
              />
              <SpeedDialAction
                requiresAuth
                tooltipOpen
                icon={disabled ? <PowerIcon /> : <CancelIcon />}
                onClick={
                  disabled ? this.handleEnableClient : this.handleDisableClient
                }
                tooltipTitle={disabled ? 'Enable' : 'Disable'}
                FabProps={{
                  disabled: loading,
                }}
              />
              <SpeedDialAction
                requiresAuth
                tooltipOpen
                icon={<LockResetIcon />}
                onClick={this.handleResetAccessToken}
                tooltipTitle="Reset Access Token"
                FabProps={{
                  disabled: loading,
                }}
              />
            </SpeedDial>
          </Fragment>
        )}
        {dialogOpen && (
          <DialogAction
            open={dialogOpen}
            onSubmit={this.handleDeleteClient}
            onComplete={onDialogActionComplete}
            onClose={onDialogActionClose}
            onError={onDialogActionError}
            error={dialogError}
            title="Delete Client?"
            body={
              <Typography variant="body2">
                This will delete the {clientId} client.
              </Typography>
            }
            confirmText="Delete Client"
          />
        )}
      </Fragment>
    );
  }
}
