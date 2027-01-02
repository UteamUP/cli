package client

import (
	"errors"
	"net/url"
	"strings"
)

const (
	sensorExportPathPrefix = "/api/sensor-exports/"
	redactedPathValue      = "[REDACTED]"
)

// pathSecret returns the credential carried in a request path, or "" when it has none.
func pathSecret(path string) string {
	if len(path) <= len(sensorExportPathPrefix) || !strings.EqualFold(path[:len(sensorExportPathPrefix)], sensorExportPathPrefix) {
		return ""
	}
	return path[len(sensorExportPathPrefix):]
}

func redactSecretText(path, text string) string {
	secret := pathSecret(path)
	if secret == "" {
		return text
	}
	text = strings.ReplaceAll(text, secret, redactedPathValue)
	if decoded, err := url.PathUnescape(secret); err == nil && decoded != "" {
		text = strings.ReplaceAll(text, decoded, redactedPathValue)
	}
	return text
}

func redactSecretPath(path string) string {
	if pathSecret(path) == "" {
		return path
	}
	return sensorExportPathPrefix + redactedPathValue
}

// redactTransportError cleans the URL that net/http puts in its errors, keeping the
// error chain intact so retry classification still works.
func redactTransportError(path string, err error) error {
	var urlErr *url.Error
	if pathSecret(path) != "" && errors.As(err, &urlErr) {
		urlErr.URL = redactSecretText(path, urlErr.URL)
	}
	return err
}
