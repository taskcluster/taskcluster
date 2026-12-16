import React from 'react';
import withStyles from '../../utils/withStyles';
import MuiSpeedDialAction, {
  speedDialActionClasses,
} from '@mui/material/SpeedDialAction';
import { mergeSlotProps } from '@mui/material/utils';
import classNames from 'classnames';
import { string, bool, oneOf } from 'prop-types';
import { withAuth } from '../../utils/Auth';

const opaqueDisabledBackground = theme => ({
  backgroundColor: theme.palette.background.paper,
  backgroundImage: `linear-gradient(${theme.palette.action.disabledBackground}, ${theme.palette.action.disabledBackground})`,
});
const styles = withStyles(theme => ({
  secondary: {
    ...theme.mixins.secondaryIcon,
  },
  error: {
    ...theme.mixins.errorIcon,
  },
  success: {
    ...theme.mixins.successIcon,
  },
}));

/**
 * A Material UI SpeedDialAction augmented with application specific props.
 */
function SpeedDialAction(props) {
  const {
    classes,
    className,
    color = 'secondary',
    requiresAuth = false,
    FabProps,
    slotProps,
    user,
    onAuthorize,
    onUnauthorize,
    getCredentials,
    tooltipTitle,
    tooltipOpen,
    ...rest
  } = props;
  const other = {};
  const lackingAuth = requiresAuth && !user;
  const fabProps = {
    ...FabProps,
    ...(lackingAuth ? { disabled: true } : {}),
  };
  const tooltipProps = mergeSlotProps(slotProps?.tooltip, {
    open: tooltipOpen,
    title:
      tooltipTitle && lackingAuth
        ? `${tooltipTitle} (Auth Required)`
        : tooltipTitle,
  });

  if (fabProps.disabled) {
    // Remove material-ui disabled prop warning
    // https://github.com/mui-org/material-ui/issues/15216
    other.component = 'span';

    // The onclick currently gets triggered when the button is disabled.
    // Remove onClick until it gets fixed upstream.
    delete rest.onClick;
  }

  return (
    <MuiSpeedDialAction
      className={classNames(classes[color], className)}
      sx={theme => ({
        [`& .${speedDialActionClasses.fab}.Mui-disabled`]:
          opaqueDisabledBackground(theme),
        [`& .${speedDialActionClasses.staticTooltipLabel}`]: {
          whiteSpace: 'nowrap',
          ...(fabProps.disabled
            ? {
                ...opaqueDisabledBackground(theme),
                color: theme.palette.action.disabled,
              }
            : {
                backgroundColor: theme.palette[color].main,
                color: theme.palette.secondary.contrastText,
              }),
        },
      })}
      {...rest}
      slotProps={{
        ...slotProps,
        fab: { ...slotProps?.fab, ...fabProps },
        tooltip: tooltipProps,
      }}
      {...other}
    />
  );
}

SpeedDialAction.propTypes = {
  /** The CSS class name of the wrapper element */
  className: string,
  /** Color of the button and of its static tooltip label */
  color: oneOf(['secondary', 'error', 'success']),
  /** If true, the button will be disabled if the user is not authenticated */
  requiresAuth: bool,
};

export default withAuth(styles(SpeedDialAction));
