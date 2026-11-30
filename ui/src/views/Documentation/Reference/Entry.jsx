import React, { Component, Fragment } from 'react';
import { withRouter } from 'react-router-dom';
import { oneOf, object, string } from 'prop-types';
import { path } from 'ramda';
import withStyles from '../../../utils/withStyles';
import Typography from '@mui/material/Typography';
import List from '@mui/material/List';
import ListItem from '@mui/material/ListItem';
import ListItemText from '@mui/material/ListItemText';
import Accordion from '@mui/material/Accordion';
import AccordionSummary from '@mui/material/AccordionSummary';
import ExpandMoreIcon from '@mui/icons-material/ExpandMore';
import TableRow from '@mui/material/TableRow';
import TableCell from '@mui/material/TableCell';
import Grid from '@mui/material/Grid';
import AccordionDetails from '@mui/material/AccordionDetails';
import Select from '@mui/material/Select';
import MenuItem from '@mui/material/MenuItem';
import FormControl from '@mui/material/FormControl';
import Box from '@mui/material/Box';
import DataTable from '../../../components/DataTable';
import Markdown from '../../../components/Markdown';
import StatusLabel from '../../../components/StatusLabel';
import SchemaTable from '../../../components/SchemaTable';
import CodeExample from '../../../components/CodeExample';
import generateExamples from '../../../utils/api-examples';
import { FIRST_CHILD } from '../../../utils/constants';

const primaryTypographyProps = { variant: 'body1' };

@withRouter
@withStyles(
  theme => ({
    expansionPanelSummary: {
      margin: 0,
    },
    list: {
      width: '100%',
    },
    routingKeyCell: {
      [`& span:not(${FIRST_CHILD})`]: {
        marginLeft: theme.spacing(0.5),
      },
    },
    summaryCell: {
      whiteSpace: 'normal',
    },
    gridContainer: {
      width: '100%',
      '& > div': {
        margin: 'auto',
      },
    },
    boxTop: {
      display: 'inline-block',
      padding: `0 ${theme.spacing(0.5)} 0 0`,
    },
    subScopeBox: {
      borderLeft: '1px solid #888',
      padding: '2px 10px',
      paddingLeft: 24,
    },
    scopeItself: {
      margin: `${theme.spacing(1)} 0`,
    },
    statusLabel: {
      display: 'block',
      width: 'fit-content',
      margin: `${theme.spacing(1)} 0 ${theme.spacing(1)} ${theme.spacing(-2)}`,
    },
    functionStatusLabel: {
      textAlign: 'center',
    },
    scopesWrapper: {
      padding: theme.spacing(3),
    },
  }),
  { withTheme: true }
)
export default class Entry extends Component {
  static propTypes = {
    /** Entry type. */
    type: oneOf(['function', 'topic-exchange', 'logs', 'schema', 'metric'])
      .isRequired,
    /** The reference entry, or {$id, schema} for a schema. */
    entry: object,
    /** Required when `type` is `topic-exchange`. */
    exchangePrefix: string,
    /** The service name to which the entry belongs, or null for a schema. */
    serviceName: string,
    /** Required when `type` is `function`. API version like 'v1' */
    apiVersion: string,
  };

  static defaultProps = {
    exchangePrefix: null,
    serviceName: null,
    entry: null,
  };

  state = {
    expanded:
      this.props.entry.name === window.location.hash.slice(1) ||
      this.props.entry.type === window.location.hash.slice(1) ||
      encodeURIComponent(path(['schema', '$id'], this.props.entry)) ===
        window.location.hash.slice(1),
    selectedLanguage: 'curl',
    // Cache for generated examples to avoid regenerating
    exampleCache: {},
  };

  getSignatureFromEntry(entry) {
    const parameters = entry.query.length
      ? entry.args.concat(`{${entry.query.join(', ')}}`)
      : [...entry.args];

    if (entry.input) {
      parameters.push('payload');
    }

    return `${entry.name}(${parameters.join(', ')}) : ${
      entry.output ? 'result' : 'void'
    }`;
  }

