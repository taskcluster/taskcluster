import React from 'react';
import { bool, func } from 'prop-types';
import { makeStyles } from 'tss-react/mui';
import Typography from '@mui/material/Typography';
import Button from '@mui/material/Button';
import Markdown from '../../../Markdown';
import { schema } from '../../utils/prop-types';

const useStyles = makeStyles()(theme => ({
  container: {
    backgroundColor: theme.palette.background.paper,
    color: theme.palette.text.primary,
    padding: `${theme.spacing(1.5)} ${theme.spacing(1)}`,
  },
  title: {
    color: theme.palette.text.primary,
    margin: 0,
  },
  description: {
    color: theme.palette.text.primary,
  },
  button: {
    margin: theme.spacing(1),
  },
}));

function Header({ schema, sourceMode, toggleMode }) {
  /**
   * Generate classes to define overall style for the schema table.
   */
  const { classes } = useStyles();

  return (
    <div className={classes.container}>
      <Typography component="div" variant="h6" className={classes.title}>
        {schema.title && <Markdown inline>{schema.title}</Markdown>}

        <Button
          className={classes.button}
          color="secondary"
          size="small"
          onClick={toggleMode}>
          {sourceMode ? 'hide' : 'show'} source
        </Button>
      </Typography>
      {schema.description && (
        <Typography
          component="div"
          variant="subtitle2"
          className={classes.description}>
          <Markdown>{schema.description}</Markdown>
        </Typography>
      )}
    </div>
  );
}

Header.propTypes = {
  schema: schema.isRequired,
  sourceMode: bool.isRequired,
  toggleMode: func.isRequired,
};

export default React.memo(Header);
