import type { ComponentProps } from 'react';
import MuiFab, { type FabProps as MuiFabProps } from '@mui/material/Fab';
import ButtonTooltip, { useAuthButton } from '../Button/ButtonTooltip';

export interface FabProps extends Omit<MuiFabProps, 'variant'> {
  requiresAuth?: boolean;
  tooltip: string;
  spanProps?: ComponentProps<'span'>;
}

export default function Fab({
  requiresAuth = false,
  tooltip,
  spanProps,
  disabled,
  ...props
}: FabProps) {
  const auth = useAuthButton(requiresAuth, disabled, tooltip);

  return (
    <ButtonTooltip title={auth.label} spanProps={spanProps}>
      <MuiFab aria-label={auth.label} {...props} disabled={auth.disabled} />
    </ButtonTooltip>
  );
}