  renderFunctionAccordionSummary = () => {
    const { entry, classes } = this.props;
    const signature = this.getSignatureFromEntry(entry);

    return (
      <Grid className={classes.gridContainer} container spacing={1}>
        <Grid size={6}>
          <div>
            <Typography variant="body2" id={entry.name} component="h3">
              {signature}
            </Typography>
          </div>
        </Grid>
        <Grid size={4}>
          <div>
            <Typography variant="body2">{entry.title}</Typography>
          </div>
        </Grid>
        <Grid size={2}>
          <div className={classes.functionStatusLabel}>
            <StatusLabel state={entry.stability.toUpperCase()} />
          </div>
        </Grid>
      </Grid>
    );
  };

  renderExchangeAccordionSummary = () => {
    const { entry, classes } = this.props;

    return (
      <Grid className={classes.gridContainer} container spacing={1}>
        <Grid size={5}>
          <div>
            <Typography variant="body2" id={entry.name} component="h3">
              {entry.exchange}
            </Typography>
          </div>
        </Grid>
        <Grid size={7}>
          <div>
            <Typography variant="body2">{entry.title}</Typography>
          </div>
        </Grid>
      </Grid>
    );
  };

  renderLogsAccordionSummary = () => {
    const { entry, classes } = this.props;

    return (
      <Grid className={classes.gridContainer} container spacing={1}>
        <Grid size={3}>
          <div>
            <Typography variant="body2" id={entry.type} component="h3">
              {entry.type}
            </Typography>
          </div>
        </Grid>
        <Grid size={1}>
          <div>
            <Typography variant="body2" component="h3">
              v{entry.version}
            </Typography>
          </div>
        </Grid>
        <Grid size={7}>
          <div>
            <Typography variant="body2">{entry.title}</Typography>
          </div>
        </Grid>
        <Grid size={1}>
          <div>
            <StatusLabel state={entry.level.toUpperCase()} />
          </div>
        </Grid>
      </Grid>
    );
  };

  renderMetricsAccordionSummary = () => {
    const { entry, classes } = this.props;

    return (
      <Grid className={classes.gridContainer} container spacing={1}>
        <Grid size={4}>
          <div>
            <Typography variant="body2" id={entry.type} component="h3">
              {entry.name}
            </Typography>
          </div>
        </Grid>
        <Grid size={4}>
          <div>
            <Typography variant="body2" component="h3">
              {entry.title}
            </Typography>
          </div>
        </Grid>
        <Grid size={2}>
          <div>{entry.registers.join(', ')}</div>
        </Grid>
        <Grid size={2}>
          <div>
            <StatusLabel state={entry.type.toUpperCase()} />
          </div>
        </Grid>
      </Grid>
    );
  };

  renderSchemaAccordionSummary = () => {
    const { entry, classes } = this.props;

    return (
      <Grid className={classes.gridContainer} container spacing={1}>
        <Grid size={5}>
          <div>
            <Typography
              variant="body2"
              id={encodeURIComponent(entry.schema.$id)}
              component="h3">
              {entry.schema.title}
            </Typography>
          </div>
        </Grid>
        <Grid size={7}>
          <div>
            <Typography variant="body2">{entry.schema.$id}</Typography>
          </div>
        </Grid>
      </Grid>
    );
  };

  renderSchemaTable = (schemaId, headerTitle) => (
    <Fragment>
      <ListItem>
        <ListItemText
          disableTypography
          primary={<Typography variant="body1">{headerTitle}</Typography>}
          secondary={<SchemaTable schema={schemaId} />}
          slotProps={{
            primary: primaryTypographyProps,
          }}
        />
      </ListItem>
      <br />
    </Fragment>
  );

