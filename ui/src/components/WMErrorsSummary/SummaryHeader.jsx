import React from 'react';
import { Box, Button, TextField, Typography } from '@mui/material';
import { endOfDay, format, parseISO, startOfDay } from 'date-fns';

function RangeBound({ label, value, onChange, end = false }) {
  const date = value ? new Date(value) : null;
  const day = date ? format(date, 'yyyy-MM-dd') : '';
  const defaultTime = end ? endOfDay : startOfDay;
  const time =
    date && date.getTime() !== defaultTime(date).getTime()
      ? format(date, 'HH:mm')
      : '';

  const update = (day, time) => {
    if (!day) {
      onChange(null);
      return;
    }

    onChange(time ? parseISO(`${day}T${time}`) : defaultTime(parseISO(day)));
  };

  return (
    <Box sx={{ display: 'flex', gap: 1, flexWrap: 'wrap' }}>
      <TextField
        label={label}
        type="date"
        value={day}
        onChange={event => update(event.target.value, time)}
        slotProps={{ inputLabel: { shrink: true } }}
      />
      <TextField
        label="Time"
        type="time"
        disabled={!day}
        value={time}
        onChange={event => update(day, event.target.value)}
        slotProps={{
          inputLabel: { shrink: true },
          htmlInput: { 'aria-label': `${label} time` },
        }}
      />
    </Box>
  );
}

export default function SummaryHeader({
  from,
  to,
  onFromChange,
  onToChange,
  onClear,
}) {
  return (
    <Box
      sx={{
        display: 'flex',
        alignItems: 'center',
        justifyContent: 'space-between',
        flexWrap: 'wrap',
        gap: 2,
        my: 2,
      }}>
      <Typography variant="h6">Summary</Typography>
      <Box
        sx={{
          display: 'flex',
          alignItems: 'center',
          flexWrap: 'wrap',
          gap: 2,
        }}>
        <RangeBound label="From" value={from} onChange={onFromChange} />
        <RangeBound label="To" value={to} onChange={onToChange} end />
        {(from || to) && (
          <Button variant="outlined" size="small" onClick={onClear}>
            Clear range
          </Button>
        )}
      </Box>
    </Box>
  );
}
