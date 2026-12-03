import type { SxProps, Theme } from '@mui/material/styles';
import Typography from '@mui/material/Typography';
import { kebabCase } from 'change-case';
import {
  type ComponentPropsWithoutRef,
  isValidElement,
  type ReactNode,
} from 'react';
import { FIRST_CHILD } from '../../../../utils/constants';

export type HeadingType = 'h1' | 'h2' | 'h3' | 'h4' | 'h5' | 'h6';

export interface HeaderWithAnchorProps extends ComponentPropsWithoutRef<'h1'> {
  type?: HeadingType;
}

const variants = {
  h1: 'h4',
  h2: 'h5',
  h3: 'h6',
  h4: 'subtitle2',
  h5: 'subtitle2',
  h6: 'subtitle2',
} as const;

const sx: SxProps<Theme> = theme => ({
  color: theme.palette.text.primary,
  marginTop: theme.spacing(4),
  [`&${FIRST_CHILD}`]: {
    marginTop: 0,
  },
  '& .anchor-link-style': {
    display: 'none',
  },
  '&:hover .anchor-link-style': {
    display: 'inline',
    padding: `0 ${theme.spacing(1)}`,
    color: theme.palette.text.hint,
    '&:hover': {
      color: theme.palette.text.primary,
    },
  },
  '& code': {
    fontSize: 'inherit',
    lineHeight: 'inherit',
    wordBreak: 'break-word',
  },
});

function childrenToText(node: ReactNode): string {
  if (typeof node === 'string' || typeof node === 'number') {
    return String(node);
  }

  if (Array.isArray(node)) {
    return node.map(childrenToText).join('');
  }

  if (isValidElement<{ children?: ReactNode }>(node)) {
    return childrenToText(node.props.children);
  }

  return '';
}

/**
 * A heading with an anchor link to itself.
 */
export default function HeaderWithAnchor({
  type = 'h1',
  id,
  children,
  ...props
}: HeaderWithAnchorProps) {
  const anchorId = id || kebabCase(childrenToText(children));

  return (
    <Typography
      gutterBottom
      id={anchorId}
      component={type}
      variant={variants[type]}
      sx={sx}
      {...props}>
      {children}
      <span>&nbsp;</span>
      <a className="anchor-link-style" href={`#${anchorId}`}>
        #
      </a>
    </Typography>
  );
}
