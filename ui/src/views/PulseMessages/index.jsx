import React, { Component } from 'react';
import withStyles from '../../utils/withStyles';
import List from '@mui/material/List';
import ListItem from '@mui/material/ListItem';
import ListItemText from '@mui/material/ListItemText';
import Typography from '@mui/material/Typography';
import IconButton from '@mui/material/IconButton';
import Drawer from '@mui/material/Drawer';
import Toolbar from '@mui/material/Toolbar';
import TableRow from '@mui/material/TableRow';
import TableCell from '@mui/material/TableCell';
import { parse, stringify } from 'qs';
import PlayIcon from 'mdi-react/PlayIcon';
import DownloadIcon from 'mdi-react/DownloadIcon';
import CloseIcon from 'mdi-react/CloseIcon';
import StopIcon from 'mdi-react/StopIcon';
import InformationVariantIcon from 'mdi-react/InformationVariantIcon';
import JsonDisplay from '../../components/JsonDisplay';
import urls from '../../utils/urls';
import ErrorPanel from '../../components/ErrorPanel';
import Dashboard from '../../components/Dashboard';
import HelpView from '../../components/HelpView';
import Fab from '../../components/Fab';
import SpeedDial from '../../components/SpeedDial';
import SpeedDialAction from '../../components/SpeedDialAction';
import DataTable from '../../components/DataTable';
import PulseBindings from '../../components/PulseBindings';
import subscribeToPulseMessages from '../../utils/pulseListener';
import { withAuth } from '../../utils/Auth';
import exchangesList from '../../utils/exchangesList';

const getBindingsFromProps = props => {
  const query = parse(props.location.search.slice(1));

  return query.bindings ? Object.values(query.bindings) : [];
};

@withAuth
@withStyles(theme => ({
  iconButton: {
    '& svg': {
      fill: theme.palette.text.primary,
    },
  },
  playIcon: {
    ...theme.mixins.successIcon,
  },
  stopIcon: {
    ...theme.mixins.errorIcon,
  },
  infoButton: {
    marginLeft: theme.spacing(-2),
    marginRight: theme.spacing(1),
  },
  drawerContainer: {
    paddingTop: theme.spacing(2),
    paddingBottom: theme.spacing(2),
  },
  drawerHeadline: {
    paddingLeft: theme.spacing(3),
    paddingRight: theme.spacing(3),
  },
  drawerPaper: {
    width: '40vw',
    [theme.breakpoints.down('md')]: {
      width: '90vw',
    },
  },
  drawerCloseIcon: {
    position: 'absolute',
    top: theme.spacing(1),
    right: theme.spacing(1),
  },
  ccContainer: {
    overflow: 'auto',
  },
  ccRoute: {
    whiteSpace: 'nowrap',
  },
}))
export default class PulseMessages extends Component {
  static getDerivedStateFromProps(props) {
    return {
      bindings: getBindingsFromProps(props),
    };
  }

  unsubscribeFn = null;
  subscriptionGeneration = 0;

  constructor(props) {
    super(props);

    const bindings = getBindingsFromProps(props);

    this.state = {
      bindings,
      pulseExchange: '',
      pattern: '#',
      listening: false,
      messages: [],
      error: null,
      drawerOpen: false,
      drawerMessage: null,
      downloadLink: 'data:application/json;base64,IkJyb3dzZXIgSXNzdWUi',
      exchangesDictionary: null,
    };
  }

  async componentDidMount() {
    this.setState({
      exchangesDictionary: await exchangesList(),
    });
  }

  componentDidUpdate(prevProps) {
    // The socket was authenticated as the user who clicked Start. If that
    // user signs out or someone else signs in, stop rather than keep
    // listening under the old identity; a credential refresh for the same
    // client is handled by the listener's credential provider.
    const previousClientId = prevProps.user?.credentials?.clientId;
    const clientId = this.props.user?.credentials?.clientId;

    if (this.unsubscribeFn && previousClientId !== clientId) {
      this.handleStopListening();
    }
  }