  renderScopeExpression(scopes) {
    const { classes } = this.props;

    if (typeof scopes === 'string') {
      return (
        <div>
          <code className={classes.scopeItself}>{scopes}</code>
        </div>
      );
    }

    if (['if', 'then'].every(prop => prop in scopes)) {
      return (
        <Fragment>
          <Typography
            variant="body2"
            className={classes.boxTop}
            component="span">
            if{' '}
            <strong>
              <em>{scopes.if}</em>
            </strong>
          </Typography>
          <div className={classes.subScopeBox}>
            {this.renderScopeExpression(scopes.then)}
          </div>
          {scopes.else && (
            <Fragment>
              <Typography
                variant="body2"
                className={classes.boxTop}
                component="span">
                else
              </Typography>
              <div className={classes.subScopeBox}>
                {this.renderScopeExpression(scopes.else)}
              </div>
            </Fragment>
          )}
        </Fragment>
      );
    }

    if (['for', 'each', 'in'].every(prop => prop in scopes)) {
      return (
        <Fragment>
          <Typography
            variant="body2"
            className={classes.boxTop}
            component="span">
            for each{' '}
            <strong>
              <em>{scopes.for}</em>
            </strong>
          </Typography>
          <Typography
            variant="body2"
            className={classes.boxTop}
            component="span">
            in{' '}
            <strong>
              <em>{scopes.in}</em>
            </strong>
          </Typography>
          <div className={classes.subScopeBox}>
            {this.renderScopeExpression(scopes.each)}
          </div>
        </Fragment>
      );
    }

    if (['AllOf', 'AnyOf'].some(prop => prop in scopes)) {
      const operator = Object.keys(scopes)[0];

      return (
        <Fragment>
          <Typography
            variant="body2"
            className={classes.boxTop}
            component="span">
            {'AllOf' in scopes ? 'all of' : 'any of'}
          </Typography>
          <div className={classes.subScopeBox}>
            {scopes[operator].map((scope, index) => (
              <Fragment key={JSON.stringify(scope)}>
                {this.renderScopeExpression(scope)}
                {index < scopes[operator].length - 1 && (
                  <StatusLabel
                    className={classes.statusLabel}
                    state={'AllOf' in scopes ? 'AND' : 'OR'}
                  />
                )}
              </Fragment>
            ))}
          </div>
        </Fragment>
      );
    }
  }

  getExampleForLanguage = languageKey => {
    const { serviceName, apiVersion, entry } = this.props;
    const { exampleCache } = this.state;

    // Check cache first
    if (exampleCache[languageKey]) {
      return exampleCache[languageKey];
    }

    // Generate example for this language only (lazy loading)
    const example = generateExamples(
      serviceName,
      apiVersion,
      entry,
      languageKey
    );

    // Cache it for future use
    this.setState(prevState => ({
      exampleCache: {
        ...prevState.exampleCache,
        [languageKey]: example,
      },
    }));

    return example;
  };

  renderFunctionExpansionDetails = () => {
    const { serviceName, classes, entry } = this.props;
    const { selectedLanguage } = this.state;
    const signature = this.getSignatureFromEntry(entry);
    const exampleLanguages = [
      { key: 'curl', label: 'curl' },
      { key: 'go', label: 'Go' },
      { key: 'python', label: 'Python' },
      { key: 'pythonAsync', label: 'Python (async)' },
      { key: 'node', label: 'Node.js' },
      { key: 'web', label: 'Web' },
      { key: 'rust', label: 'Rust' },
      { key: 'shell', label: 'Shell' },
    ];
    // Get the currently selected language
    const currentLanguage = exampleLanguages.find(
      lang => lang.key === selectedLanguage
    );
    // Only generate example for currently visible language (lazy loading)
    const currentExample = currentLanguage
      ? this.getExampleForLanguage(currentLanguage.key)
      : null;

    return (
      <List className={classes.list}>
        <ListItem>
          <ListItemText
            primary="Method"
            secondary={<StatusLabel state={entry.method.toUpperCase()} />}
            slotProps={{
              primary: primaryTypographyProps,
            }}
          />
        </ListItem>
        <ListItem>
          <ListItemText
            primary="Route"
            secondary={entry.route}
            slotProps={{
              primary: primaryTypographyProps,
            }}
          />
        </ListItem>
        {entry.scopes && (
          <ListItem>
            <ListItemText
              primary="Scopes"
              secondary={this.renderScopeExpression(entry.scopes)}
              slotProps={{
                primary: primaryTypographyProps,

                secondary: {
                  className: classes.scopesWrapper,
                  component: 'div',
                },
              }}
            />
          </ListItem>
        )}
        <ListItem>
          <ListItemText
            primary="Signature"
            secondary={signature}
            slotProps={{
              primary: primaryTypographyProps,
            }}
          />
        </ListItem>
        <ListItem>
          <ListItemText
            primary="Stability"
            secondary={<StatusLabel state={entry.stability.toUpperCase()} />}
            slotProps={{
              primary: primaryTypographyProps,
            }}
          />
        </ListItem>
        {entry.description ? (
          <ListItem>
            <ListItemText
              primary="Description"
              secondary={<Markdown>{entry.description}</Markdown>}
              slotProps={{
                primary: primaryTypographyProps,
              }}
            />
          </ListItem>
        ) : (
          <ListItem>
            <ListItemText
              primary="Description"
              secondary="n/a"
              slotProps={{
                primary: primaryTypographyProps,
              }}
            />
          </ListItem>
        )}
        {entry.type === 'function' && (
          <ListItem>
            <ListItemText
              disableTypography
              primary={<Typography variant="body1">Examples</Typography>}
              secondary={
                <Box sx={{ width: '100%' }}>
                  <FormControl color="secondary" sx={{ minWidth: 150, mb: 1 }}>
                    <Select
                      value={selectedLanguage}
                      onChange={e =>
                        this.setState({ selectedLanguage: e.target.value })
                      }
                      sx={{ fontSize: '0.875rem' }}>
                      {exampleLanguages.map(({ key, label }) => (
                        <MenuItem key={key} value={key}>
                          {label}
                        </MenuItem>
                      ))}
                    </Select>
                  </FormControl>
                  <Box sx={{ mt: 1 }}>
                    {currentExample && (
                      <CodeExample
                        key={currentLanguage.key}
                        code={currentExample}
                        language={currentLanguage.key}
                      />
                    )}
                  </Box>
                </Box>
              }
              slotProps={{
                primary: primaryTypographyProps,
              }}
            />
          </ListItem>
        )}
        {entry.input &&
          this.renderSchemaTable(
            `/schemas/${serviceName}/${entry.input}`,
            'Request Payload'
          )}
        {entry.output &&
          this.renderSchemaTable(
            `/schemas/${serviceName}/${entry.output}`,
            'Response Payload'
          )}
      </List>
    );
  };

