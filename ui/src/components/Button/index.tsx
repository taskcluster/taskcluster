import type { ComponentProps } from 'react';
import MuiButton, {
  type ButtonProps as MuiButtonProps,
} from '@mui/material/Button';
import ButtonTooltip, { useAuthButton } from './ButtonTooltip';

export interface ButtonProps extends MuiButtonProps {
  requiresAuth?: boolean;
  tooltip?: string;
  spanProps?: ComponentProps<'span'>;
}

export default function Button({
  requiresAuth = false,
  tooltip,
  spanProps,
  disabled,
  ...props
}: ButtonProps) {
  const auth = useAuthButton(requiresAuth, disabled, tooltip);

  return (
    <ButtonTooltip title={auth.label} spanProps={spanProps}>
      <MuiButton aria-label={auth.label} {...props} disabled={auth.disabled} />
    </ButtonTooltip>
  );
}
