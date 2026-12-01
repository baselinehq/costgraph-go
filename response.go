package costgraph

import (
	"context"
	"crypto/tls"
	"crypto/x509"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"regexp"
)

const maxResponseSize = 8 << 20

type APIError struct {
	StatusCode int
	Operation  string
	Code       string
	RequestID  string
}

func (e *APIError) Error() string {
	message := fmt.Sprintf("%s: CostGraph API returned HTTP %d %s", e.Operation, e.StatusCode, http.StatusText(e.StatusCode))
	if details, ok := errorDetails[e.Code]; ok {
		message += ". " + details.summary + ". " + details.action
		message += " Code: " + e.Code + "."
	} else {
		switch {
		case e.StatusCode == http.StatusUnauthorized:
			message += ". Use an active API key issued by the configured CostGraph deployment."
		case e.StatusCode == http.StatusForbidden:
			message += ". Check the key's permission scopes, account role, and access to the target tenant."
		case e.StatusCode == http.StatusNotFound:
			message += ". The resource or management API is unavailable. Check the resource identity and deployment API support."
		case e.StatusCode == http.StatusConflict:
			message += ". Refresh and create a new plan. Check for an existing resource before creating a duplicate."
		case e.StatusCode == http.StatusTooManyRequests:
			message += ". Wait before retrying. No automatic write retry was attempted."
		case e.StatusCode >= 500:
			message += ". Check whether the operation completed before retrying. Contact support if the failure persists."
		case e.StatusCode >= 300 && e.StatusCode < 400:
			message += ". The API endpoint redirected the request. Configure the deployment's API base URL."
		}
	}
	if validRequestID.MatchString(e.RequestID) {
		message += " Request ID: " + e.RequestID + "."
	}
	return message
}

func (e *APIError) DiagnosticField() string { return errorDetails[e.Code].field }

type requestError struct {
	operation string
	cause     error
}

func (e *requestError) Error() string {
	prefix := e.operation + ": CostGraph API request failed. "
	var dnsError *net.DNSError
	var unknownAuthority x509.UnknownAuthorityError
	var certificateError *tls.CertificateVerificationError
	var networkError net.Error
	switch {
	case errors.Is(e.cause, context.Canceled):
		return prefix + "The request was cancelled. Check whether a write completed before retrying."
	case errors.Is(e.cause, context.DeadlineExceeded):
		return prefix + "The request timed out. Check connectivity and whether a write completed before retrying."
	case errors.As(e.cause, &dnsError):
		return prefix + "The CostGraph API hostname could not be resolved. Check DNS and the configured API URL."
	case errors.As(e.cause, &unknownAuthority), errors.As(e.cause, &certificateError):
		return prefix + "TLS certificate verification failed. Check the deployment certificate and trusted certificate authorities."
	case errors.As(e.cause, &networkError) && networkError.Timeout():
		return prefix + "The connection timed out. Check connectivity and whether a write completed before retrying."
	default:
		return prefix + "Check API connectivity, firewall rules, and the configured API URL."
	}
}

func (e *requestError) Unwrap() error {
	return e.cause
}

func decode[T any](operation string, response *http.Response, err error) (T, error) {
	var value T
	if err != nil {
		return value, &requestError{operation: operation, cause: err}
	}
	defer response.Body.Close()
	if response.StatusCode < 200 || response.StatusCode >= 300 {
		apiError := &APIError{StatusCode: response.StatusCode, Operation: operation}
		apiError.Code, apiError.RequestID = decodeErrorBody(response.Body)
		return value, apiError
	}
	if response.StatusCode == http.StatusNoContent {
		return value, nil
	}
	body, err := io.ReadAll(io.LimitReader(response.Body, maxResponseSize+1))
	if err != nil {
		return value, &requestError{operation: operation, cause: err}
	}
	if len(body) > maxResponseSize {
		return value, fmt.Errorf("%s: CostGraph API response exceeds the size limit", operation)
	}
	var envelope struct {
		Status string `json:"status"`
	}
	if json.Unmarshal(body, &envelope) != nil || envelope.Status != "success" || json.Unmarshal(body, &value) != nil {
		return value, fmt.Errorf("%s: invalid CostGraph API response", operation)
	}
	return value, nil
}

var validRequestID = regexp.MustCompile(`^(?:[0-9a-fA-F]{32}|[0-9a-fA-F]{8}-[0-9a-fA-F]{4}-[0-9a-fA-F]{4}-[0-9a-fA-F]{4}-[0-9a-fA-F]{12})$`)

func decodeErrorBody(reader io.Reader) (code, requestID string) {
	body, err := io.ReadAll(io.LimitReader(reader, 4097))
	if err != nil || len(body) > 4096 {
		return "", ""
	}
	var envelope struct {
		Code      string `json:"code"`
		RequestID string `json:"request_id"`
	}
	if json.Unmarshal(body, &envelope) != nil {
		return "", ""
	}
	if _, allowed := errorDetails[envelope.Code]; allowed {
		code = envelope.Code
	}
	if validRequestID.MatchString(envelope.RequestID) {
		requestID = envelope.RequestID
	}
	return code, requestID
}
