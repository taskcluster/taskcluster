import type { ComponentProps } from 'react';
import MuiButton, {
  type ButtonProps as MuiButtonProps,
} from '@mui/material/Button';
import Link from '../../utils/Link';
import ButtonTooltip, { useAuthButton } from './ButtonTooltip';

export interface ButtonProps extends MuiButtonProps {
  requiresAuth?: boolean;
  tooltip?: string;
  spanProps?: ComponentProps<'span'>;
  to?: string;
}

export default function Button({
  requiresAuth = false,
  tooltip,
  spanProps,
  to,
  disabled,
  ...props
}: ButtonProps) {
  const auth = useAuthButton(requiresAuth, disabled, tooltip);

  return (
    <ButtonTooltip title={auth.label} spanProps={spanProps}>
      {to === undefined ? (
        <MuiButton
          aria-label={auth.label}
          {...props}
          disabled={auth.disabled}
        />
      ) : (
        <MuiButton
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