  renderExchangeExpansionDetails = () => {
    const { classes, entry, exchangePrefix, serviceName } = this.props;
    const { expanded } = this.state;
    const exchange = `${exchangePrefix}${entry.exchange}`;
    const headers = [
      {
        label: 'Index',
        id: 'index',
        type: 'number',
        sortValue: routingKey => entry.routingKey.indexOf(routingKey),
      },
      {
        label: 'Name',
        id: 'name',
        type: 'string',
      },
      {
        label: 'Summary',
        id: 'summary',
        type: 'string',
      },
    ];

    return (
      expanded && (
        <List className={classes.list}>
          <ListItem>
            <ListItemText
              primary="Exchange"
              secondary={exchange}
              slotProps={{
                primary: primaryTypographyProps,
              }}
            />
          </ListItem>
          {entry.description ? (
            <ListItem>
              <ListItemText
                primary="Description"
                secondary={<Markdown>{entry.description}</Markdown>}
                slotProps={{
                  primary: primaryTypographyProps,
                }}
              />
            </ListItem>
          ) : (
            <ListItem>
              <ListItemText
                primary="Description"
                secondary="n/a"
                slotProps={{
                  primary: primaryTypographyProps,
                }}
              />
            </ListItem>
          )}
          <ListItem>
            <ListItemText
              primary="Routing Keys"
              secondary={
                <DataTable
                  headers={headers}
                  items={entry.routingKey}
                  renderRow={routingKey => (
                    <TableRow key={routingKey.name}>
                      <TableCell>
                        {entry.routingKey.indexOf(routingKey)}
                      </TableCell>
                      <TableCell>{routingKey.name}</TableCell>
                      <TableCell className={classes.summaryCell}>
                        <Markdown>{routingKey.summary}</Markdown>
                      </TableCell>
                      <TableCell className={classes.routingKeyCell}>
                        {routingKey.constant && (
                          <span
                            title={`This key always assume the value ${routingKey.constant}. Used to allow additional routing key formats.`}>
                            <StatusLabel state="CONSTANT_KEY" />
                          </span>
                        )}
                        {routingKey.required && (
                          <span title="This key takes the value of `_`, if it does not make sense for the event reported.">
                            <StatusLabel state="OPTION_KEY" />
                          </span>
                        )}
                        {routingKey.multipleWords && (
                          <span title="This key may container dots `.`, creating multiple sub-keys, match it with `#`">
                            <StatusLabel state="MULTI_KEY" />
                          </span>
                        )}
                      </TableCell>
                    </TableRow>
                  )}
                />
              }
              slotProps={{
                primary: primaryTypographyProps,
              }}
            />
          </ListItem>
          {entry.schema &&
            this.renderSchemaTable(
              `/schemas/${serviceName}/${entry.schema}`,
              'Message Payload'
            )}
        </List>
      )
    );
  };

