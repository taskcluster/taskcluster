import { useEffect, useState } from 'react';
import { useLocation } from 'react-router-dom';
import { parse } from 'qs';
import { addYears } from 'date-fns';
import { scopeIntersection } from 'taskcluster-lib-scopes';
import { Auth, fromNow } from '@taskcluster/client-web';
import CheckIcon from 'mdi-react/CheckIcon';
import AuthConsent, {
  type AuthConsentFormData,
} from '../../../components/AuthConsent';
import Dashboard from '../../../components/Dashboard';
import ErrorPanel from '../../../components/ErrorPanel';
import Fab from '../../../components/Fab';
import SignInDialog from '../../../components/SignInDialog';
import Spinner from '../../../components/Spinner';
import { useAuth } from '../../../utils/Auth';
import { useTaskclusterClient } from '../../../utils/TaskclusterClient';
import queryParamToArray from '../../../utils/queryParamToArray';

// Only localhost callback_url's are allowed.
// This tool is not intended for other uses
// than setting up credentials via `taskcluster signin`,
// which uses this URL format.
const isAllowedCallback = (callbackUrl: string) =>
  /^https?:\/\/localhost(:[0-9]+)?(\/|$)/.test(callbackUrl);

export default function CliLogin() {
  const { search } = useLocation();
  const { user } = useAuth();
  const createTaskclusterClient = useTaskclusterClient();
  const [formData, setFormData] = useState<AuthConsentFormData | null>(null);
  const [loading, setLoading] = useState(false);
  const [error, setError] = useState<string | Error | null>(null);
  const query = parse(search.slice(1));
  const callbackUrl = String(query.callback_url);
  const clientId = `${user?.credentials?.clientId}/${query.name}`;

  useEffect(() => {
    const query = parse(search.slice(1));

    if (!user || !isAllowedCallback(String(query.callback_url))) {
      return;
    }

    createTaskclusterClient({ Class: Auth })
      .currentScopes()
      .then(({ scopes }) =>
        setFormData(
          formData =>
            formData ?? {
              description: String(query.description ?? ''),
              expires: query.expires
                ? fromNow(String(query.expires))
                : addYears(new Date(), 1000),
              scopes: scopeIntersection(queryParamToArray(query.scope), scopes),
            }
        )
      )
      .catch(setError);
  }, [user, search, createTaskclusterClient]);

  const handleAllow = async () => {
    if (!formData?.expires) {
      return;
    }

    setError(null);
    setLoading(true);

    try {
      const { accessToken } = await createTaskclusterClient({
        Class: Auth,
      }).createClient(clientId, {
        ...formData,
        expires: formData.expires,
        scopes: formData.scopes.filter(Boolean),
        deleteOnExpiration: true,
      });

      window.location.replace(
        `${callbackUrl}?clientId=${clientId}&accessToken=${accessToken}`
      );
    } catch (error) {
      setError(error as Error);
      setLoading(false);
    }
  };

  if (!isAllowedCallback(callbackUrl)) {
    return (
      <Dashboard title="CLI Login">
        <ErrorPanel error={`Callback URL ${callbackUrl} is not allowed.`} />
      </Dashboard>
    );
  }

  return (
    <Dashboard title="CLI Login">
      <ErrorPanel fixed error={error} />
      {!user && <SignInDialog open onClose={() => {}} />}
      {user && !formData && !error && <Spinner loading />}
      {formData && (
        <>
          <AuthConsent
            requester={new URL(callbackUrl).origin}
            clientId={clientId}
            formData={formData}
            onExpirationChange={expires =>
              setFormData({ ...formData, expires })
            }
            onInputChange={({ target: { name, value } }) =>
              setFormData({ ...formData, [name]: value })
            }
            onScopesChange={scopes => setFormData({ ...formData, scopes })}
          />
          <Fab
            tooltip="Allow"
            disabled={loading || !formData.expires}
            onClick={handleAllow}
            sx={theme => theme.mixins.successIcon}>
            <CheckIcon />
          </Fab>
        </>
      )}
    </Dashboard>
  );
}
