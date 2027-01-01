package server

import (
	"bufio"
	"encoding/json"
	"errors"
	"io"
	"mime"
	"net/http"
	"strings"
)

const (
	defaultMaxJSONBody   = 1 << 20  // 1 MiB for ordinary JSON API requests
	bootstrapMaxJSONBody = 16 << 10 // 16 KiB for unauthenticated bootstrap
)

// httpError carries an explicit HTTP status for errors produced before the core
// layer is reached (JSON decoding, body limits, content types).
type httpError struct {
	status int
	err    error
}

func (e *httpError) Error() string { return e.err.Error() }
func (e *httpError) Unwrap() error { return e.err }

func newHTTPError(status int, err error) error {
	return &httpError{status: status, err: err}
}

func requireJSONContentType(r *http.Request) error {
	ct := strings.TrimSpace(r.Header.Get("Content-Type"))
	if ct == "" {
		return newHTTPError(http.StatusUnsupportedMediaType, errors.New("Content-Type must be application/json"))
	}
	mediaType, _, err := mime.ParseMediaType(ct)
	if err != nil || !strings.EqualFold(mediaType, "application/json") {
		return newHTTPError(http.StatusUnsupportedMediaType, errors.New("Content-Type must be application/json"))
	}
	return nil
}

func maxBytesStatus(err error) error {
	var maxErr *http.MaxBytesError
	if errors.As(err, &maxErr) {
		return newHTTPError(http.StatusRequestEntityTooLarge, errors.New("request body too large"))
	}
	return nil
}

// decodeJSON decodes exactly one JSON value from the request body. It enforces
// application/json, a 1 MiB limit, rejects trailing JSON values/garbage, and
// maps size violations to HTTP 413.
func decodeJSON(w http.ResponseWriter, r *http.Request, dst any) error {
	return decodeJSONLimit(w, r, dst, defaultMaxJSONBody)
}

func decodeJSONLimit(w http.ResponseWriter, r *http.Request, dst any, maxBytes int64) error {
	if maxBytes <= 0 {
		maxBytes = defaultMaxJSONBody
	}
	if r.ContentLength > maxBytes {
		return newHTTPError(http.StatusRequestEntityTooLarge, errors.New("request body too large"))
	}
	if err := requireJSONContentType(r); err != nil {
		return err
	}
	r.Body = http.MaxBytesReader(w, r.Body, maxBytes)
	return decodeJSONReader(r.Body, dst, false)
}

func decodeJSONReader(reader io.Reader, dst any, allowEmpty bool) error {
	dec := json.NewDecoder(reader)
	if err := dec.Decode(dst); err != nil {
		if allowEmpty && errors.Is(err, io.EOF) {
			return nil
		}
		if sized := maxBytesStatus(err); sized != nil {
			return sized
		}
		return newHTTPError(http.StatusBadRequest, errors.New("invalid JSON body"))
	}
	var trailing any
	if err := dec.Decode(&trailing); err != io.EOF {
		if err == nil {
			return newHTTPError(http.StatusBadRequest, errors.New("invalid JSON body: trailing data"))
		}
		if sized := maxBytesStatus(err); sized != nil {
			return sized
		}
		return newHTTPError(http.StatusBadRequest, errors.New("invalid JSON body: trailing data"))
	}
	return nil
}

// decodeOptionalJSON is used by endpoints whose JSON body is optional. It
// treats a missing Content-Length, a zero Content-Length body, and a chunked
// request with an empty body as "no body" rather than an invalid JSON error.
func decodeOptionalJSON(w http.ResponseWriter, r *http.Request, dst any) (bool, error) {
	if r.Body == nil || r.ContentLength == 0 {
		return false, nil
	}
	if r.ContentLength > defaultMaxJSONBody {
		return false, newHTTPError(http.StatusRequestEntityTooLarge, errors.New("request body too large"))
	}
	r.Body = http.MaxBytesReader(w, r.Body, defaultMaxJSONBody)
	br := bufio.NewReader(r.Body)
	if _, err := br.Peek(1); err != nil {
		if errors.Is(err, io.EOF) {
			return false, nil
		}
		if sized := maxBytesStatus(err); sized != nil {
			return false, sized
		}
		return false, newHTTPError(http.StatusBadRequest, errors.New("invalid JSON body"))
	}
	if err := requireJSONContentType(r); err != nil {
		return false, err
	}
	dec := json.NewDecoder(br)
	if err := dec.Decode(dst); err != nil {
		if errors.Is(err, io.EOF) {
			return false, nil
		}
		if sized := maxBytesStatus(err); sized != nil {
			return false, sized
		}
		return false, newHTTPError(http.StatusBadRequest, errors.New("invalid JSON body"))
	}
	var trailing any
	if err := dec.Decode(&trailing); err != io.EOF {
		if err == nil {
			return false, newHTTPError(http.StatusBadRequest, errors.New("invalid JSON body: trailing data"))
		}
		if sized := maxBytesStatus(err); sized != nil {
			return false, sized
		}
		return false, newHTTPError(http.StatusBadRequest, errors.New("invalid JSON body: trailing data"))
	}
	return true, nil
}
