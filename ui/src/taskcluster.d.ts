declare module 'taskcluster-lib-scopes' {
  export function scopeIntersection(
    scopesetA: string[],
    scopesetB: string[]
  ): string[];
}

declare module '@taskcluster/client-web' {
  export function fromNowJSON(offset?: string, reference?: Date): string;

  export class Auth {
    constructor(options?: object);
    currentScopes(): Promise<{ scopes: string[] }>;
  }
}
