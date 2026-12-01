import {
  forwardRef,
  type HTMLAttributes,
  type ReactNode,
  type Ref,
} from 'react';
import ListItem from '@mui/material/ListItem';
import ListItemButton from '@mui/material/ListItemButton';
import type { SxProps, Theme } from '@mui/material/styles';
import Link from '../../utils/Link';

export interface TableCellItemProps extends HTMLAttributes<HTMLElement> {
  children: ReactNode;
  to?: string;
}

const itemSx: SxProps<Theme> = theme => ({
  ...theme.mixins.listItemButton,
  display: 'inline-flex',
  justifyContent: 'space-between',
  verticalAlign: 'middle',
  boxSizing: 'border-box',
  width: `calc(100% + ${theme.spacing(1)})`,
  marginLeft: theme.spacing(-1),
  padding: theme.spacing(1),
});

const TableCellItem = forwardRef<HTMLElement, TableCellItemProps>(
  function TableCellItem({ children, to, ...props }, ref) {
    if (to !== undefined) {
      return (
        <ListItemButton
          ref={ref as Ref<HTMLAnchorElement>}
          component={Link}
          to={to}
          sx={itemSx}
          {...props}>
          {children}
        </ListItemButton>
      );
    }

    if (props.onClick) {
      return (
        <ListItemButton ref={ref} component="span" sx={itemSx} {...props}>
          {children}
        </ListItemButton>
      );
    }

    return (
      <ListItem ref={ref} component="span" sx={itemSx} {...props}>
        {children}
      </ListItem>
    );
  }
);

export default TableCellItem;
