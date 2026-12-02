import { format, isValid } from 'date-fns';
import TextField, { type TextFieldProps } from '@mui/material/TextField';
import { mergeSlotProps } from '@mui/material/utils';

type DateInput = Date | string | null;

export type DatePickerProps = Omit<
  TextFieldProps,
  'value' | 'onChange' | 'type'
> & {
  value?: DateInput;
  maxDate?: DateInput;
  onChange: (value: Date | null) => void;
};

const toDate = (value?: DateInput) => {
  const parsed = value ? new Date(value) : null;

  return isValid(parsed) ? parsed : null;
};

const toInputValue = (value: Date | null) =>
  value ? format(value, "yyyy-MM-dd'T'HH:mm") : '';

/**
 * Display a native datetime picker
 */
export default function DatePicker({
  name,
  value,
  maxDate,
  onChange,
  slotProps,
  ...props
}: DatePickerProps) {
  const parsed = toDate(value);

  return (
    <>
      {name && (
        <input
          type="hidden"
          name={name}
          value={parsed ? parsed.toISOString() : ''}
        />
      )}
      <TextField
        type="datetime-local"
        value={toInputValue(parsed)}
        onChange={e => onChange(toDate(e.target.value))}
        {...props}
        slotProps={{
          ...slotProps,
          htmlInput: mergeSlotProps(slotProps?.htmlInput, {
            max: toInputValue(toDate(maxDate)) || undefined,
          }),
          inputLabel: mergeSlotProps(slotProps?.inputLabel, { shrink: true }),
        }}
      />
    </>
  );
}
