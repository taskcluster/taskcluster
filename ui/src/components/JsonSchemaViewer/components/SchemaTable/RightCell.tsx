import { Fragment } from 'react';
import Box from '@mui/material/Box';
import Chip from '@mui/material/Chip';
import Tooltip from '@mui/material/Tooltip';
import Typography from '@mui/material/Typography';
import InfoIcon from 'mdi-react/InformationOutlineIcon';
import Markdown from '../../../Markdown';
import type { JsonSchema } from '../../types';
import { SKIP_KEYWORDS, TOOLTIP_DESCRIPTIONS } from '../../utils/constants';

const tooltipDescriptions: Record<string, string> = TOOLTIP_DESCRIPTIONS;

export interface RightCellProps {
  schema: JsonSchema;
}

/**
 * Typecast the keyword's property to string format for proper display.
 */
function formatValue(value: unknown) {
  if (Array.isArray(value)) {
    return value.length === 0 ? '[ ]' : String(value);
  }

  if (typeof value === 'object' && value !== null) {
    return '{ }';
  }

  return String(value);
}

function KeywordChip({ keyword, value }: { keyword: string; value: unknown }) {
  /**
   * If keyword's property is defined complex, display the chip within
   * a tooltip to inform users to refer to the source for more details.
   */
  if (
    typeof value === 'object' &&
    value !== null &&
    !Array.isArray(value) &&
    Object.keys(value).length > 0
  ) {
    return (
      <Tooltip title={tooltipDescriptions[keyword]}>
        <Chip
          label={keyword}
          icon={<InfoIcon fontSize="inherit" />}
          size="small"
          variant="outlined"
        />
      </Tooltip>
    );
  }

  return (
    <Chip
      label={`${keyword}: ${formatValue(value)}`}
      size="small"
      variant="outlined"
    />
  );
}

export default function RightCell({ schema }: RightCellProps) {
  /**
   * Identify keywords that define specifications of the given schema.
   * (skip over keywords that do not need to be displayed).
   * Each keyword will be displayed as a chip.
   */
  const specKeywords = Object.keys(schema).filter(
    key => !SKIP_KEYWORDS.includes(key)
  );

  return (
    <>
      {(schema.title || schema.description) && (
        <Box sx={{ my: 1 }}>
          {schema.title && (
            <Typography variant="subtitle2">
              <strong>
                <Markdown inline>{schema.title}</Markdown>
              </strong>
            </Typography>
          )}
          {schema.description && (
            <Typography component="div" variant="body2">
              <Markdown>{schema.description}</Markdown>
            </Typography>
          )}
        </Box>
      )}
      {specKeywords.length > 0 && (
        <Box sx={{ my: 1 }}>
          {specKeywords.map(keyword => (
            <Fragment key={keyword}>
              <KeywordChip keyword={keyword} value={schema[keyword]} />
              <wbr />
            </Fragment>
          ))}
        </Box>
      )}
    </>
  );
}
