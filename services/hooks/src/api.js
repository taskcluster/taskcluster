import { CronExpressionParser as parser } from 'cron-parser';
import taskcluster from '@taskcluster/client';
import { APIBuilder, paginateResults } from '@taskcluster/lib-api';
import { UNIQUE_VIOLATION } from '@taskcluster/lib-postgres';
import scopeUtils from 'taskcluster-lib-scopes';
import nextDate from '../src/nextdate.js';
import _ from 'lodash';
import Ajv from 'ajv';
import addFormats from 'ajv-formats';
import { hookUtils } from './utils.js';
import { validateTriggerPayload } from './trigger-schema.js';

export const AUDIT_ENTRY_TYPE = Object.freeze({
  HOOK: {
    CREATED: 'created',
    UPDATED: 'updated',
    DELETED: 'deleted',
  },
});

const SLUGID_PATTERN = /^[A-Za-z0-9_-]{8}[Q-T][A-Za-z0-9_-][CGKOSWaeimquy26-][A-Za-z0-9_-]{10}[AQgw]$/;

const builder = new APIBuilder({
  title: 'Hooks Service',
  description: ['The hooks service provides a mechanism for creating tasks in response to events.', ''].join('\n'),
  serviceName: 'hooks',
  apiVersion: 'v1',
  params: {
    hookGroupId: /^[a-zA-Z0-9-_]{1,1000}$/,
    hookId: /^[a-zA-Z0-9-_/]{1,1000}$/,
  },
  context: ['db', 'taskcreator', 'publisher', 'denylist', 'monitor'],
});

export default builder;

/** Get hook groups **/
builder.declare(
  {
    method: 'get',
    route: '/hooks',
    name: 'listHookGroups',
    scopes: 'hooks:list-hooks:',
    category: 'Hooks',
    output: 'list-hook-groups-response.yml',
    title: 'List hook groups',
    stability: 'stable',
    description: ['This endpoint will return a list of all hook groups with at least one hook.'].join('\n'),
  },
  async function (_req, res) {
    const hookGroups = await this.db.fns.get_hook_groups();
    const groups = hookGroups.map(row => row.hook_group_id);
    return res.reply({ groups });
  }
);

/** Search hooks across all groups **/
builder.declare(
  {
    method: 'get',
    route: '/hooks/search',
    name: 'searchHooks',
    // Authorization is enforced in the handler: the caller must hold
    // `hooks:list-hooks:<hookGroupId>` for at least one group, and results are
    // restricted to the groups they are allowed to list.
    scopes: null,
    category: 'Hooks',
    output: 'search-hooks-response.yml',
    query: {
      ...paginateResults.query,
      limit: /^[1-9][0-9]*$/,
      q: /^.*$/,
    },
    title: 'Search for hooks',
    stability: 'stable',
    description: [
      'Search for hooks by a query string that matches hook group ID or hook ID',
      '(case-insensitive substring match).',
      '',
      'Results are restricted to the hook groups the caller is allowed to list:',
      'a caller holding `hooks:list-hooks:*` (or a broader scope) sees hooks from',
      'all groups, while a caller holding only `hooks:list-hooks:<hookGroupId>`',
      'for specific groups sees hooks from those groups only. A caller with no',
      '`hooks:list-hooks:` scope at all receives an `InsufficientScopes` error.',
      '',
      'By default this endpoint will return up to 100 results. Pass `limit` to',
      'request a different page size (maximum 1000). If more results exist, the',
      'response includes a `continuationToken`; pass it as the `continuationToken`',
      'query parameter on a subsequent request to retrieve the next page.',
    ].join('\n'),
  },
  async function (req, res) {
    const { q } = req.query;

    // Determine which hook groups the caller is allowed to list. A caller with
    // `hooks:list-hooks:*` (or broader) can search everything, signalled to the
    // DB function by a null group restriction. Otherwise we intersect the
    // existing groups with the caller's scopes so prefix-wildcard scopes (e.g.
    // `hooks:list-hooks:project-*`) are handled correctly.
    const scopes = await req.scopes();
    let allowedGroups = null;
    if (!scopeUtils.satisfiesExpression(scopes, 'hooks:list-hooks:*')) {
      // The caller lacks the wildcard, so they must hold at least one
      // `hooks:list-hooks:<hookGroupId>` scope; otherwise they may not search.
      const canListAnyGroup = scopes.some(
        scope =>
          scope === 'hooks:list-hooks:*' ||
          (scope.endsWith('*') && 'hooks:list-hooks:'.startsWith(scope.slice(0, -1))) ||
          scope.startsWith('hooks:list-hooks:')
      );
      if (!canListAnyGroup) {
        return res.reportError(
          'InsufficientScopes',
          'This request requires the `hooks:list-hooks:<hookGroupId>` scope for at ' + 'least one hook group.',
          {}
        );
      }

      // Restrict the search to the existing groups the caller may list. This
      // intersection also resolves prefix-wildcard scopes such as
      // `hooks:list-hooks:project-*` against the real group names.
      const groups = (await this.db.fns.get_hook_groups()).map(row => row.hook_group_id);
      allowedGroups = groups.filter(group => scopeUtils.satisfiesExpression(scopes, `hooks:list-hooks:${group}`));
    }

    const { continuationToken, rows } = await paginateResults({
      query: { ...req.query, limit: req.query.limit ?? '100' },
      fetch: (size, offset) => this.db.fns.search_hooks(q || '', allowedGroups, size, offset),
      maxLimit: 1000,
    });
    const hooks = rows.map(hookUtils.fromDb).map(hookUtils.definition);
    return res.reply({ hooks, continuationToken });
  }
);

