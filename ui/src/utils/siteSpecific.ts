// Variables that <SiteSpecific> cards may reference as %name%.
//
// WARNING: any changes to this list should be reflected in
//   ui/docs/manual/deploying/ui.mdx
// See that file for descriptions of each variable.
const SITE_SPECIFIC_VARS = [
  'root_url',
  'github_app_url',
  'tutorial_worker_pool_id',
  'notify_email_sender',
  'notify_matrix_bot_name',
  'notify_slack_bot_name',
  'cloud_credentials_docs_url',
] as const;

export type SiteSpecificVariable = (typeof SITE_SPECIFIC_VARS)[number];

export type SiteSpecificVariables = Partial<
  Record<SiteSpecificVariable, string>
>;

function isSiteSpecificVariable(name: string): name is SiteSpecificVariable {
  return (SITE_SPECIFIC_VARS as readonly string[]).includes(name);
}

export function siteSpecificVariables(): SiteSpecificVariables {
  return {
    // omit TASKCLUSTER_ROOT_URL in DOCS_ONLY mode
    ...(window.env.DOCS_ONLY
      ? {}
      : { root_url: window.env.TASKCLUSTER_ROOT_URL }),
    ...(window.env.SITE_SPECIFIC || {}),
  };
}

export function siteSpecificVariable(v: SiteSpecificVariable) {
  return siteSpecificVariables()[v];
}

export function substituteSiteSpecific(
  text: string,
  variables = siteSpecificVariables()
) {
  return text.replace(/%([a-zA-Z0-9_]+)%/g, (_, name: string) => {
    if (!isSiteSpecificVariable(name)) {
      throw new Error(`No such site-specific variable ${name}`);
    }

    return variables[name] || '';
  });
}