  componentWillUnmount() {
    this.unsubscribe();
  }

  handleRoutingKeyPatternChange = ({ target: { value } }) => {
    this.setState({ pattern: value });
  };

  handlePulseExchangeChange = ({ target: { name, value } }) => {
    this.setState({ [name]: value });
  };

  handleAddBinding = () => {
    const { pulseExchange, pattern } = this.state;
    const bindings = this.state.bindings.concat([
      {
        exchange: pulseExchange,
        pattern,
      },
    ]);

    this.props.history.replace(`/pulse-messages?${stringify({ bindings })}`);
  };

  handleDeleteBinding = ({ exchange, pattern }) => {
    this.handleStopListening();
    const bindings = this.state.bindings.filter(
      binding => binding.exchange !== exchange || binding.pattern !== pattern
    );

    this.props.history.replace(`/pulse-messages?${stringify({ bindings })}`);
  };

  handleStartListening = () => {
    // Tear down any previous (possibly still reconnecting) subscription first
    // so clicking Start during an outage cannot leave two live listeners.
    this.unsubscribe();
    const generation = this.subscriptionGeneration;
    this.setState({ listening: true, error: null });

    this.unsubscribeFn = subscribeToPulseMessages(this.state.bindings, {
      onMessage: message => {
        if (generation !== this.subscriptionGeneration) {
          return;
        }
        this.addMessage(message);
      },
      onError: error => {
        if (generation !== this.subscriptionGeneration) {
          return;
        }
        this.setState({ error, listening: false });
      },
      onRecovered: () => {
        if (generation !== this.subscriptionGeneration) {
          return;
        }
        this.setState({ error: null, listening: true });
      },
      getCredentials: this.props.getCredentials,
    });
  };

  handleStopListening = () => {
    this.setState({ listening: false });

    this.unsubscribe();
  };

  handleMessageDrawerOpen = message => {
    this.setState({ drawerOpen: true, drawerMessage: message });
  };

  handleMessageDrawerClose = () => {
    this.setState({ drawerOpen: false, drawerMessage: null });
  };

  handleDownloadMessagesClick = () => {
    const a = Object.assign(document.createElement('a'), {
      href: this.state.downloadLink,
      download: 'pulse-messages.json',
    });

    // a.click() doesn't work on all browsers
    a.dispatchEvent(new MouseEvent('click'));
  };

  addMessage(message) {
    const messages = this.state.messages.concat(message);
    const params = btoa(JSON.stringify(messages, null, 2));

    this.setState({
      messages,
      downloadLink: `data:application/json;base64,${params}`,
    });
  }

  unsubscribe() {
    this.subscriptionGeneration += 1;
    if (this.unsubscribeFn) {
      this.unsubscribeFn();
      this.unsubscribeFn = null;
    }
  }

