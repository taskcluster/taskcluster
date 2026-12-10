import MuiFab, { type FabProps as MuiFabProps } from '@mui/material/Fab';
import type { Theme } from '@mui/material/styles';
import Link from '../../utils/Link';
import ButtonTooltip, { useAuthButton } from '../Button/ButtonTooltip';

export interface FabProps extends Omit<MuiFabProps, 'variant' | 'slot'> {
  requiresAuth?: boolean;
  tooltip: string;
  /** Position from the bottom right corner, 0 being the corner itself */
  slot?: number;
  to?: string;
}

const SLOT_WIDTH = 64;

export default function Fab({
  requiresAuth = false,
  tooltip,
  slot = 0,
  to,
  disabled,
  ...props
}: FabProps) {
  const auth = useAuthButton(requiresAuth, disabled, tooltip);
  const spanSx = (theme: Theme) => ({
    ...theme.mixins.fab,
    right: Number(theme.mixins.fab.right) + slot * SLOT_WIDTH,
    zIndex: theme.zIndex.fab,
  });

  return (
    <ButtonTooltip title={auth.label} spanSx={spanSx}>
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
