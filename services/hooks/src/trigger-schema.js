import Ajv from 'ajv';
import addFormats from 'ajv-formats';

const createAjv = () => {
  const ajv = new Ajv.default({ validateFormats: true, verbose: true, allErrors: true });
  addFormats(ajv);
  return ajv;
};

export const validateTriggerSchema = triggerSchema => {
  const ajv = createAjv();
  try {
    ajv.compile(triggerSchema);
    return null;
  } catch (err) {
    const errors = ajv.errors?.map(error => ` * Property ${error.instancePath} ${error.message}`);
    return `triggerSchema is not a valid JSON schema:\n${errors?.join('\n') || err.message}`;
  }
};

export const validateTriggerPayload = (triggerSchema, payload) => {
  const ajv = createAjv();
  const validate = ajv.compile(triggerSchema);
  return validate(payload) ? null : ajv.errorsText(validate.errors, { separator: '; ' });
};
