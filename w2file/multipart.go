package w2file

import (
	"errors"
	"mime/multipart"
	"net/http"
)

const defaultMemory = 32 << 20        // 32 MB
const defaultMaxUploadSize = 32 << 20 // 32 MB

// ParseMultipartFilesOptions customizes multipart parsing limits.
type ParseMultipartFilesOptions struct {
	// Memory is the maximum memory buffer passed to Request.ParseMultipartForm.
	// It defaults to 32 MiB.
	Memory int64

	// MaxUploadSize is the maximum size of the whole request body, all files
	// and multipart headers together. It defaults to 32 MiB.
	//
	// The limit is enforced while reading, so a larger upload is rejected
	// before it is written to memory or disk.
	MaxUploadSize int64
}

// ParseMultipartFiles parses files from the "files[]" multipart field using default limits.
func ParseMultipartFiles(r *http.Request) ([]*multipart.FileHeader, error) {
	return ParseMultipartFilesWithOptions(r, ParseMultipartFilesOptions{})
}

// ParseMultipartFilesWithOptions parses files from the "files[]" multipart
// field and rejects request bodies larger than options.MaxUploadSize.
func ParseMultipartFilesWithOptions(r *http.Request, options ParseMultipartFilesOptions) ([]*multipart.FileHeader, error) {
	memory := options.Memory
	if memory == 0 {
		memory = defaultMemory
	}
	maxUploadSize := options.MaxUploadSize
	if maxUploadSize == 0 {
		maxUploadSize = defaultMaxUploadSize
	}

	r.Body = http.MaxBytesReader(nil, r.Body, maxUploadSize)
	if err := r.ParseMultipartForm(memory); err != nil {
		var maxErr *http.MaxBytesError
		if errors.As(err, &maxErr) {
			return nil, errors.New(http.StatusText(http.StatusRequestEntityTooLarge))
		}
		return nil, err
	}

	return r.MultipartForm.File["files[]"], nil
}
