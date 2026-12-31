package tcobject_test

import (
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/cenkalti/backoff/v3"
	"github.com/stretchr/testify/require"
	"github.com/taskcluster/httpbackoff/v3"
	"github.com/taskcluster/taskcluster/v121/clients/client-go/tcobject"
)

func quickObject(rootURL string, maxElapsed time.Duration) *tcobject.Object {
	b := backoff.NewExponentialBackOff()
	b.InitialInterval = time.Millisecond
	b.MaxElapsedTime = maxElapsed
	object := tcobject.New(nil, rootURL)
	object.HTTPBackoffClient = &httpbackoff.Client{BackOffSettings: b}
	return object
}

// If the download URL has expired when a request is retried, and a new one
// can't be fetched, that error is returned.
func TestDownloadURLRefreshFails(t *testing.T) {
	starts := 0
	var server *httptest.Server
	server = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/data" {
			w.WriteHeader(http.StatusServiceUnavailable)
			return
		}
		starts++
		if starts > 1 {
			w.WriteHeader(http.StatusNotFound)
			return
		}
		fmt.Fprintf(w, `{"method": "getUrl", "url": %q, "expires": "2020-01-01T00:00:00.000Z", "hashes": {}}`, server.URL+"/data")
	}))
	defer server.Close()

	_, _, _, err := quickObject(server.URL, 10*time.Second).DownloadToBuf("some/object")
	require.ErrorContains(t, err, "404")
	require.Equal(t, 2, starts)
}

// If every attempt fails without a response, the error is returned.
func TestDownloadNoResponse(t *testing.T) {
	data := httptest.NewServer(http.NotFoundHandler())
	dataURL := data.URL
	data.Close()
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		fmt.Fprintf(w, `{"method": "getUrl", "url": %q, "expires": "2100-01-01T00:00:00.000Z", "hashes": {}}`, dataURL)
	}))
	defer server.Close()

	_, _, _, err := quickObject(server.URL, 20*time.Millisecond).DownloadToBuf("some/object")
	require.ErrorAs(t, err, &tcobject.HTTPRetryError{})
}

// Only the start of a large error body is kept, for the error message.
func TestDownloadLargeErrorBody(t *testing.T) {
	var server *httptest.Server
	server = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/data" {
			w.WriteHeader(http.StatusServiceUnavailable)
			_, _ = w.Write([]byte("reason " + strings.Repeat("x", 5*1024*1024)))
			return
		}
		fmt.Fprintf(w, `{"method": "getUrl", "url": %q, "expires": "2100-01-01T00:00:00.000Z", "hashes": {}}`, server.URL+"/data")
	}))
	defer server.Close()

	_, _, _, err := quickObject(server.URL, 20*time.Millisecond).DownloadToBuf("some/object")
	var badResponse httpbackoff.BadHttpResponseCode
	require.ErrorAs(t, err.(tcobject.HTTPRetryError).Err, &badResponse)
	require.Equal(t, http.StatusServiceUnavailable, badResponse.HttpResponseCode)
	require.Contains(t, badResponse.Message, "reason xxx")
	require.Less(t, len(badResponse.Message), 10*1024)
}
