import Paper from '@mui/material/Paper';
import { alpha, type SxProps, type Theme } from '@mui/material/styles';
import { createContext, type ReactNode } from 'react';
import { FIRST_CHILD } from '../../utils/constants';
import {
  type SiteSpecificVariable,
  siteSpecificVariables,
  substituteSiteSpecific,
} from '../../utils/siteSpecific';

export const SiteSpecificContext = createContext<
  ((text: string) => string) | null
>(null);

const sx: SxProps<Theme> = theme => ({
  borderLeft: `5px solid ${theme.palette.specific.dark}`,
  backgroundColor: alpha(theme.palette.specific.main, 0.2),
  padding: `${theme.spacing(1)} ${theme.spacing(3)}`,
  margin: `${theme.spacing(3)} 0`,
  [`& > ${FIRST_CHILD}`]: {
    marginTop: 0,
  },
  '& > :last-child': {
    marginBottom: 0,
  },
  '& a': theme.mixins.link,
});

export interface SiteSpecificProps {
  requires?: SiteSpecificVariable[];
  showIfNotSet?: SiteSpecificVariable[];
  children: ReactNode;
}

export default function SiteSpecific({
  requires,
  showIfNotSet,
  children,
}: SiteSpecificProps) {
  const variables = siteSpecificVariables();

  if (requires?.some(v => !variables[v])) {
    return null;
  }

  if (showIfNotSet?.every(v => variables[v])) {
    return null;
  }

  return (
    <SiteSpecificContext.Provider
      value={text => substituteSiteSpecific(text, variables)}>
      <Paper square sx={sx}>
        {children}
      </Paper>
    </SiteSpecificContext.Provider>
  );
}

export interface SiteLinkProps {
  name: SiteSpecificVariable;
  path?: string;
  children?: ReactNode;
}

export function SiteLink({ name, path = '', children }: SiteLinkProps) {
  const value = siteSpecificVariables()[name];
  if (!value) {
    return null;
  }

  const href = `${value}${path}`;
  return (
    <a href={href} target="_blank" rel="noopener noreferrer">
      {children || href}
    </a>
  );
}
