import React, { Component } from 'react';
import { arrayOf, string } from 'prop-types';
import { pipe, map, sort as rSort } from 'ramda';
import { List as VirtualList } from 'react-window';
import withStyles from '../../utils/withStyles';
import Typography from '@mui/material/Typography';
import List from '@mui/material/List';
import ListItemButton from '@mui/material/ListItemButton';
import Divider from '@mui/material/Divider';
import LinkIcon from 'mdi-react/LinkIcon';
import { memoize } from '../../utils/memoize';
import sort from '../../utils/sort';
import Link from '../../utils/Link';
import WhitespaceHighlight from '../WhitespaceHighlight';
import { role } from '../../utils/prop-types';

const sorted = pipe(
  rSort((a, b) => sort(a.roleId, b.roleId)),
  map(({ roleId }) => roleId)
);

@withStyles(theme => ({
  listItemButton: {
    ...theme.mixins.listItemButton,
    display: 'flex',
    justifyContent: 'space-between',
  },
  listItemCell: {
    display: 'flex',
    justifyContent: 'space-between',
    width: '100%',
    padding: theme.spacing(1),
    ...theme.mixins.hover,
  },
  noRolesText: {
    marginTop: theme.spacing(2),
  },
}))
export default class RoleScopesTable extends Component {
  static defaultProps = {
    noItemsMessage: 'No roles available.',
    searchTerm: null,
    selectedScope: null,
  };

  static propTypes = {
    /** A list of roles, each including its expanded scopes. */
    roles: arrayOf(role).isRequired,
    /** A message to display when there are no items to display. */
    noItemsMessage: string,
    /** A string to filter the list of results. */
    searchTerm: string,
    /**
     * If set, the component displays a list of role IDs
     * pertaining to that scope. Else, a list of scopes is shown.
     * */
    selectedScope: string,
  };

  createSortedRolesScopes = memoize(
    (roles, selectedScope, searchTerm) => {
      const items = (roles || [])
        .filter(
          role =>
            role.expandedScopes.filter(
              scope => scope.toLowerCase() === selectedScope.toLowerCase()
            ).length > 0
        )
        .map(role => role.roleId);

      return searchTerm
        ? items.filter(item => item.includes(searchTerm))
        : items;
    },
    {
      serializer: ([roles, selectedScope, searchTerm]) =>
        `${sorted(roles).join('-')}-${selectedScope}-${searchTerm}`,
    }
  );

  renderItem = ({
    index,
    style,
    ariaAttributes,
    items,
    selectedScope,
    classes,
  }) => {
    const item = items[index];
    const iconSize = 16;

    return (
      <div {...ariaAttributes}>
        <Link
          to={
            selectedScope
              ? `/auth/roles/${encodeURIComponent(item)}`
              : `/auth/scopes/${encodeURIComponent(item)}`
          }>
          <ListItemButton className={classes.listItemButton} style={style}>
            <WhitespaceHighlight text={item} />
            <LinkIcon size={iconSize} />
          </ListItemButton>
        </Link>
        <Divider
          style={{
            ...style,
            height: 1,
          }}
        />
      </div>
    );
  };

  render() {
    const {
      classes,
      roles,
      searchTerm,
      selectedScope,
      noItemsMessage,
      ...props
    } = this.props;
    const filteredItems = this.createSortedRolesScopes(
      roles,
      selectedScope,
      searchTerm
    );
    const windowHeight = window.innerHeight;
    const tableHeight = windowHeight > 400 ? 0.8 * windowHeight : 400;
    const itemCount = filteredItems.length;

    return itemCount ? (
      <List dense {...props}>
        <VirtualList
          style={{ height: tableHeight }}
          rowCount={itemCount}
          rowHeight={48}
          rowComponent={this.renderItem}
          rowProps={{ items: filteredItems, selectedScope, classes }}
        />
      </List>
    ) : (
      <Typography variant="body2" className={classes.noRolesText}>
        {searchTerm
          ? `No roles available for search term ${searchTerm}.`
          : noItemsMessage}
      </Typography>
    );
  }
}
