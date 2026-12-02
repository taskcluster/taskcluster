import { describe, expect, it } from 'vitest';
import UserSession from './UserSession';

const encodedProfile =
  'eyJuYW1lIjoiVMOpc3QgTsOibcOoIiwiZW1haWwiOiJ0ZXN0QG1haWwifQ==';

describe('UserSession', () => {
  it('decodes the profile and drops encodedProfile', () => {
    const session = UserSession.create({
      identityProviderId: 'test-provider',
      encodedProfile,
    });

    expect(session.identityProviderId).toBe('test-provider');
    expect(session.profile).toEqual({ name: 'Tést Nâmè', email: 'test@mail' });
    expect(session).not.toHaveProperty('encodedProfile');
  });

  it('round-trips through JSON', () => {
    const session = UserSession.create({
      identityProviderId: 'manual',
      expires: '3026-01-01T00:00:00.000Z',
      credentials: { clientId: 'client', accessToken: 'token' },
      profile: { username: 'client' },
    });

    expect(UserSession.deserialize(JSON.stringify(session))).toEqual(session);
  });

  it('drops legacy fields from stored sessions', () => {
    const session = UserSession.deserialize(
      JSON.stringify({
        type: 'login',
        identityProviderId: 'github',
        encodedProfile,
        providerExpires: '2026-01-01T00:00:00.000Z',
        profile: { username: 'octocat' },
        expires: '2026-01-01T00:00:00.000Z',
      })
    );

    expect({ ...session }).toEqual({
      identityProviderId: 'github',
      profile: { username: 'octocat' },
      expires: '2026-01-01T00:00:00.000Z',
    });
  });

  it('is immutable', () => {
    const session = new UserSession({ identityProviderId: 'github' });

    expect(Object.isFrozen(session)).toBe(true);
  });
});
