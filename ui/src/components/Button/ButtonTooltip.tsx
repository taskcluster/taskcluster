import type { ComponentProps, ReactElement } from 'react';
import { type SxProps, styled, type Theme } from '@mui/material/styles';
import Tooltip from '@mui/material/Tooltip';
import { useAuth } from '../../utils/Auth';

/**
 * Returns the `disabled` state and the tooltip label of a button that may
 * require a user to be signed in.
 */
export function useAuthButton(
  requiresAuth: boolean,
  disabled?: boolean,
  tooltip?: string
) {
  const { user } = useAuth();
  const lackingAuth = requiresAuth && !user;

  return {
    disabled: lackingAuth || disabled,
    label: tooltip && lackingAuth ? `${tooltip} (Auth Required)` : tooltip,
  };
}

const Span = styled('span')();

export interface ButtonTooltipProps {
  title?: string;
  spanProps?: ComponentProps<'span'>;
  spanSx?: SxProps<Theme>;
  children: ReactElement;
}

export default function ButtonTooltip({
  title,
  spanProps,
  spanSx,
  children,
}: ButtonTooltipProps) {
  if (!title) {
    return children;
  }

  return (
    <Tooltip title={title} describeChild>
      <Span sx={spanSx} {...spanProps}>
        {children}
      </Span>
    </Tooltip>
  );
}
