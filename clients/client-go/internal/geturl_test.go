package internal

import (
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/cenkalti/backoff/v3"
	"github.com/stretchr/testify/require"
	"github.com/taskcluster/httpbackoff/v3"
)

func quickClient(maxElapsed time.Duration) *httpbackoff.Client {
	b := backoff.NewExponentialBackOff()
	b.InitialInterval = time.Millisecond
	b.MaxElapsedTime = maxElapsed
	return &httpbackoff.Client{BackOffSettings: b}
}

// The body of an error response must not end up in the output, even if it is
// longer than the content that is downloaded when the request is retried.
func TestGetURLErrorBodyNotWritten(t *testing.T) {
	for _, status := range []int{http.StatusServiceUnavailable, http.StatusTooManyRequests} {
		t.Run(http.StatusText(status), func(t *testing.T) {
			requests := 0
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				requests++
				if requests == 1 {
					w.WriteHeader(status)
					_, _ = w.Write([]byte(strings.Repeat("error ", 100)))
					return
				}
				w.Header().Set("Content-Type", "text/plain")
				_, _ = w.Write([]byte("hello"))
			}))
			defer server.Close()

			path := filepath.Join(t.TempDir(), "out")
			f, err := os.Create(path)
			require.NoError(t, err)
			defer f.Close()
			contentType, contentLength, err := GetURL(quickClient(10*time.Second), server.URL, f)
			require.NoError(t, err)
			require.Equal(t, 2, requests)
			require.Equal(t, "text/plain", contentType)
			require.EqualValues(t, 5, contentLength)
			data, err := os.ReadFile(path)
			require.NoError(t, err)
			require.Equal(t, "hello", string(data))
		})
	}
}

// If every attempt fails without a response, the error is returned.
func TestGetURLNoResponse(t *testing.T) {
	server := httptest.NewServer(http.NotFoundHandler())
	url := server.URL
	server.Close()

	f, err := os.Create(filepath.Join(t.TempDir(), "out"))
	require.NoError(t, err)
	defer f.Close()
	_, _, err = GetURL(quickClient(20*time.Millisecond), url, f)
	require.ErrorAs(t, err, &HTTPRetryError{})
}

// Only the start of a large error body is kept, for the error message.
func TestGetURLLargeErrorBody(t *testing.T) {
	for _, status := range []int{http.StatusNotFound, http.StatusServiceUnavailable} {
		t.Run(http.StatusText(status), func(t *testing.T) {
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				w.WriteHeader(status)
				_, _ = w.Write([]byte("reason " + strings.Repeat("x", 5*1024*1024)))
			}))
			defer server.Close()

			f, err := os.Create(filepath.Join(t.TempDir(), "out"))
			require.NoError(t, err)
			defer f.Close()
			_, _, err = GetURL(quickClient(20*time.Millisecond), server.URL, f)
			var badResponse httpbackoff.BadHttpResponseCode
			require.ErrorAs(t, err.(HTTPRetryError).Err, &badResponse)
			require.Equal(t, status, badResponse.HttpResponseCode)
			require.Contains(t, badResponse.Message, "reason xxx")
			require.Less(t, len(badResponse.Message), 10*1024)
		})
	}
}