/** Get hooks in a given group **/
builder.declare(
  {
    method: 'get',
    route: '/hooks/:hookGroupId',
    name: 'listHooks',
    scopes: 'hooks:list-hooks:<hookGroupId>',
    category: 'Hooks',
    output: 'list-hooks-response.yml',
    title: 'List hooks in a given group',
    stability: 'stable',
    description: ['This endpoint will return a list of all the hook definitions within a', 'given hook group.'].join(
      '\n'
    ),
  },
  async function (req, res) {
    const hooks = (await this.db.fns.get_hooks(req.params.hookGroupId, null, null, null))
      .map(hookUtils.fromDb)
      .map(hookUtils.definition);

    if (hooks.length === 0) {
      return res.reportError('ResourceNotFound', 'No such group', {});
    }
    return res.reply({ hooks: hooks });
  }
);

/** Get hook definition **/
builder.declare(
  {
    method: 'get',
    route: '/hooks/:hookGroupId/:hookId',
    name: 'hook',
    scopes: 'hooks:get:<hookGroupId>:<hookId>',
    output: 'hook-definition.yml',
    title: 'Get hook definition',
    category: 'Hooks',
    stability: 'stable',
    description: ['This endpoint will return the hook definition for the given `hookGroupId`', 'and hookId.'].join(
      '\n'
    ),
  },
  async function (req, res) {
    const { hookGroupId, hookId } = req.params;
    const hook = hookUtils.fromDbRows(await this.db.fns.get_hook(hookGroupId, hookId));

    // Handle the case where the hook doesn't exist
    if (!hook) {
      return res.reportError('ResourceNotFound', 'No such hook', {});
    }

    // Reply with the hook definition
    const definition = hookUtils.definition(hook);
    return res.reply(definition);
  }
);

