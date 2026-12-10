import { b64DecodeUnicode } from '../utils/base64';

export interface Credentials {
  clientId: string;
  accessToken: string;
  certificate?: string;
}

/** Passport (github) or auth0 profile */
export interface UserProfile {
  displayName?: string;
  username?: string;
  picture?: string;
  photos?: { value: string }[];
}

interface UserSessionFields {
  identityProviderId: string;
  profile?: UserProfile;
  expires?: string;
  credentials?: Credentials;
}

export default class UserSession implements UserSessionFields {
  readonly identityProviderId: string;
  readonly profile?: UserProfile;
  readonly expires?: string;
  readonly credentials?: Credentials;

  constructor({
    identityProviderId,
    profile,
    expires,
    credentials,
  }: UserSessionFields) {
    this.identityProviderId = identityProviderId;
    this.profile = profile;
    this.expires = expires;
    this.credentials = credentials;
    Object.freeze(this);
  }

  /** `encodedProfile` is the base64 JSON profile sent by the login callback. */
  static create({
    encodedProfile,
    ...fields
  }: UserSessionFields & { encodedProfile?: string }) {
    return new UserSession(
      encodedProfile
        ? { ...fields, profile: JSON.parse(b64DecodeUnicode(encodedProfile)) }
        : fields
    );
  }

  static deserialize(value: string) {
    return new UserSession(JSON.parse(value));
  }
}
