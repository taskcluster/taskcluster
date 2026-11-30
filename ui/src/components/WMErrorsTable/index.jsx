import React, { Component, Fragment } from 'react';
import withStyles from '../../utils/withStyles';
import { arrayOf, string, func, number, bool } from 'prop-types';
import IconButton from '@mui/material/IconButton';
import CloseIcon from 'mdi-react/CloseIcon';
import TableRow from '@mui/material/TableRow';
import Drawer from '@mui/material/Drawer';
import TableCell from '@mui/material/TableCell';
import List from '@mui/material/List';
import ListItemText from '@mui/material/ListItemText';
import ListItem from '@mui/material/ListItem';
import Typography from '@mui/material/Typography';
import LinkIcon from 'mdi-react/LinkIcon';
import JsonDisplay from '../JsonDisplay';
import CopyToClipboardTableCell from '../CopyToClipboardTableCell';
import PaginatedDataTable from '../PaginatedDataTable';
import { VIEW_WORKER_POOL_ERRORS_PAGE_SIZE } from '../../utils/constants';
import TableCellItem from '../TableCellItem';
import DateDistance from '../DateDistance';
import { WMError } from '../../utils/prop-types';
import Link from '../../utils/Link';

@withStyles(theme => ({
  errorDescription: {
    marginRight: theme.spacing(1),
    maxWidth: '55vw',
    whiteSpace: 'nowrap',
    overflow: 'hidden',
    textOverflow: 'ellipsis',
    verticalAlign: 'middle',
    display: 'inline-block',
  },
  infoButton: {
    marginLeft: theme.spacing(-2),
    marginRight: theme.spacing(1),
    borderRadius: 4,
  },
  headline: {
    paddingLeft: theme.spacing(3),
    paddingRight: theme.spacing(3),
    textOverflow: 'ellipsis',
    overflow: 'hidden',
    maxWidth: '80vw',
    whiteSpace: 'nowrap',
  },
  metadataContainer: {
    paddingTop: theme.spacing(2),
    paddingBottom: theme.spacing(2),
    width: 400,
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
}))
export default class WorkerManagerErrorsTable extends Component {
  static propTypes = {
    items: arrayOf(WMError).isRequired,
    page: number.isRequired,
    loading: bool,
    hasNextPage: bool,
    hasPreviousPage: bool,
    onNextPage: func.isRequired,
    onPreviousPage: func.isRequired,
    searchTerm: string,
    workerPoolId: string,
  };

  static defaultProps = {
    searchTerm: '',
  };

  state = {
    drawerError: null,
  };

  handleDrawerClose = () => {
    this.setState({
      drawerError: null,
    });
  };

  handleDrawerOpen(name) {
    const { items } = this.props;
    const drawerError = items.find(({ errorId }) => errorId === name);

    this.setState({
      drawerError,
    });
  }

  renderTableRow = error => {
    const { classes, workerPoolId } = this.props;
    const { errorId, title, description, reported, launchConfigId } = error;

    return (
      <TableRow key={errorId}>
        <TableCell
          style={{ cursor: 'pointer' }}
          onClick={() => this.handleDrawerOpen(errorId)}>
          <TableCellItem>
            <ListItemText disableTypography primary={title} />
          </TableCellItem>
        </TableCell>
        <TableCell
          style={{ cursor: 'pointer' }}
          onClick={() => this.handleDrawerOpen(errorId)}>
          <Typography
            variant="body2"
            className={classes.errorDescription}
            title={description}>
            {description}
          </Typography>
        </TableCell>
        <TableCell>
          {launchConfigId && (
            <Link
              to={`/worker-manager/${encodeURIComponent(
                workerPoolId
              )}/launch-configs?launchConfigId=${encodeURIComponent(
                launchConfigId
              )}&includeArchived=true`}>
              <TableCellItem>
                {launchConfigId ?? 'n/a'}
                <LinkIcon size={16} style={{ marginLeft: 2 }} />
              </TableCellItem>
            </Link>
          )}
          {!launchConfigId && <TableCellItem>n/a</TableCellItem>}
        </TableCell>

        <CopyToClipboardTableCell
          textToCopy={reported}
          text={
            <Typography variant="body2">
              <DateDistance from={reported} />
            </Typography>
          }
        />
      </TableRow>
    );
  };

  render() {
    const {
      classes,
      items,
      searchTerm,
      page,
      loading,
      hasNextPage,
      hasPreviousPage,
      onNextPage,
      onPreviousPage,
    } = this.props;
    const { drawerError } = this.state;
    const filteredErrors = searchTerm
      ? items.filter(
          ({ title, description, errorId }) =>
            title.includes(searchTerm) ||
            description.includes(searchTerm) ||
            errorId.includes(searchTerm)
        )
      : items;

    return (
      <Fragment>
        <PaginatedDataTable
          items={filteredErrors}
          pageSize={VIEW_WORKER_POOL_ERRORS_PAGE_SIZE}
          initialSort={{ id: 'reported', direction: 'desc' }}
          renderRow={this.renderTableRow}
          headers={[
            { id: 'title', label: 'Title' },
            { id: 'description', label: 'Description' },
            { id: 'launchConfigId', label: 'Launch Config' },
            { id: 'reported', label: 'Reported' },
          ]}
          page={page}
          loading={loading}
          hasNextPage={hasNextPage}
          hasPreviousPage={hasPreviousPage}
          onNextPage={onNextPage}
          onPreviousPage={onPreviousPage}
        />
        <Drawer
          anchor="right"
          open={Boolean(drawerError)}
          onClose={this.handleDrawerClose}
          classes={{ paper: classes.drawerPaper }}>
          {drawerError && (
            <Fragment>
              <IconButton
                onClick={this.handleDrawerClose}
                className={classes.drawerCloseIcon}
                size="large">
                <CloseIcon />
              </IconButton>
              <div className={classes.metadataContainer}>
                <Typography
                  variant="h5"
                  className={classes.headline}
                  title={drawerError.errorId}>
                  {drawerError.errorId}
                </Typography>
                <List>
                  <ListItem>
                    <ListItemText
                      primary="Title"
                      secondary={drawerError.title}
                    />
                  </ListItem>
                  <ListItem>
                    <ListItemText
                      primary="Description"
                      secondary={drawerError.description}
                    />
                  </ListItem>
                  <ListItem>
                    <ListItemText
                      primary="Reported"
                      secondary={drawerError.reported}
                    />
                  </ListItem>
                  {drawerError.launchConfigId && (
                    <ListItem>
                      <ListItemText
                        primary="Launch Config ID"
                        secondary={drawerError.launchConfigId}
                      />
                    </ListItem>
                  )}
                  <ListItem>
                    <ListItemText
                      primary="Extra"
                      secondary={
                        <JsonDisplay
                          syntax="json"
                          objectContent={drawerError.extra}
                        />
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
            </Fragment>
          )}
        </Drawer>
      </Fragment>
    );
  }
}