/** Get hook's current status */
builder.declare(
  {
    method: 'get',
    route: '/hooks/:hookGroupId/:hookId/status',
    name: 'getHookStatus',
    scopes: 'hooks:status:<hookGroupId>/<hookId>',
    output: 'hook-status.yml',
    title: 'Get hook status',
    stability: 'deprecated',
    category: 'Hook Status',
    description: [
      'This endpoint will return the current status of the hook.  This represents a',
      'snapshot in time and may vary from one call to the next.',
      '',
      'This method is deprecated in favor of listLastFires.',
    ].join('\n'),
  },
  async function (req, res) {
    const { hookGroupId, hookId } = req.params;

    const hook = hookUtils.fromDbRows(await this.db.fns.get_hook(hookGroupId, hookId));

    if (!hook) {
      return res.reportError('ResourceNotFound', 'No such hook', {});
    }

    // find the latest entry in the LastFire table for this hook
    let latest = { task_create_time: new Date(1970, 1, 1) };
    const rows = await this.db.fns.get_last_fires_with_task_state(hookGroupId, hookId, 1, 0);
    if (rows.length > 0) {
      latest = rows[0];
    }

    let reply;

    if (!latest.hook_id) {
      reply = { lastFire: { result: 'no-fire' } };
    } else if (latest.result === 'success') {
      reply = {
        lastFire: {
          result: latest.result,
          taskId: latest.task_id,
          time: latest.task_create_time.toJSON(),
        },
      };
    } else {
      let error;
      // sometimes the error is JSON, but sometimes it's not (e.g., too large)
      try {
        error = JSON.parse(latest.error);
      } catch (_) {
        error = { message: latest.error };
      }
      reply = {
        lastFire: {
          result: latest.result,
          error,
          time: latest.task_create_time.toJSON(),
        },
      };
    }

    // Return a schedule only if a schedule is defined
    if (hook.schedule.length > 0) {
      reply.nextScheduledDate = hook.nextScheduledDate.toJSON();
      // Remark: nextTaskId cannot be exposed here, it's a secret.
      // If someone could predict the taskId they could use it to create a task,
      // breaking this service when it attemtps to create a task with the same id.
    }
    return res.reply(reply);
  }
);

/** Create a hook **/
builder.declare(
  {
    method: 'put',
    route: '/hooks/:hookGroupId/:hookId',
    name: 'createHook',
    scopes: { AllOf: ['hooks:modify-hook:<hookGroupId>/<hookId>', 'assume:hook-id:<hookGroupId>/<hookId>'] },
    input: 'create-hook-request.yml',
    output: 'hook-definition.yml',
    title: 'Create a hook',
    stability: 'stable',
    category: 'Hooks',
    description: [
      'This endpoint will create a new hook.',
      '',
      "The caller's credentials must include the role that will be used to",
      'create the task.  That role must satisfy task.scopes as well as the',
      'necessary scopes to add the task to the queue.',
    ].join('\n'),
  },
  async function (req, res) {
    const hookGroupId = req.params.hookGroupId;
    const hookId = req.params.hookId;
    const hookDef = req.body;

    const ajv = new Ajv.default({ validateFormats: true, verbose: true, allErrors: true });
    addFormats(ajv);

    if (req.body.hookGroupId && hookGroupId !== req.body.hookGroupId) {
      return res.reportError('InputError', 'Hook Group Ids do not match', {});
    }

    if (req.body.hookId && hookId !== req.body.hookId) {
      return res.reportError('InputError', 'Hook Ids do not match', {});
    }

    hookDef.hookGroupId = hookGroupId;
    hookDef.hookId = hookId;

    await req.authorize({ hookGroupId, hookId });

    // Validate cron-parser expressions
    for (const schedElement of hookDef.schedule) {
      try {
        parser.parse(schedElement);
      } catch (err) {
        return res.reportError('InputError', '{{message}} in {{schedElement}}', { message: err.message, schedElement });
      }
    }

    // Handle an invalid schema
    const valid = ajv.validateSchema(hookDef.triggerSchema);
    if (!valid) {
      const errors = [];

      for (let index = 0; index < ajv.errors.length; index++) {
        errors.push(` * Property ${ajv.errors[index].dataPath} ${ajv.errors[index].message}`);
      }

      return res.reportError('InputError', '{{message}}', {
        message: `triggerSchema is not a valid JSON schema:\n${errors.join('\n')}`,
      });
    }

    const denied = await isDeniedBinding({
      bindings: hookDef.bindings || [],
      denylist: this.denylist,
    });
    if (denied) {
      return res.reportError('InputError', '{{message}}', {
        message: `One or more of the exchanges below have been denied access to hooks\n${JSON.stringify(hookDef.bindings)}`,
      });
    }

    // Try to create a Hook entity
    try {
      const hook = _.defaults({}, hookDef, {
        bindings: [],
        triggerToken: taskcluster.slugid(),
        lastFire: { result: 'no-fire' },
        nextTaskId: taskcluster.slugid(),
        nextScheduledDate: nextDate(hookDef.schedule),
      });
      await this.db.fns.create_hook(
        hook.hookGroupId,
        hook.hookId,
        hook.metadata,
        hook.task,
        JSON.stringify(hook.bindings),
        JSON.stringify(hook.schedule),
        this.db.encrypt({ value: Buffer.from(hook.triggerToken, 'utf8') }),
        this.db.encrypt({ value: Buffer.from(hook.nextTaskId, 'utf8') }),
        hook.nextScheduledDate,
        hook.triggerSchema
      );

      this.monitor.log.auditEvent({
        service: 'hooks',
        entity: 'hook',
        entityId: `${hookGroupId}/${hookId}`,
        clientId: await req.clientId(),
        action: AUDIT_ENTRY_TYPE.HOOK.CREATED,
      });

      await this.db.fns.insert_hooks_audit_history(
        `${hookGroupId}/${hookId}`,
        await req.clientId(),
        AUDIT_ENTRY_TYPE.HOOK.CREATED
      );
    } catch (err) {
      if (!err || err.code !== UNIQUE_VIOLATION) {
        throw err;
      }
      const existingHook = hookUtils.fromDbRows(await this.db.fns.get_hook(hookGroupId, hookId));

      if (!_.isEqual(hookDef, hookUtils.definition(existingHook))) {
        return res.reportError('RequestConflict', `hook \`${hookGroupId}/${hookId}\` already exists.`, {});
      }
    }

    await this.publisher.hookCreated({ hookGroupId, hookId });

    // Reply with the hook definition
    return res.reply(hookDef);
  }
);

