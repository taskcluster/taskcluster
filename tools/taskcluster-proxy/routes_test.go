package main

import (
	"bytes"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	tcclient "github.com/taskcluster/taskcluster/v118/clients/client-go"
)

func TestHttpRedirects(t *testing.T) {
	// set up an upstream server that will return a redirect
	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header()["Location"] = []string{"http://nosuch.example.com"}
		w.WriteHeader(http.StatusSeeOther)
		fmt.Fprintln(w, "{}")
	}))
	defer ts.Close()

	// set up a routes object to test, using the test server as RootURL
	routes := NewRoutes(
		tcclient.Client{
			Authenticate: true,
			RootURL:      ts.URL,
			Credentials: &tcclient.Credentials{
				ClientID:    "some-client",
				AccessToken: "doesn't-matter",
			},
		},
	)

	// create a fake request to the proxy
	req, err := http.NewRequest(
		"GET",
		"http://localhost:60024/redirector/v1/redirect-me",
		new(bytes.Buffer),
	)
	assert.NoError(t, err)

	// see how it gets handled..
	res := httptest.NewRecorder()
	routes.ServeHTTP(res, req)

	// it should have returned the 303 directly, along with its body
	assert.Equal(t, 303, res.Code)
	respBody, err := io.ReadAll(res.Body)
	assert.NoError(t, err)
	assert.Equal(t, "{}\n", string(respBody))
}

func TestNonCanonicalUrls(t *testing.T) {
	// set up an upstream server that returns its path
	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(200)
		fmt.Fprintf(w, "%s", r.URL)
	}))
	defer ts.Close()

	// set up a routes object to test, using the test server as RootURL
	routes := NewRoutes(
		tcclient.Client{
			Authenticate: true,
			RootURL:      ts.URL,
			Credentials: &tcclient.Credentials{
				ClientID:    "some-client",
				AccessToken: "doesn't-matter",
			},
		},
	)

	// create a fake request to the proxy
	req, err := http.NewRequest(
		"GET",
		"http://localhost:60024/queue/v1/double//slash/encode1%2F/encode2%252F/encode3%25252F",
		new(bytes.Buffer),
	)
	assert.NoError(t, err)

	// see how it gets handled..
	res := httptest.NewRecorder()
	routes.ServeHTTP(res, req)

	// it should have returned the path with `/api` but otherwise unchanged
	assert.Equal(t, 200, res.Code)
	respBody, err := io.ReadAll(res.Body)
	assert.NoError(t, err)
	assert.Equal(t, "/api/queue/v1/double//slash/encode1%2F/encode2%252F/encode3%25252F", string(respBody))
}

// TestWorkerConnOnlyReachesCredentials checks that a connection the verifier
// identifies as the worker (root/SYSTEM) can PUT /credentials but cannot
// make authenticated requests, while other connections are unaffected.
func TestWorkerConnOnlyReachesCredentials(t *testing.T) {
	upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(200)
	}))
	defer upstream.Close()

	newProxy := func(worker bool) *httptest.Server {
		proxy := httptest.NewUnstartedServer(testRoutes(upstream.URL))
		proxy.Listener = &verifiedListener{Listener: proxy.Listener, verifier: &fakeUIDVerifier{worker: worker}}
		proxy.Config.ConnContext = workerConnContext
		proxy.Start()
		t.Cleanup(proxy.Close)
		return proxy
	}

	request := func(proxy *httptest.Server, method, path, body string) int {
		req, err := http.NewRequest(method, proxy.URL+path, strings.NewReader(body))
		require.NoError(t, err)
		res, err := proxy.Client().Do(req)
		require.NoError(t, err)
		defer res.Body.Close()
		return res.StatusCode
	}

	creds := `{"clientId":"c","accessToken":"a"}`

	worker := newProxy(true)
	assert.Equal(t, 403, request(worker, "GET", "/secrets/v1/secret/foo", ""))
	assert.Equal(t, 403, request(worker, "GET", "/api/secrets/v1/secret/foo", ""))
	assert.Equal(t, 403, request(worker, "POST", "/bewit", upstream.URL))
	assert.Equal(t, 403, request(worker, "GET", "/credentials", ""))
	assert.Equal(t, 403, request(worker, "PUT", "/credentials/../secrets/v1/secret/foo", creds))
	assert.Equal(t, 200, request(worker, "PUT", "/credentials", creds))

	task := newProxy(false)
	assert.Equal(t, 200, request(task, "GET", "/secrets/v1/secret/foo", ""))
	assert.Equal(t, 200, request(task, "PUT", "/credentials", creds))
}
