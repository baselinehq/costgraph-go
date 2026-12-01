package costgraph

import (
	"context"
	"fmt"
	"net"
	"strings"
	"testing"
)

func TestErrorBodySafety(t *testing.T) {
	id := "0123456789abcdef0123456789abcdef"
	cases := []struct {
		name, body, code, requestID string
	}{
		{"known code", `{"code":"aws_bucket_list_denied","message":"secret-value","action":"secret-value","field":"secret-value","request_id":"` + id + `"}`, "aws_bucket_list_denied", id},
		{"legacy code", `{"code":"virtual_tag_exists"}`, "virtual_tag_exists", ""},
		{"unknown code", `{"code":"secret-value","message":"secret-value"}`, "", ""},
		{"untrusted ID", `{"code":"aws_bucket_list_denied","request_id":"secret-value"}`, "aws_bucket_list_denied", ""},
		{"oversized response", `{"code":"aws_bucket_list_denied"}` + strings.Repeat(" ", 4096), "", ""},
		{"malformed response", `{"code":"aws_bucket_list_denied"`, "", ""},
		{"HTML response", `<html>secret-value</html>`, "", ""},
	}
	for _, test := range cases {
		t.Run(test.name, func(t *testing.T) {
			code, requestID := decodeErrorBody(strings.NewReader(test.body))
			if code != test.code || requestID != test.requestID {
				t.Fatalf("unexpected decoded error: %q %q", code, requestID)
			}
			err := &APIError{StatusCode: 400, Operation: "connect AWS integration", Code: code, RequestID: requestID}
			if strings.Contains(err.Error(), "secret-value") {
				t.Fatal("upstream text leaked")
			}
			if code == "aws_bucket_list_denied" && (err.DiagnosticField() != "bucket" || !strings.Contains(err.Error(), "s3:ListBucket")) {
				t.Fatal("missing actionable bucket diagnostic")
			}
		})
	}
}

func TestTransportErrorsDoNotExposeURLs(t *testing.T) {
	for _, cause := range []error{context.DeadlineExceeded, context.Canceled, &net.DNSError{Err: "secret-value", Name: "secret-value"}} {
		err := &requestError{operation: "connect integration", cause: fmt.Errorf("https://secret-value: %w", cause)}
		if strings.Contains(err.Error(), "secret-value") {
			t.Fatal("transport details leaked")
		}
	}
}
