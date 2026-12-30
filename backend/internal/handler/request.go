package handler

import (
	"bytes"
	"encoding/json"
	"errors"
	"io"
	"mime"
	"net/http"
	"unicode/utf8"
)

const maxBodyBytes = 16 * 1024

// readJSONBody validates Content-Type, size, encoding, and structure of the
// request body. allowed lists the only accepted top-level field names.
// null values are treated as absent (removed from the returned map).
// Returns (map, nil) on success, or (nil, err) on a structural error.
func readJSONBody(r *http.Request, allowed []string) (map[string]json.RawMessage, error) {
	ct, _, err := mime.ParseMediaType(r.Header.Get("Content-Type"))
	if err != nil || ct != "application/json" {
		return nil, errors.New("bad content-type")
	}

	body, err := io.ReadAll(io.LimitReader(r.Body, maxBodyBytes+1))
	if err != nil {
		return nil, err
	}
	if len(body) > maxBodyBytes {
		return nil, errors.New("body too large")
	}
	if !utf8.Valid(body) {
		return nil, errors.New("not UTF-8")
	}

	dec := json.NewDecoder(bytes.NewReader(body))
	var raw map[string]json.RawMessage
	if err := dec.Decode(&raw); err != nil {
		return nil, err
	}
	if _, err := dec.Token(); !errors.Is(err, io.EOF) {
		return nil, errors.New("trailing content")
	}

	allowedSet := make(map[string]bool, len(allowed))
	for _, f := range allowed {
		allowedSet[f] = true
	}
	for k := range raw {
		if !allowedSet[k] {
			return nil, errors.New("unknown field")
		}
		if string(raw[k]) == "null" {
			delete(raw, k)
		}
	}

	return raw, nil
}
