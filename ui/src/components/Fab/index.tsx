import type { ComponentProps } from 'react';
import MuiFab, { type FabProps as MuiFabProps } from '@mui/material/Fab';
import Link from '../../utils/Link';
import ButtonTooltip, { useAuthButton } from '../Button/ButtonTooltip';

export interface FabProps extends Omit<MuiFabProps, 'variant'> {
  requiresAuth?: boolean;
  tooltip: string;
  spanProps?: ComponentProps<'span'>;
  to?: string;
}

export default function Fab({
  requiresAuth = false,
  tooltip,
  spanProps,
  to,
  disabled,
  ...props
}: FabProps) {
  const auth = useAuthButton(requiresAuth, disabled, tooltip);

  return (
    <ButtonTooltip title={auth.label} spanProps={spanProps}>
      {to === undefined ? (
        <MuiFab aria-label={auth.label} {...props} disabled={auth.disabled} />
      ) : (
        <MuiFab
          component={Link}
          to={to}
          aria-label={auth.label}
          {...props}
          disabled={auth.disabled}
        />
      )}
    </ButtonTooltip>
  );
}
