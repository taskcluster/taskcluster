import React from 'react';
import { render, screen, waitFor } from '@testing-library/react';
import { BrowserRouter, MemoryRouter, Route } from 'react-router-dom';
import { vi } from 'vitest';
import { buildLogViewerUrl } from '../../../utils/artifactNames';
import { getArtifactUrl } from '../../../utils/getArtifactUrl';
import TaskLog from './index';

vi.mock('../../../utils/Auth', () => ({ withAuth: Component => Component }));
vi.mock('../../../utils/withStyles', () => ({
  default: () => Component => Component,
}));
vi.mock('../../../utils/TaskclusterClient', () => ({
  withTaskclusterClient: Component => Component,
}));
vi.mock('../../../utils/anonymousScopes', async importOriginal => ({
  ...(await importOriginal()),
  withAnonymousScopes: Component => Component,
}));
// Expose Dashboard's title so the REST-loaded task name can be asserted
vi.mock('../../../components/Dashboard', () => ({
  default: ({ title, children }) => {
    return (
      <div>
        <h1>{title}</h1>
        {children}
      </div>
    );
  },
}));
vi.mock('../../../components/Helmet', () => ({
  default: ({ state }) => {
    return <span data-testid="run-state">{state ?? ''}</span>;
  },
}));
vi.mock('../../../components/Log', () => ({
  default: ({ url }) => {
    return <pre data-testid="log">{url}</pre>;
  },
}));

const taskId = 'eR1kMya2SruyMaRMZguROg';
const baseUrl = `https://taskcluster.net/api/queue/v1/task/${taskId}/runs/0/artifacts/`;

afterEach(() => window.history.replaceState({}, '', '/'));

function expectArtifactUrl(path, name, isLiveLog = false) {
  render(
    <MemoryRouter initialEntries={[path]}>
      <Route
        path={`/tasks/:taskId/runs/:runId/logs/${isLiveLog ? 'live/' : ''}:name+`}
        render={({ match }) => (
          <a href={new TaskLog({ match }).getLogUrl()}>Raw log</a>
        )}
      />
    </MemoryRouter>
  );

  expect(screen.getByRole('link').getAttribute('href')).toBe(
    `${baseUrl}${encodeURIComponent(name)}`
  );
}

describe.each([false, true])('log route (live: %s)', isLiveLog => {
  it.each([
    'https:foo.log',
    'public/logs/live.log',
    'public/logs/file & name.log',
    'public/logs/file?query.log',
    'public/logs/file#fragment.log',
  ])('preserves the artifact name %s through the router', name => {
    expectArtifactUrl(
      buildLogViewerUrl({ taskId, runId: 0, name, isLiveLog }),
      name,
      isLiveLog
    );
  });
});

it('preserves malformed percent encoding in a direct log link', () => {
  expectArtifactUrl(
    `/tasks/${taskId}/runs/0/logs/public/logs/%25foo.log`,
    'public/logs/%foo.log'
  );
});

it('preserves an artifact name encoded as one route parameter', () => {
  const name = 'public/logs/100%.log';
  const artifactPath = `/tasks/${taskId}/runs/0/logs/`;

  window.history.replaceState(
    {},
    '',
    `${artifactPath}${encodeURIComponent(name)}`
  );

  render(
    <BrowserRouter>
      <Route
        path="/tasks/:taskId/runs/:runId/logs/:name+"
        render={({ match }) => (
          <a href={new TaskLog({ match }).getLogUrl()}>Raw log</a>
        )}
      />
    </BrowserRouter>
  );

  expect(screen.getByRole('link').getAttribute('href')).toBe(
    `${baseUrl}${encodeURIComponent(name)}`
  );
});

describe('task details', () => {
  const renderPage = queue => {
    render(
      <MemoryRouter>
        <TaskLog
          classes={{}}
          location={{ hash: '' }}
          anonymousScopesLoaded
          match={{
            params: { taskId, runId: '1', name: 'public/logs/live.log' },
          }}
          createTaskclusterClient={() => {
            return queue;
          }}
        />
      </MemoryRouter>
    );
  };

  it('loads the task name and run state over REST', async () => {
    const queue = {
      task: vi.fn().mockResolvedValue({ metadata: { name: 'build linux' } }),
      status: vi.fn().mockResolvedValue({
        status: { runs: [{ state: 'exception' }, { state: 'running' }] },
      }),
    };

    renderPage(queue);

    expect(
      await screen.findByRole('heading', { name: 'Log "build linux"' })
    ).toBeTruthy();
    expect(screen.getByTestId('run-state').textContent).toBe('running');
    expect(queue.task).toHaveBeenCalledWith(taskId);
    expect(queue.status).toHaveBeenCalledWith(taskId);
  });

  it('still shows the log when the task cannot be fetched', async () => {
    const queue = {
      task: vi.fn().mockRejectedValue(new Error('InsufficientScopes')),
      status: vi.fn().mockRejectedValue(new Error('InsufficientScopes')),
    };

    renderPage(queue);

    await waitFor(() => {
      expect(queue.status).toHaveBeenCalled();
    });
    expect(screen.getByRole('heading', { name: 'Log' })).toBeTruthy();
    expect(screen.getByTestId('log').textContent).toBe(
      `${baseUrl}${encodeURIComponent('public/logs/live.log')}`.replace(
        '/runs/0/',
        '/runs/1/'
      )
    );
  });
});

