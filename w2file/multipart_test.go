package w2file_test

import (
	"bytes"
	"io"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/dv1x3r/w2go/w2file"
)

type countingReader struct {
	r io.Reader
	n int64
}

func (c *countingReader) Read(p []byte) (int, error) {
	n, err := c.r.Read(p)
	c.n += int64(n)
	return n, err
}

func (c *countingReader) Close() error { return nil }

func TestParseMultipartFilesLimit(t *testing.T) {
	var body bytes.Buffer
	mw := multipart.NewWriter(&body)
	fw, _ := mw.CreateFormFile("files[]", "big.bin")
	fw.Write(make([]byte, 8<<20))
	mw.Close()

	counter := &countingReader{r: &body}
	req := httptest.NewRequest("POST", "/upload", nil)
	req.Body = counter
	req.Header.Set("Content-Type", mw.FormDataContentType())

	const limit = 1 << 20
	_, err := w2file.ParseMultipartFilesWithOptions(req, w2file.ParseMultipartFilesOptions{MaxUploadSize: limit})
	if want := http.StatusText(http.StatusRequestEntityTooLarge); err == nil || err.Error() != want {
		t.Fatalf("got error %v, want %q", err, want)
	}
	// the reader stops at the limit instead of storing the whole upload first
	if counter.n > limit+64<<10 {
		t.Fatalf("read %d bytes before rejecting, want at most about %d", counter.n, limit)
	}
}