/** Update hook definition**/
builder.declare(
  {
    method: 'post',
    route: '/hooks/:hookGroupId/:hookId',
    name: 'updateHook',
    scopes: { AllOf: ['hooks:modify-hook:<hookGroupId>/<hookId>', 'assume:hook-id:<hookGroupId>/<hookId>'] },
    input: 'create-hook-request.yml',
    output: 'hook-definition.yml',
    title: 'Update a hook',
    stability: 'stable',
    category: 'Hooks',
    description: [
      'This endpoint will update an existing hook.  All fields except',
      '`hookGroupId` and `hookId` can be modified.',
    ].join('\n'),
  },
  async function (req, res) {
    const hookGroupId = req.params.hookGroupId;
    const hookId = req.params.hookId;
    const hookDef = req.body;

    const ajv = new Ajv.default({ validateFormats: true, verbose: true, allErrors: true });
    addFormats(ajv);

    if (req.body.hookGroupId && hookGroupId !== req.body.hookGroupId) {
      return res.reportError('InputError', 'Hook Group Ids do not match', {});
    }

    if (req.body.hookId && hookId !== req.body.hookId) {
      return res.reportError('InputError', 'Hook Ids do not match', {});
    }

    hookDef.hookGroupId = hookGroupId;
    hookDef.hookId = hookId;

    await req.authorize({ hookGroupId, hookId });

    let hook = hookUtils.fromDbRows(await this.db.fns.get_hook(hookGroupId, hookId));

    if (!hook) {
      return res.reportError('ResourceNotFound', 'No such hook', {});
    }

    //Handle an invalid schema
    const valid = ajv.validateSchema(hookDef.triggerSchema);

    if (!valid) {
      const errors = [];

      for (let index = 0; index < ajv.errors.length; index++) {
        errors.push(` * Property ${ajv.errors[index].dataPath} ${ajv.errors[index].message}`);
      }

      return res.reportError('InputError', '{{message}}', {
        message: `triggerSchema is not a valid JSON schema:\n${errors.join('\n')}`,
      });
    }

    // Attempt to modify properties of the hook
    const schedule = hookDef.schedule ? hookDef.schedule : [];
    for (const schedElement of schedule) {
      try {
        parser.parse(schedElement);
      } catch (err) {
        return res.reportError('InputError', '{{message}} in {{schedElement}}', { message: err.message, schedElement });
      }
    }
    hookDef.bindings = _.defaultTo(hookDef.bindings, hook.bindings);

    const denied = await isDeniedBinding({
      bindings: hookDef.bindings,
      denylist: this.denylist,
    });
    if (denied) {
      return res.reportError('InputError', '{{message}}', {
        message: `One or more of the exchanges below have been denied access to hooks\n${JSON.stringify(hookDef.bindings)}`,
      });
    }

    const scheduleChanged = !_.isEqual(schedule, hook.schedule);
    hook = hookUtils.fromDbRows(
      await this.db.fns.update_hook(
        hook.hookGroupId /* hook_group_id */,
        hook.hookId /* hook_id */,
        hookDef.metadata /* metadata */,
        hookDef.task /* task */,
        JSON.stringify(hookDef.bindings) /* bindings */,
        JSON.stringify(schedule) /* schedule */,
        null /* encrypted_trigger_token */,
        scheduleChanged
          ? this.db.encrypt({ value: Buffer.from(taskcluster.slugid(), 'utf8') })
          : null /* encrypted_next_task_id */,
        scheduleChanged ? nextDate(schedule) : null /* next_scheduled_date */,
        hookDef.triggerSchema /* trigger_schema */
      )
    );

    this.monitor.log.auditEvent({
      service: 'hooks',
      entity: 'hook',
      entityId: `${hookGroupId}/${hookId}`,
      clientId: await req.clientId(),
      action: AUDIT_ENTRY_TYPE.HOOK.UPDATED,
    });

    await this.db.fns.insert_hooks_audit_history(
      `${hookGroupId}/${hookId}`,
      await req.clientId(),
      AUDIT_ENTRY_TYPE.HOOK.UPDATED
    );

    const definition = hookUtils.definition(hook);
    await this.publisher.hookUpdated({ hookGroupId, hookId });

    return res.reply(definition);
  }
);