  render() {
    const { classes } = this.props;
    const {
      pulseExchange,
      pattern,
      bindings,
      listening,
      messages,
      error,
      drawerOpen,
      drawerMessage,
      exchangesDictionary,
    } = this.state;
    const iconSize = 16;
    const description = `Bind to Pulse exchanges in your browser, observe messages arriving and inspect
      messages. Useful when debugging and working with undocumented Pulse exchanges.`;
    const headers = [
      { label: 'Exchange', id: 'exchange', type: 'string' },
      {
        label: 'Routing Key',
        id: 'routingKey',
        type: 'string',
      },
    ];

    return (
      <Dashboard
        title="Pulse Messages"
        helpView={
          <HelpView description={description}>
            <Typography
              variant="body2"
              sx={{
                marginBottom: '16px',
              }}>
              This tool lets you listen to Pulse messages from any exchange and
              routing key. When messages are received you can inspect the
              messages. This is useful for debugging and development when
              consuming from undocumented exchanges. Notice that all exchanges
              from {window.env.APPLICATION_NAME} are formally documented on{' '}
              <a
                href={urls.docs('/')}
                target="_blank"
                rel="noopener noreferrer">
                {urls.docs('/')}
              </a>
              .
            </Typography>
          </HelpView>
        }>
        <ErrorPanel error={error} />
        <PulseBindings
          bindings={bindings}
          onBindingAdd={this.handleAddBinding}
          onBindingRemove={this.handleDeleteBinding}
          onRoutingKeyPatternChange={this.handleRoutingKeyPatternChange}
          onPulseExchangeChange={this.handlePulseExchangeChange}
          pulseExchange={pulseExchange}
          pattern={pattern}
          exchangesDictionary={exchangesDictionary}
        />
        <List>
          <Toolbar>
            <Typography variant="body2" id="tableTitle">
              Messages
            </Typography>
          </Toolbar>
          <DataTable
            items={messages}
            noItemsMessage="No messages received."
            renderRow={message => (
              <TableRow
                key={`message-${message.routingKey}-${message.exchange}`}>
                <TableCell>
                  <IconButton
                    className={classes.infoButton}
                    onClick={() => this.handleMessageDrawerOpen(message)}
                    size="large">
                    <InformationVariantIcon size={iconSize} />
                  </IconButton>
                  {message.exchange}
                </TableCell>
                <TableCell>{message.routingKey}</TableCell>
              </TableRow>
            )}
            headers={headers}
          />
        </List>
        {listening ? (
          <Fab
            slot={1}
            tooltip="Stop Listening"
            onClick={this.handleStopListening}
            className={classes.stopIcon}>
            <StopIcon />
          </Fab>
        ) : (
          <Fab
            slot={1}
            tooltip="Start Listening"
            onClick={this.handleStartListening}
            className={classes.playIcon}
            disabled={!bindings.length}>
            <PlayIcon />
          </Fab>
        )}
        <SpeedDial>
          <SpeedDialAction
            tooltipOpen
            icon={<DownloadIcon />}
            tooltipTitle="Download Messages"
            onClick={this.handleDownloadMessagesClick}
            FabProps={{ disabled: !messages[0] }}
          />
        </SpeedDial>
        <Drawer
          anchor="right"
          open={drawerOpen}
          classes={{
            paper: classes.drawerPaper,
          }}
          onClose={this.handleMessageDrawerClose}>
          <IconButton
            onClick={this.handleMessageDrawerClose}
            className={classes.drawerCloseIcon}
            size="large">
            <CloseIcon />
          </IconButton>
          <div className={classes.drawerContainer}>
            <Typography variant="h5" className={classes.drawerHeadline}>
              Message
            </Typography>
            <List>
              <ListItem>
                <ListItemText
                  primary="Exchange"
                  secondary={<code>{drawerMessage?.exchange}</code>}
                />
              </ListItem>
              <ListItem>
                <ListItemText
                  primary="Routing Key"
                  secondary={<code>{drawerMessage?.routingKey}</code>}
                />
              </ListItem>
              <ListItem>
                <ListItemText
                  primary="Redelivered"
                  secondary={drawerMessage?.redelivered ? 'True' : 'False'}
                />
              </ListItem>
              <ListItem>
                <ListItemText
                  primary="CC Routes"
                  secondary={
                    drawerMessage?.cc.length ? (
                      <List className={classes.ccContainer}>
                        {drawerMessage.cc.map(route => (
                          <ListItem key={route} className={classes.ccRoute}>
                            <code>{route}</code>
                          </ListItem>
                        ))}
                      </List>
                    ) : (
                      'n/a'
                    )
                  }
                />
              </ListItem>
              <ListItem>
                <ListItemText
                  primary="Payload"
                  secondary={
                    drawerMessage && (
                      <JsonDisplay
                        syntax="json"
                        objectContent={drawerMessage.payload}
                      />
                    )
                  }
                  slotProps={{
                    secondary: {
                      component: 'div',
                    },
                  }}
                />
              </ListItem>
            </List>
          </div>
        </Drawer>
      </Dashboard>
    );
  }
}