describe('signed log URL', () => {
  const now = Date.now();
  const renderLog = props =>
    render(
      <MemoryRouter>
        <TaskLog
          classes={{}}
          anonymousScopesLoaded
          anonymousScopes={null}
          location={{ hash: '' }}
          match={{
            params: { taskId, runId: '0', name: 'private/logs/live.log' },
          }}
          createTaskclusterClient={() => ({
            task: () => new Promise(() => {}),
            status: () => new Promise(() => {}),
          })}
          {...props}
        />
      </MemoryRouter>
    );
  const signedUrl = credentials =>
    getArtifactUrl({
      user: { credentials },
      anonymousScopes: null,
      taskId,
      runId: '0',
      name: 'private/logs/live.log',
    });

  beforeEach(() => vi.setSystemTime(now));
  afterEach(() => vi.useRealTimers());

  it('signs with fresh credentials rather than the stale ones in user', async () => {
    const stale = { clientId: 'me', accessToken: 'stale' };
    const fresh = { clientId: 'me', accessToken: 'fresh' };

    renderLog({
      user: { credentials: stale },
      getCredentials: vi.fn().mockResolvedValue(fresh),
    });

    expect((await screen.findByTestId('log')).textContent).toBe(
      signedUrl(fresh)
    );
  });

  it('keeps the URL across re-renders and credential renewals', async () => {
    const credentials = { clientId: 'me', accessToken: 'secret' };
    const getCredentials = vi.fn().mockResolvedValue(credentials);
    const { rerender } = renderLog({ user: { credentials }, getCredentials });
    const url = (await screen.findByTestId('log')).textContent;

    expect(url).toContain('bewit=');
    vi.setSystemTime(now + 5000);
    rerender(
      <MemoryRouter>
        <TaskLog
          classes={{}}
          anonymousScopesLoaded
          anonymousScopes={null}
          location={{ hash: '#L3' }}
          match={{
            params: { taskId, runId: '0', name: 'private/logs/live.log' },
          }}
          createTaskclusterClient={() => ({
            task: () => new Promise(() => {}),
            status: () => new Promise(() => {}),
          })}
          user={{ credentials: { clientId: 'me', accessToken: 'renewed' } }}
          getCredentials={getCredentials}
        />
      </MemoryRouter>
    );
    expect(screen.getByTestId('log').textContent).toBe(url);
    expect(getCredentials).toHaveBeenCalledTimes(1);
  });

  it('does not renew credentials for a public log', async () => {
    const getCredentials = vi.fn().mockRejectedValue(new Error('503'));

    renderLog({
      user: { credentials: { clientId: 'me', accessToken: 'stale' } },
      anonymousScopes: ['queue:get-artifact:public/*'],
      match: { params: { taskId, runId: '0', name: 'public/logs/live.log' } },
      getCredentials,
    });

    expect((await screen.findByTestId('log')).textContent).toBe(
      `${baseUrl}${encodeURIComponent('public/logs/live.log')}`
    );
    expect(getCredentials).not.toHaveBeenCalled();
  });

  it('falls back to the stored credentials when renewal fails', async () => {
    const stale = { clientId: 'me', accessToken: 'stale' };

    renderLog({
      user: { credentials: stale },
      getCredentials: vi.fn().mockRejectedValue(new Error('503')),
    });

    expect((await screen.findByTestId('log')).textContent).toBe(
      signedUrl(stale)
    );
  });

  it('opens the raw log signed with fresh credentials', async () => {
    const initial = { clientId: 'me', accessToken: 'initial' };
    const renewed = { clientId: 'me', accessToken: 'renewed' };
    const open = vi.spyOn(window, 'open').mockReturnValue(null);
    const ref = React.createRef();

    try {
      renderLog({
        ref,
        user: { credentials: initial },
        getCredentials: vi
          .fn()
          .mockResolvedValueOnce(initial)
          .mockResolvedValueOnce(renewed),
      });
      await screen.findByTestId('log');
      await ref.current.goToLog();

      expect(open).toHaveBeenCalledWith(
        signedUrl(renewed),
        '_blank',
        'noopener noreferrer'
      );
    } finally {
      open.mockRestore();
    }
  });
});
