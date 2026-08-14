package common

import (
	"encoding/json"
	"errors"
	"net/http"
)

func DecodeJSON[T any](w http.ResponseWriter, r *http.Request, maxBytes int64) (T, error) {
	var dest T

	r.Body = http.MaxBytesReader(w, r.Body, maxBytes)

	decoder := json.NewDecoder(r.Body)
	decoder.DisallowUnknownFields()

	err := decoder.Decode(&dest)
	if err != nil {
		return dest, err
	}

	if decoder.More() {
		return dest, errors.New("Request body must contain only a single JSON object")
	}
	return dest, nil
}

func ParseJSON[T any](raw []byte) (T, error) {
	var dest T

	err := json.Unmarshal(raw, &dest)
	if err != nil {
		return dest, err
	}

	return dest, nil
}
