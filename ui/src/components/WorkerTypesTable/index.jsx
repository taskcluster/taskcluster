import React, { Component, Fragment } from 'react';
import withStyles from '../../utils/withStyles';
import TableCell from '@mui/material/TableCell';
import TableRow from '@mui/material/TableRow';
import IconButton from '@mui/material/IconButton';
import List from '@mui/material/List';
import ListItem from '@mui/material/ListItem';
import ListItemText from '@mui/material/ListItemText';
import Typography from '@mui/material/Typography';
import Drawer from '@mui/material/Drawer';
import InformationVariantIcon from 'mdi-react/InformationVariantIcon';
import { arrayOf, bool, object } from 'prop-types';
import LinkIcon from 'mdi-react/LinkIcon';
import CopyToClipboardTableCell from '../CopyToClipboardTableCell';
import StatusLabel from '../StatusLabel';
import DateDistance from '../DateDistance';
import Markdown from '../Markdown';
import TableCellItem from '../TableCellItem';
import PaginatedDataTable from '../PaginatedDataTable';
import { VIEW_WORKER_TYPES_PAGE_SIZE } from '../../utils/constants';
import { pagination } from '../../utils/prop-types';
import Link from '../../utils/Link';

const iconSize = 16;

@withStyles(theme => ({
  infoButton: {
    marginLeft: theme.spacing(-2),
    marginRight: theme.spacing(1),
    borderRadius: 4,
  },
  headline: {
    paddingLeft: theme.spacing(3),
    paddingRight: theme.spacing(3),
  },
  metadataContainer: {
    paddingTop: theme.spacing(2),
    paddingBottom: theme.spacing(2),
    width: 400,
  },
}))
/**
 * Display relevant information about worker types in a table.
 */
export default class WorkerTypesTable extends Component {
  static propTypes = {
    /** One page of worker types from the queue REST API. */
    workerTypes: arrayOf(object).isRequired,
    loading: bool,
    ...pagination,
  };

  static defaultProps = {
    loading: false,
    hasNextPage: false,
    hasPreviousPage: false,
  };

  state = {
    drawerOpen: false,
    drawerWorkerType: null,
  };

  handleDrawerOpen = workerType => {
    this.setState({ drawerOpen: true, drawerWorkerType: workerType });
  };

  handleDrawerClose = () => {
    this.setState({ drawerOpen: false, drawerWorkerType: null });
  };

  // undefined means the counts are still loading, null that they failed.
  renderCount = count => (count === undefined ? '' : (count ?? 'n/a'));

  render() {
    const {
      classes,
      workerTypes,
      loading,
      page,
      hasNextPage,
      hasPreviousPage,
      onNextPage,
      onPreviousPage,
    } = this.props;
    const { drawerOpen, drawerWorkerType } = this.state;
    const headers = [
      { id: 'workerType', label: 'Worker Type' },
      { id: 'stability', label: 'Stability' },
      { id: 'lastDateActive', label: 'Last Date Active' },
      { id: 'pendingTasks', label: 'Pending Tasks' },
      { id: 'claimedTasks', label: 'Claimed Tasks' },
    ];

    return (
      <Fragment>
        <PaginatedDataTable
          items={workerTypes}
          pageSize={VIEW_WORKER_TYPES_PAGE_SIZE}
          page={page}
          loading={loading}
          hasNextPage={hasNextPage}
          hasPreviousPage={hasPreviousPage}
          onNextPage={onNextPage}
          onPreviousPage={onPreviousPage}
          headers={headers}
          renderRow={workerType => (
            <TableRow key={workerType.workerType}>
              <TableCell>
                <IconButton
                  className={classes.infoButton}
                  name={workerType.workerType}
                  onClick={() => this.handleDrawerOpen(workerType)}
                  size="large">
                  <InformationVariantIcon size={iconSize} />
                </IconButton>
                <Link
                  to={`/provisioners/${workerType.provisionerId}/worker-types/${workerType.workerType}`}>
                  <TableCellItem button>
                    {workerType.workerType}
                    <LinkIcon size={iconSize} />
                  </TableCellItem>
                </Link>
              </TableCell>
              <TableCell>
                <StatusLabel state={workerType.stability} />
              </TableCell>
              <CopyToClipboardTableCell
                textToCopy={workerType.lastDateActive}
                text={<DateDistance from={workerType.lastDateActive} />}
              />
              {['pending', 'claimed'].map(kind => (
                <TableCell key={kind}>
                  <Link
                    to={`/provisioners/${workerType.provisionerId}/worker-types/${workerType.workerType}/${kind}-tasks`}>
                    <TableCellItem button>
                      {this.renderCount(workerType[`${kind}Tasks`])}
                      <LinkIcon size={iconSize} />
                    </TableCellItem>
                  </Link>
                </TableCell>
              ))}
            </TableRow>
          )}
        />
        <Drawer
          anchor="right"
          open={drawerOpen}
          onClose={this.handleDrawerClose}>
          <div className={classes.metadataContainer}>
            <Typography variant="h5" className={classes.headline}>
              {drawerWorkerType?.workerType}
            </Typography>
            <List>
              <ListItem>
                <ListItemText
                  primary="Description"
                  secondary={
                    drawerWorkerType?.description ? (
                      <Markdown>{drawerWorkerType.description}</Markdown>
                    ) : (
                      'n/a'
                    )
                  }
                />
              </ListItem>
            </List>
          </div>
        </Drawer>
      </Fragment>
    );
  }
}
