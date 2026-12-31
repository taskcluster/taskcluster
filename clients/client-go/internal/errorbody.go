package internal

import (
	"bytes"
	"io"
	"net/http"
)

// maxErrorBody is how much of the body of an error response is kept.
const maxErrorBody = 4 * 1024

// TruncateErrorBody closes the body of resp, replacing it with its first few
// KiB. Call it before returning an error response to httpbackoff, which reads
// the whole body into memory, and logs it, for its error message.
func TruncateErrorBody(resp *http.Response) {
	// If reading fails, what was read is still useful in the error message.
	start, _ := io.ReadAll(io.LimitReader(resp.Body, maxErrorBody))
	resp.Body.Close()
	resp.Body = io.NopCloser(bytes.NewReader(start))
	// httpbackoff leaves the body out if its length isn't as declared.
	resp.ContentLength = int64(len(start))
	resp.TransferEncoding = nil
}