/** Delete hook definition**/
builder.declare(
  {
    method: 'delete',
    route: '/hooks/:hookGroupId/:hookId',
    name: 'removeHook',
    scopes: 'hooks:modify-hook:<hookGroupId>/<hookId>',
    title: 'Delete a hook',
    stability: 'stable',
    category: 'Hooks',
    description: ['This endpoint will remove a hook definition.'].join('\n'),
  },
  async function (req, res) {
    const hookGroupId = req.params.hookGroupId;
    const hookId = req.params.hookId;

    await req.authorize({ hookGroupId, hookId });

    // Remove the resource if it exists
    await this.db.fns.delete_hook(hookGroupId, hookId);

    this.monitor.log.auditEvent({
      service: 'hooks',
      entity: 'hook',
      entityId: `${hookGroupId}/${hookId}`,
      clientId: await req.clientId(),
      action: AUDIT_ENTRY_TYPE.HOOK.DELETED,
    });

    await this.db.fns.insert_hooks_audit_history(
      `${hookGroupId}/${hookId}`,
      await req.clientId(),
      AUDIT_ENTRY_TYPE.HOOK.DELETED
    );
    await this.publisher.hookDeleted({ hookGroupId, hookId });

    await this.db.fns.delete_last_fires(req.params.hookGroupId, req.params.hookId);
    return res.status(200).json({});
  }
);

/** Trigger a hook **/
builder.declare(
  {
    method: 'post',
    route: '/hooks/:hookGroupId/:hookId/trigger',
    name: 'triggerHook',
    scopes: 'hooks:trigger-hook:<hookGroupId>/<hookId>',
    input: 'trigger-hook.yml',
    output: 'trigger-hook-response.yml',
    title: 'Trigger a hook',
    stability: 'stable',
    category: 'Hooks',
    description: [
      'This endpoint will trigger the creation of a task from a hook definition.',
      '',
      "The HTTP payload must match the hook's `triggerSchema`.  If it does, it is",
      'provided as the `payload` property of the JSON-e context used to render the',
      'task template.',
      '',
      'Optionally, a `taskId` can be provided in the payload which the hook task',
      'will use. It must be unique and follow the slugid format.',
    ].join('\n'),
  },
  async function (req, res) {
    const hookGroupId = req.params.hookGroupId;
    const hookId = req.params.hookId;

    await req.authorize({ hookGroupId, hookId });

    const payload = req.body;
    const clientId = await req.clientId();
    const hook = hookUtils.fromDbRows(await this.db.fns.get_hook(hookGroupId, hookId));

    if (!hook) {
      return res.reportError('ResourceNotFound', 'No such hook', {});
    }
    return triggerHookCommon.call(this, { req, res, hook, payload, clientId, firedBy: 'triggerHook' });
  }
);

