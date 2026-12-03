import React, { Component } from 'react';
import withStyles from '../../utils/withStyles';
import Typography from '@mui/material/Typography';
import HexagonMultipleIcon from 'mdi-react/HexagonMultipleIcon';
import HexagonIcon from 'mdi-react/HexagonIcon';
import PlusCircleIcon from 'mdi-react/PlusCircleIcon';
import LibraryIcon from 'mdi-react/LibraryIcon';
import { Divider, Grid } from '@mui/material';
import Dashboard from '../../components/Dashboard';
import Button from '../../components/Button';
import { withAuth } from '../../utils/Auth';
import { DOCS_PATH_PREFIX } from '../../utils/constants';
import StatsFetcher from '../../components/StatusDashboard/StatsFetcher';
import username from '../../utils/username';

@withStyles(theme => ({
  buttonIcon: {
    marginRight: theme.spacing(2),
  },
  button: {
    marginTop: theme.spacing(2),
    marginBottom: theme.spacing(2),
    textAlign: 'center',
  },
}))
@withAuth
export default class DashboardView extends Component {
  render() {
    const { classes, user } = this.props;

    return (
      <Dashboard>
        <Grid container spacing={2}>
          <Grid size={12}>
            <Typography variant="h4" className={classes.title}>
              Hello, {username(user)}!
            </Typography>
          </Grid>
          <Grid size={{ xs: 12, sm: 6, lg: 3 }}>
            <Button to="/tasks" className={classes.button}>
              <HexagonIcon className={classes.buttonIcon} />I want to look at a
              task.
            </Button>
          </Grid>
          <Grid size={{ xs: 12, sm: 6, lg: 3 }}>
            <Button to="/tasks/groups" className={classes.button}>
              <HexagonMultipleIcon className={classes.buttonIcon} />I want to
              look at a group of tasks.
            </Button>
          </Grid>
          <Grid size={{ xs: 12, sm: 6, lg: 3 }}>
            <Button to="/tasks/create" className={classes.button}>
              <PlusCircleIcon className={classes.buttonIcon} />I want to create
              a task or build.
            </Button>
          </Grid>
          <Grid size={{ xs: 12, sm: 6, lg: 3 }}>
            <Button to={DOCS_PATH_PREFIX} className={classes.button}>
              <LibraryIcon className={classes.buttonIcon} />I want to see
              documentation.
            </Button>
          </Grid>
        </Grid>

        <Divider />
        <StatsFetcher />
      </Dashboard>
    );
  }
}
