import React, { Component } from 'react';
import { Hooks } from '@taskcluster/client-web';
import PlusIcon from 'mdi-react/PlusIcon';
import withStyles from '../../../utils/withStyles';
import { parse, stringify } from 'qs';
import Button from '@mui/material/Button';
import Typography from '@mui/material/Typography';
import Spinner from '../../../components/Spinner';
import Dashboard from '../../../components/Dashboard';
import HelpView from '../../../components/HelpView';
import Search from '../../../components/Search';
import Fab from '../../../components/Fab';
import ErrorPanel from '../../../components/ErrorPanel';
import HookGroupsTable from '../../../components/HookGroupsTable';
import HooksListTable from '../../../components/HooksListTable';
import { withTaskclusterClient } from '../../../utils/TaskclusterClient';

@withTaskclusterClient
@withStyles(theme => ({
  hasErrors: {
    '& td, & a': {
      color: theme.palette.error.main,
    },
  },
  noFires: {
    '& td, & a': {
      color: theme.palette.warning.light,
    },
  },
}))
export default class ListHookGroups extends Component {
  state = {
    loading: true,
    error: null,
    hookGroups: null,
    hooks: null,
    continuationToken: null,
    loadingMore: false,
  };

  // Guards against out-of-order responses when the search term changes.
  requestId = 0;

  get hooksClient() {
    return this.props.createTaskclusterClient({ Class: Hooks });
  }

  async componentDidMount() {
    await this.load();
  }

  async componentDidUpdate(prevProps) {
    if (this.getSearchTerm(prevProps) !== this.getSearchTerm(this.props)) {
      await this.load();
    }
  }

  componentWillUnmount() {
    this.requestId++;
  }

  getLocationSearch(props) {
    if (
      props?.location?.search &&
      typeof props.location.search.slice === 'function'
    ) {
      return props.location.search.slice(1);
    }
    return window.location.search.slice(1);
  }

  getSearchTerm(props = this.props) {
    return parse(this.getLocationSearch(props)).search || '';
  }

  async fetchLastFires(hooks) {
    return Promise.all(
      hooks.map(async hook => {
        try {
          const { lastFires } = await this.hooksClient.listLastFires(
            hook.hookGroupId,
            hook.hookId,
            { limit: 1 }
          );
          return { ...hook, lastFire: lastFires[0] };
        } catch (_err) {
          return hook;
        }
      })
    );
  }

  async load() {
    const requestId = ++this.requestId;
    const search = this.getSearchTerm();

    this.setState({
      loading: true,
      error: null,
      hookGroups: null,
      hooks: null,
      continuationToken: null,
      loadingMore: false,
    });

    try {
      if (search) {
        const result = await this.hooksClient.searchHooks({ q: search });
        const hooks = await this.fetchLastFires(result.hooks);

        if (requestId !== this.requestId) {
          return;
        }

        this.setState({
          loading: false,
          hooks,
          continuationToken: result.continuationToken || null,
        });
      } else {
        const result = await this.hooksClient.listHookGroups();

        if (requestId !== this.requestId) {
          return;
        }

        this.setState({
          loading: false,
          hookGroups: result.groups,
        });
      }
    } catch (error) {
      if (requestId !== this.requestId) {
        return;
      }
      this.setState({ loading: false, error });
    }
  }

  handleLoadMore = async () => {
    const requestId = this.requestId;
    const search = this.getSearchTerm();
    const { continuationToken, hooks } = this.state;

    if (!continuationToken || this.state.loadingMore) {
      return;
    }

    this.setState({ loadingMore: true, error: null });

    try {
      const result = await this.hooksClient.searchHooks({
        q: search,
        continuationToken,
      });
      const moreHooks = await this.fetchLastFires(result.hooks);

      if (requestId !== this.requestId) {
        return;
      }

      this.setState({
        hooks: [...(hooks || []), ...moreHooks],
        continuationToken: result.continuationToken || null,
        loadingMore: false,
      });
    } catch (error) {
      if (requestId !== this.requestId) {
        return;
      }
      this.setState({ loadingMore: false, error });
    }
  };

  handleCreateHook = () => {
    this.props.history.push('/hooks/create');
  };

  handleHookSearchSubmit = hookSearch => {
    const query = parse(this.getLocationSearch(this.props));
    const newQuery = { ...query };

    if (hookSearch) {
      newQuery.search = hookSearch;
    } else {
      delete newQuery.search;
    }

    this.props.history.push({
      search: stringify(newQuery),
    });
  };

  render() {
    const { classes, description } = this.props;
    const {
      loading,
      error,
      hookGroups,
      hooks,
      continuationToken,
      loadingMore,
    } = this.state;
    const search = this.getSearchTerm();

    if (search) {
      return (
        <Dashboard
          title="Hooks Groups"
          helpView={<HelpView description={description} />}
          search={
            <Search
              placeholder="Hook group or hook ID contains"
              defaultValue={search}
              onSubmit={this.handleHookSearchSubmit}
            />
          }>
          {!hooks && loading && <Spinner loading />}
          <ErrorPanel fixed error={error} />
          {!loading &&
            (hooks?.length ? (
              <>
                <HooksListTable hooks={hooks} classes={classes} />
                {continuationToken && (
                  <Button
                    variant="outlined"
                    onClick={this.handleLoadMore}
                    disabled={loadingMore}>
                    {loadingMore ? 'Loading...' : 'Load More'}
                  </Button>
                )}
              </>
            ) : (
              <Typography variant="subtitle1">
                No hooks match your search
              </Typography>
            ))}
          <Fab
            tooltip="Create Hook"
            color="secondary"
            onClick={this.handleCreateHook}>
            <PlusIcon />
          </Fab>
        </Dashboard>
      );
    }

    return (
      <Dashboard
        title="Hooks Groups"
        helpView={<HelpView description={description} />}
        search={
          <Search
            placeholder="Hook group or hook ID contains"
            defaultValue={search}
            onSubmit={this.handleHookSearchSubmit}
          />
        }>
        {!hookGroups && loading && <Spinner loading />}
        <ErrorPanel fixed error={error} />
        {!loading &&
          (hookGroups?.length ? (
            <HookGroupsTable hookGroups={hookGroups} />
          ) : (
            <Typography variant="subtitle1">
              No hook groups are defined
            </Typography>
          ))}
        <Fab
          tooltip="Create Hook"
          color="secondary"
          onClick={this.handleCreateHook}>
          <PlusIcon />
        </Fab>
      </Dashboard>
    );
  }
}
