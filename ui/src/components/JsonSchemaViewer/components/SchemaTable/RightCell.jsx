import React, { Fragment } from 'react';
import { makeStyles } from 'tss-react/mui';
import { isEmpty } from 'ramda';
import classNames from 'classnames';
import InfoIcon from 'mdi-react/InformationOutlineIcon';
import Typography from '@mui/material/Typography';
import Markdown from '../../../Markdown';
import Chip from '@mui/material/Chip';
import Tooltip from '@mui/material/Tooltip';
import { basicTreeNode } from '../../utils/prop-types';
import { SKIP_KEYWORDS, TOOLTIP_DESCRIPTIONS } from '../../utils/constants';

const useStyles = makeStyles()(theme => ({
  typography: {
    color: theme.palette.text.primary,
  },
  infoBlock: {
    marginTop: theme.spacing(1),
    marginBottom: theme.spacing(1),
  },
}));

function RightCell({ treeNode }) {
  const { schema } = treeNode;
  const { classes } = useStyles();
  /**
   * Identify keywords that define specifications of the given schema.
   * (skip over keywords that do not need to be displayed).
   * Each keyword will be displayed as a chip.
   */
  const specKeywords = Object.keys(schema).filter(
    key => !SKIP_KEYWORDS.includes(key)
  );

  /**
   * Create a chip to display keyword properties.
   * This is used to display specification keywords.
   */
  function createKeywordChip(keyword) {
    /**
     * If keyword's property is defined complex, display the chip within
     * a tooltip to inform users to refer to the source for more details.
     */
    if (
      typeof schema[keyword] === 'object' &&
      !Array.isArray(schema[keyword]) &&
      !isEmpty(schema[keyword])
    ) {
      /**
       * Generate tooltip descriptions to match the keyword.
       */
      const tooltipTitle = TOOLTIP_DESCRIPTIONS[keyword];
      const infoIcon = <InfoIcon fontSize="inherit" />;

      return (
        <Fragment key={keyword}>
          <Tooltip key={keyword} title={tooltipTitle}>
            <Chip
              label={keyword}
              icon={infoIcon}
              size="small"
              variant="outlined"
            />
          </Tooltip>
          <wbr />
        </Fragment>
      );
    }

    /**
     * Typecast the keyword's property to string format for proper display.
     */
    const keyValue = (function keyValueToString(key) {
      if (Array.isArray(schema[keyword])) {
        if (schema[keyword].length === 0) {
          return '[ ]';
        }

        return schema[keyword];
      }

      if (
        typeof schema[keyword] === 'object' &&
        Object.keys(schema[keyword].length === 0)
      ) {
        return '{ }';
      }

      return schema[key];
    })(keyword);

    return (
      <Fragment key={keyword}>
        <Chip
          label={`${keyword}: ${keyValue}`}
          size="small"
          variant="outlined"
        />
        <wbr />
      </Fragment>
    );
  }

  /**
   * Each specification keyword is displayed as a chip.
   */
  function createKeywordChips() {
    return (
      <div className={classNames(classes.typography, classes.infoBlock)}>
        {specKeywords.map(keyword => createKeywordChip(keyword))}
      </div>
    );
  }

  /**
   * Display the title keyword in a single line.
   */
  function createTitle() {
    return (
      schema.title && (
        <Typography className={classes.typography} variant="subtitle2">
          <strong>
            <Markdown inline>{schema.title}</Markdown>
          </strong>
        </Typography>
      )
    );
  }

  /**
   * Display the descriptive keyword in a single line.
   */
  function createDescription() {
    return (
      schema.description && (
        <Typography
          component="div"
          className={classes.typography}
          variant="body2">
          <Markdown>{schema.description}</Markdown>
        </Typography>
      )
    );
  }

  return (
    <div>
      {(schema.title || schema.description) && (
        <div className={classes.infoBlock}>
          {createTitle()}
          {createDescription()}
        </div>
      )}
      {specKeywords.length > 0 && createKeywordChips()}
    </div>
  );
}

RightCell.propTypes = {
  /**
   * Tree node object data structure.
   */
  treeNode: basicTreeNode.isRequired,
};

export default React.memo(RightCell);