  renderLogsExpansionDetails = () => {
    const { classes, entry } = this.props;
    const { expanded } = this.state;

    return (
      expanded && (
        <List className={classes.list}>
          <ListItem>
            <ListItemText
              primary="Description"
              secondary={<Markdown>{entry.description}</Markdown>}
              slotProps={{
                primary: primaryTypographyProps,
              }}
            />
          </ListItem>
          <ListItem>
            <ListItemText
              primary="Fields"
              secondary={
                <DataTable
                  size="medium"
                  items={Object.keys(entry.fields)}
                  renderRow={field => (
                    <TableRow key={field}>
                      <TableCell>{field}</TableCell>
                      <TableCell>{entry.fields[field]}</TableCell>
                    </TableRow>
                  )}
                />
              }
              slotProps={{
                primary: primaryTypographyProps,
              }}
            />
          </ListItem>
        </List>
      )
    );
  };

  renderMetricsExpansionDetails = () => {
    const { classes, entry } = this.props;
    const { expanded } = this.state;

    return (
      expanded && (
        <List className={classes.list}>
          <ListItem>
            <ListItemText
              primary="Description"
              secondary={<Markdown>{entry.description}</Markdown>}
              slotProps={{
                primary: primaryTypographyProps,
              }}
            />
          </ListItem>
          <ListItem>
            <ListItemText
              primary="Registers"
              secondary={
                <div>
                  {entry.registers.map(register => (
                    <code key={register}>{register}</code>
                  ))}
                </div>
              }
              slotProps={{
                primary: primaryTypographyProps,
              }}
            />
          </ListItem>
          <ListItem>
            <ListItemText
              primary="Labels"
              secondary={
                <DataTable
                  size="medium"
                  items={Object.keys(entry.labels)}
                  renderRow={field => (
                    <TableRow key={field}>
                      <TableCell>{field}</TableCell>
                      <TableCell>{entry.labels[field]}</TableCell>
                    </TableRow>
                  )}
                />
              }
              slotProps={{
                primary: primaryTypographyProps,
              }}
            />
          </ListItem>
        </List>
      )
    );
  };

  renderSchemaExpansionDetails = () => {
    const { classes, entry } = this.props;
    const { expanded } = this.state;

    return (
      expanded && (
        <List className={classes.list}>
          {this.renderSchemaTable(entry.$id, entry.schema.description)}
        </List>
      )
    );
  };

  handlePanelChange = key => () => {
    const { entry, history } = this.props;
    const { expanded } = this.state;
    const hash = `#${encodeURIComponent(path(key.split('.'), entry))}`;

    if (window.location.hash === hash || expanded) {
      history.push(history.location.pathname);
    } else {
      history.push(hash);
    }

    this.setState({
      expanded: !expanded,
    });
  };

  getEntryHashKey = type => {
    switch (type) {
      case 'schema':
        return '$id';
      case 'logs':
        return 'type';
      default:
        return 'name';
    }
  };

  render() {
    const { classes, type } = this.props;
    const { expanded } = this.state;
    const isSchemaType = type === 'schema';
    const isExchangeType = type === 'topic-exchange';
    const isLogType = type === 'logs';
    const isMetricType = type === 'metric';
    const isFunctionType = type === 'function';
    const entryHashKey = this.getEntryHashKey(type);

    return (
      <Accordion
        defaultExpanded={expanded}
        onChange={this.handlePanelChange(entryHashKey)}
        slotProps={{
          heading: { component: 'div' },
          transition: { unmountOnExit: true },
        }}
        elevation={2}>
        <AccordionSummary
          component="div"
          classes={{ content: classes.expansionPanelSummary }}
          expandIcon={<ExpandMoreIcon />}>
          {isSchemaType && this.renderSchemaAccordionSummary()}
          {isExchangeType && this.renderExchangeAccordionSummary()}
          {isLogType && this.renderLogsAccordionSummary()}
          {isFunctionType && this.renderFunctionAccordionSummary()}
          {isMetricType && this.renderMetricsAccordionSummary()}
        </AccordionSummary>
        <AccordionDetails>
          {isSchemaType && this.renderSchemaExpansionDetails()}
          {isExchangeType && this.renderExchangeExpansionDetails()}
          {isLogType && this.renderLogsExpansionDetails()}
          {isFunctionType && this.renderFunctionExpansionDetails()}
          {isMetricType && this.renderMetricsExpansionDetails()}
        </AccordionDetails>
      </Accordion>
    );
  }
}
