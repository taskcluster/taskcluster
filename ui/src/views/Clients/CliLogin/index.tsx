import { useEffect, useMemo, useState } from 'react';
import { useLocation } from 'react-router-dom';
import { parse } from 'qs';
import { addYears } from 'date-fns';
import { satisfiesExpression, scopeIntersection } from 'taskcluster-lib-scopes';
import { Auth, fromNow } from '@taskcluster/client-web';
import Card from '@mui/material/Card';
import CardContent from '@mui/material/CardContent';
import Typography from '@mui/material/Typography';
import CheckIcon from 'mdi-react/CheckIcon';
import AuthConsent, {
  type AuthConsentFormData,
  cleanScopes,
  isValidExpiry,
} from '../../../components/AuthConsent';
import Dashboard from '../../../components/Dashboard';
import ErrorPanel from '../../../components/ErrorPanel';
import Button from '../../../components/Button';
import SignInDialog from '../../../components/SignInDialog';
import Spinner from '../../../components/Spinner';
import { useAuth } from '../../../utils/Auth';
import { useTaskclusterClient } from '../../../utils/TaskclusterClient';
import queryParamToArray from '../../../utils/queryParamToArray';

// Only localhost callback_url's are allowed.
// This tool is not intended for other uses
// than setting up credentials via `taskcluster signin`,
// which uses this URL format.
const isAllowedCallback = (callbackUrl: string) => {
  try {
    const { protocol, hostname } = new URL(callbackUrl);

    return (
      (protocol === 'http:' || protocol === 'https:') &&
      hostname === 'localhost'
    );
  } catch {
    return false;
  }
};

interface CliConsentProps {
  callbackUrl: string;
  initialClientId: string;
  initialFormData: AuthConsentFormData;
  missingScopes: string[];
}

function CliConsent({
  callbackUrl,
  initialClientId,
  initialFormData,
  missingScopes,
}: CliConsentProps) {
  const createTaskclusterClient = useTaskclusterClient();
  const [clientId, setClientId] = useState(initialClientId);
  const [deleteOnExpiration, setDeleteOnExpiration] = useState(true);
  const [formData, setFormData] = useState(initialFormData);
  const [loading, setLoading] = useState(false);
  const [cancelled, setCancelled] = useState(false);
  const [error, setError] = useState<Error | null>(null);

  const handleAllow = async () => {
    if (!formData.expires) {
      return;
    }

    setError(null);
    setLoading(true);

    try {
      const { accessToken } = await createTaskclusterClient({
        Class: Auth,
      }).createClient(clientId, {
        description: formData.description,
        expires: formData.expires,
        scopes: cleanScopes(formData.scopes),
        deleteOnExpiration,
      });

      const url = new URL(callbackUrl);

      url.searchParams.set('clientId', clientId);
      url.searchParams.set('accessToken', accessToken);
      window.location.replace(url.toString());
    } catch (error) {
      setError(error as Error);
      setLoading(false);
    }
  };

  if (cancelled) {
    return (
      <Card sx={{ maxWidth: 860, mx: 'auto', mt: 2 }}>
        <CardContent>
          <Typography variant="subtitle1" component="h2" gutterBottom>
            Sign-in cancelled
          </Typography>
          <Typography variant="body2">You can close this tab.</Typography>
        </CardContent>
      </Card>
    );
  }

  return (
    <>
      <ErrorPanel fixed error={error} />
      <AuthConsent
        requester="An application on this computer"
        requesterDetail={
          <>
            Credentials will be sent to{' '}
            <code>{new URL(callbackUrl).origin}</code>
          </>
        }
        clientId={clientId}
        onClientIdChange={setClientId}
        deleteOnExpiration={deleteOnExpiration}
        onDeleteOnExpirationChange={setDeleteOnExpiration}
        missingScopes={missingScopes}
        formData={formData}
        onExpirationChange={expires => setFormData({ ...formData, expires })}
        onInputChange={({ target: { name, value } }) =>
          setFormData({ ...formData, [name]: value })
        }
        onScopesChange={scopes => setFormData({ ...formData, scopes })}
        actions={
          <>
            <Button disabled={loading} onClick={() => setCancelled(true)}>
              Cancel
            </Button>
            <Button
              variant="contained"
              color="success"
              startIcon={<CheckIcon />}
              disabled={loading || !isValidExpiry(formData.expires)}
              onClick={handleAllow}>
              Allow
            </Button>
          </>
        }
      />
    </>
  );
}

export default function CliLogin() {
  const { search } = useLocation();
  const { user } = useAuth();
  const createTaskclusterClient = useTaskclusterClient();
  const [formData, setFormData] = useState<AuthConsentFormData | null>(null);
  const [missingScopes, setMissingScopes] = useState<string[]>([]);
  const [error, setError] = useState<Error | null>(null);
  const query = useMemo(() => parse(search.slice(1)), [search]);
  const callbackUrl = String(query.callback_url);
  const userClientId = user?.credentials?.clientId;

  useEffect(() => {
    if (!userClientId || !isAllowedCallback(String(query.callback_url))) {
      return;
    }

    let ignore = false;

    setFormData(null);
    setError(null);
    createTaskclusterClient({ Class: Auth })
      .currentScopes()
      .then(({ scopes }) => {
        if (ignore) {
          return;
        }

        const requested = cleanScopes(queryParamToArray(query.scope));

        setMissingScopes(
          requested.filter(scope => !satisfiesExpression(scopes, scope))
        );
        setFormData({
          description: String(query.description ?? ''),
          expires: query.expires
            ? fromNow(String(query.expires))
            : addYears(new Date(), 1000),
          scopes: scopeIntersection(requested, scopes),
        });
      })
      .catch(error => {
        if (!ignore) {
          setError(error);
        }
      });

    return () => {
      ignore = true;
    };
  }, [userClientId, query, createTaskclusterClient]);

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
      {user && formData && (
        <CliConsent
          callbackUrl={callbackUrl}
          initialClientId={`${userClientId}/${query.name}`}
          initialFormData={formData}
          missingScopes={missingScopes}
        />
      )}
    </Dashboard>
  );
}