/** Get secret token for a trigger **/
builder.declare(
  {
    method: 'get',
    route: '/hooks/:hookGroupId/:hookId/token',
    name: 'getTriggerToken',
    scopes: 'hooks:get-trigger-token:<hookGroupId>/<hookId>',
    input: undefined,
    output: 'trigger-token-response.yml',
    title: 'Get a trigger token',
    stability: 'stable',
    category: 'Hooks',
    description: [
      'Retrieve a unique secret token for triggering the specified hook. This',
      'token can be deactivated with `resetTriggerToken`.',
    ].join('\n'),
  },
  async function (req, res) {
    const hookGroupId = req.params.hookGroupId;
    const hookId = req.params.hookId;
    await req.authorize({ hookGroupId, hookId });

    const hook = hookUtils.fromDbRows(await this.db.fns.get_hook(hookGroupId, hookId));

    if (!hook) {
      return res.reportError('ResourceNotFound', 'No such hook', {});
    }

    return res.reply({
      token: this.db.decrypt({ value: hook.triggerToken }).toString('utf8'),
    });
  }
);

/** Reset a trigger token **/
builder.declare(
  {
    method: 'post',
    route: '/hooks/:hookGroupId/:hookId/token',
    name: 'resetTriggerToken',
    scopes: 'hooks:reset-trigger-token:<hookGroupId>/<hookId>',
    input: undefined,
    output: 'trigger-token-response.yml',
    title: 'Reset a trigger token',
    stability: 'stable',
    category: 'Hooks',
    description: [
      'Reset the token for triggering a given hook. This invalidates token that',
      'may have been issued via getTriggerToken with a new token.',
    ].join('\n'),
  },
  async function (req, res) {
    const hookGroupId = req.params.hookGroupId;
    const hookId = req.params.hookId;

    await req.authorize({ hookGroupId, hookId });

    const hook = hookUtils.fromDbRows(await this.db.fns.get_hook(hookGroupId, hookId));

    if (!hook) {
      return res.reportError('ResourceNotFound', 'No such hook', {});
    }

    const triggerToken = taskcluster.slugid();
    hookUtils.fromDbRows(
      await this.db.fns.update_hook(
        hook.hookGroupId /* hook_group_id */,
        hook.hookId /* hook_id */,
        null,
        null,
        null,
        null,
        this.db.encrypt({ value: Buffer.from(triggerToken, 'utf8') }) /* encrypted_trigger_token */,
        null,
        null,
        null
      )
    );

    return res.reply({
      token: triggerToken,
    });
  }
);

/** Trigger hook from a webhook with a token **/
builder.declare(
  {
    method: 'post',
    route: '/hooks/:hookGroupId/:hookId/trigger/:token',
    name: 'triggerHookWithToken',
    input: 'trigger-hook.yml',
    scopes: null,
    output: 'trigger-hook-response.yml',
    title: 'Trigger a hook with a token',
    stability: 'stable',
    category: 'Hooks',
    description: [
      'This endpoint triggers a defined hook with a valid token.',
      '',
      "The HTTP payload must match the hook's `triggerSchema`.  If it does, it is",
      'provided as the `payload` property of the JSON-e context used to render the',
      'task template.',
      '',
      'Optionally, a `taskId` can be provided in the payload which the hook task',
      'will use. It must be unique and follow the slugid format.',
    ].join('\n'),
  },
  async function (req, res) {
    const payload = req.body;
    const { hookGroupId, hookId } = req.params;

    const hook = hookUtils.fromDbRows(await this.db.fns.get_hook(hookGroupId, hookId));

    // Return a 404 if the hook entity doesn't exist
    if (!hook) {
      return res.reportError('ResourceNotFound', 'No such hook', {});
    }

    // Return 401 if the token doesn't exist or doesn't match
    if (req.params.token !== this.db.decrypt({ value: hook.triggerToken }).toString('utf8')) {
      return res.reportError('AuthenticationFailed', 'invalid hook token', {});
    }

    return triggerHookCommon.call(this, { req, res, hook, payload, firedBy: 'triggerHookWithToken' });
  }
);

/**
 * Common implementation of triggerHook and triggerHookWithToken
 */
