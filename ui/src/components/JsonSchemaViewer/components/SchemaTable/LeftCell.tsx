import { Fragment } from 'react';
import Box from '@mui/material/Box';
import ButtonBase from '@mui/material/ButtonBase';
import { styled } from '@mui/material/styles';
import Tooltip from '@mui/material/Tooltip';
import Typography from '@mui/material/Typography';
import WarningIcon from 'mdi-react/AlertOutlineIcon';
import ShrinkIcon from 'mdi-react/MenuDownIcon';
import ExpandIcon from 'mdi-react/MenuRightIcon';
import {
  BRACKET_SYMBOLS,
  COMBINATION_SYMBOLS,
  COMBINATION_TYPES,
  LITERAL_TYPES,
  NESTED_TYPES,
  TOOLTIP_DESCRIPTIONS,
} from '../../utils/constants';

export interface LeftCellProps {
  name?: string;
  type?: string | string[];
  required?: boolean;
  contains?: boolean;
  depth: number;
  expanded?: boolean;
  /** Expands or shrinks the `$ref` of the row. Only set for `$ref` rows. */
  onToggle?: () => void;
}

const bracketTypes = [
  ...NESTED_TYPES,
  LITERAL_TYPES.array,
  LITERAL_TYPES.object,
];
const combinationTypes = [
  ...COMBINATION_TYPES,
  ...COMBINATION_TYPES.map(type => LITERAL_TYPES[type]),
];

const TypeCode = styled('code')(({ theme }) => ({
  backgroundColor: theme.palette.text.primary,
  color: theme.palette.getContrastText(theme.palette.text.primary),
  padding: `0 ${theme.spacing(0.5)}`,
  fontSize: theme.typography.subtitle2.fontSize,
  fontWeight: theme.typography.subtitle2.fontWeight,
  fontFamily: 'monospace',
}));

const Prefix = styled('span')(({ theme }) => ({
  color: theme.palette.error.main,
  padding: `0 ${theme.spacing(0.5)}`,
}));

function TypeSymbol({ type }: { type: LeftCellProps['type'] }) {
  if (!type) {
    return (
      <Tooltip title={TOOLTIP_DESCRIPTIONS.noType}>
        <Box component="span" sx={{ display: 'flex', alignItems: 'center' }}>
          <WarningIcon />
        </Box>
      </Tooltip>
    );
  }

  /**
   * In case of an array of types (multiple types),
   * create an array of type symbols with highlighted text format,
   * with each symbol separated with a comma with each other.
   */
  if (Array.isArray(type)) {
    return type.map((eachType, i) => (
      <Fragment key={eachType}>
        {i > 0 && <span>,</span>}
        <TypeCode>{eachType}</TypeCode>
      </Fragment>
    ));
  }

  /**
   * Types with nested structures use a single bracket symbol.
   * (either for opening a bracket or closing a bracket)
   */
  if (bracketTypes.includes(type)) {
    return BRACKET_SYMBOLS[type];
  }

  if (combinationTypes.includes(type)) {
    return (
      <Box component="span" sx={{ color: 'text.hint' }}>
        {COMBINATION_SYMBOLS[type]}
      </Box>
    );
  }

  return <TypeCode>{type}</TypeCode>;
}

export default function LeftCell({
  name,
  type,
  required,
  contains,
  depth,
  expanded = false,
  onToggle,
}: LeftCellProps) {
  const content = (
    <Typography
      component="span"
      variant="subtitle2"
      sx={{
        display: 'flex',
        flexWrap: 'wrap',
        alignItems: 'center',
        my: 1,
        ml: { xs: depth, sm: depth * 2 },
      }}>
      {name && (
        <Box
          component="span"
          sx={{ mr: 0.5, fontFamily: 'monospace', overflowWrap: 'anywhere' }}>
          {`${name}:`}
        </Box>
      )}
      <TypeSymbol type={type} />
      {required ? (
        <Tooltip title={TOOLTIP_DESCRIPTIONS.required}>
          <Prefix>*</Prefix>
        </Tooltip>
      ) : (
        contains && (
          <Tooltip title={TOOLTIP_DESCRIPTIONS.contains}>
            <Prefix>⊃</Prefix>
          </Tooltip>
        )
      )}
      {onToggle && (
        <Box
          component="span"
          aria-hidden
          className="chevron"
          sx={{ display: 'flex', ml: 1, p: '5px', borderRadius: '50%' }}>
          {expanded ? <ShrinkIcon size={24} /> : <ExpandIcon size={24} />}
        </Box>
      )}
    </Typography>
  );

  if (!onToggle) {
    return content;
  }

  return (
    <ButtonBase
      aria-expanded={expanded}
      onClick={onToggle}
      sx={{
        display: 'flex',
        width: '100%',
        justifyContent: 'flex-start',
        textAlign: 'left',
        '&:hover .chevron': { bgcolor: 'action.hover' },
        '&.Mui-focusVisible .chevron': { bgcolor: 'action.focus' },
      }}>
      {content}
    </ButtonBase>
  );
}
