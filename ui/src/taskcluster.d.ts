declare module 'taskcluster-lib-scopes' {
  export function scopeIntersection(
    scopesetA: string[],
    scopesetB: string[]
  ): string[];
  export function satisfiesExpression(
    scopeset: string[],
    expression: string
  ): boolean;
}

declare module '@taskcluster/client-web' {
  export function fromNow(offset?: string, reference?: Date): Date;
  export function fromNowJSON(offset?: string, reference?: Date): string;

  export class Auth {
    constructor(options?: object);
    currentScopes(): Promise<{ scopes: string[] }>;
    createClient(
      clientId: string,
      payload: {
        description: string;
        expires: Date | string;
        scopes: string[];
        deleteOnExpiration?: boolean;
      }
    ): Promise<{ accessToken: string }>;
  }
}
