import { type ComponentType, createContext, useContext } from 'react';
import type UserSession from '../auth/UserSession';
import type { Credentials } from '../auth/UserSession';

export interface AuthContextValue {
  user: UserSession | null;
  /** Null outside of an AuthContext provider */
  getCredentials: (() => Promise<Credentials | undefined>) | null;
  authorize: (user: UserSession | null) => void;
  unauthorize: () => void;
}

export const AuthContext = createContext<AuthContextValue>({
  user: null,
  getCredentials: null,
  authorize: () => {},
  unauthorize: () => {},
});

export const useAuth = () => useContext(AuthContext);

export interface WithAuthProps {
  user: AuthContextValue['user'];
  getCredentials: AuthContextValue['getCredentials'];
  onAuthorize: AuthContextValue['authorize'];
  onUnauthorize: AuthContextValue['unauthorize'];
}

/** Prefer `useAuth`; this is for class components. */
export const withAuth = <P extends WithAuthProps>(
  UnauthedComponent: ComponentType<P>
) =>
  function AuthorizableComponent(props: Omit<P, keyof WithAuthProps>) {
    const { user, getCredentials, authorize, unauthorize } = useAuth();

    return (
      <UnauthedComponent
        {...(props as P)}
        user={user}
        getCredentials={getCredentials}
        onAuthorize={authorize}
        onUnauthorize={unauthorize}
      />
    );
  };