const triggerHookCommon = async function ({ res, hook, payload, clientId, firedBy }) {
  const context = { firedBy, payload };
  if (clientId) {
    context.clientId = clientId;
  }
  let resp;
  let error;

  const validationError = validateTriggerPayload(hook.triggerSchema, payload);
  if (validationError) {
    return res.reportError('InputError', '{{message}}', {
      message: validationError,
    });
  }

  const options = {};
  if (payload.taskId) {
    if (!SLUGID_PATTERN.test(payload.taskId)) {
      return res.reportError('InputError', 'Invalid taskId format: {{taskId}}', {
        taskId: payload.taskId,
      });
    }
    options.taskId = payload.taskId;
  }

  try {
    resp = await this.taskcreator.fire(hook, context, options);
    if (!resp) {
      // hook did not produce a response, so return an empty object
      return res.reply({});
    }
  } catch (err) {
    error = err;
  }

  if (resp) {
    const taskId = resp.status.taskId;
    return res.reply({
      taskId,
      // for compatibility, provide the taskId at the path it was at before #4437.
      status: { taskId },
    });
  } else if (error.body?.requestInfo) {
    // handle errors from createTask specially (since they are usually about scopes)
    if (error.body.requestInfo.method === 'createTask' && error.body.code === 'InsufficientScopes') {
      return res.reportError(
        'InsufficientScopes',
        `The role \`hook-id:${hook.hookGroupId}/${hook.hookId}\` does not have sufficient scopes ` +
          `to create the task:\n\n${error.body.message}`,
        { createTask: error.body.requestInfo }
      );
    }
    return res.reportError('InputError', 'While calling {{method}}: {{code}}\n\n{{message}}', {
      code: error.body.code,
      method: error.body.requestInfo.method,
      message: error.body.message,
    });
  } else {
    return res.reportError('InputError', 'While firing hook:\n\n{{error}}', { error: (error || 'unknown').toString() });
  }
};

const isDeniedBinding = async ({ bindings, denylist }) => {
  for (const deny of denylist) {
    for (const binding of bindings) {
      const denyPattern = new RegExp(`^${deny}`);
      if (denyPattern.test(binding.exchange)) {
        return true;
      }
    }
  }

  return false;
};
/**
 * Get information about recent fires of a hook
 */
builder.declare(
  {
    method: 'get',
    route: '/hooks/:hookGroupId/:hookId/last-fires',
    name: 'listLastFires',
    scopes: 'hooks:list-last-fires:<hookGroupId>/<hookId>',
    output: 'list-lastFires-response.yml',
    title: 'Get information about recent hook fires',
    stability: 'stable',
    category: 'Hook Status',
    query: paginateResults.query,
    description: [
      'This endpoint will return information about the the last few times this hook has been',
      'fired, including whether the hook was fired successfully or not',
      '',
      'By default this endpoint will return up to 1000 most recent fires in one request.',
    ].join('\n'),
  },
  async function (req, res) {
    const { hookGroupId, hookId } = req.params;
    const { continuationToken, rows: lastFires } = await paginateResults({
      query: req.query,
      fetch: (size, offset) => this.db.fns.get_last_fires_with_task_state(hookGroupId, hookId, size, offset),
    });

    if (lastFires.length === 0) {
      return res.reportError('ResourceNotFound', 'No such hook or never fired', {});
    }

    return res.reply({
      lastFires: lastFires.map(row => ({
        hookGroupId: row.hook_group_id,
        hookId: row.hook_id,
        firedBy: row.fired_by,
        taskId: row.task_id,
        taskCreateTime: row.task_create_time.toJSON(),
        result: row.result,
        error: row.error,
        taskState: row.task_state || 'unknown',
      })),
      continuationToken,
    });
  }
);

builder.declare(
  {
    method: 'get',
    route: '/__heartbeat__',
    name: 'heartbeat',
    scopes: null,
    category: 'Monitoring',
    stability: 'stable',
    title: 'Heartbeat',
    description: [
      'Respond with a service heartbeat.',
      '',
      'This endpoint is used to check on backing services this service',
      'depends on.',
    ].join('\n'),
  },
  (_req, res) => {
    // TODO: add implementation
    res.reply({});
  }
);
