package output

import (
	"errors"
	"fmt"
	"net/http"
	"strings"
	"testing"

	"github.com/voiceflow/cli/internal/sdk/models/sdkerrors"
)

// In human mode, Error prints the failure and returns it marked as reported,
// so cmd/vf/main.go does not print it a second time. See reported.go.

func TestHumanModeReportsAnAPIErrorOnce(t *testing.T) {
	ResetAgentMode()
	t.Cleanup(ResetAgentMode)

	body := `{"statusCode":404,"message":"Project not found"}`
	res := &http.Response{StatusCode: http.StatusNotFound, Status: "404 Not Found", Header: http.Header{}}
	apiErr := sdkerrors.NewSDKDefaultError("API error occurred", http.StatusNotFound, body, res)

	got, printed := reportError(t, apiErr, false)

	if n := strings.Count(printed, "Project not found"); n != 1 {
		t.Errorf("printed the body %d times, want once:\n%s", n, printed)
	}
	if !strings.Contains(printed, "API Error (HTTP 404):\n") {
		t.Errorf("printed %q, want the status line with nothing after it", printed)
	}
	if got == nil || got.Error() != "" {
		t.Fatalf("Error returned %v, want an error marked as already reported", got)
	}
	var sdkErr *sdkerrors.SDKDefaultError
	if !errors.As(got, &sdkErr) || sdkErr.StatusCode != http.StatusNotFound {
		t.Errorf("the reported error lost the SDK error it wraps: %#v", got)
	}
}

// The suppressed line was the only place that said why a status the operation
// never documents is an error. The status line keeps that message.
func TestHumanModeNamesAnUndocumentedStatus(t *testing.T) {
	ResetAgentMode()
	t.Cleanup(ResetAgentMode)

	res := &http.Response{StatusCode: http.StatusOK, Status: "200 OK", Header: http.Header{}}
	apiErr := sdkerrors.NewSDKDefaultError("unknown status code returned", http.StatusOK, "{}", res)

	got, printed := reportError(t, apiErr, false)

	if !strings.Contains(printed, "API Error (HTTP 200): unknown status code returned\n") {
		t.Errorf("printed %q, want the SDK's message on the status line", printed)
	}
	if got == nil || got.Error() != "" {
		t.Fatalf("Error returned %v, want an error marked as already reported", got)
	}
}

func TestHumanModeReportsAConnectionErrorOnce(t *testing.T) {
	ResetAgentMode()
	t.Cleanup(ResetAgentMode)

	cause := errors.New("dial tcp 127.0.0.1:9: connect: connection refused")
	connErr := fmt.Errorf("error sending request: %w", cause)

	got, printed := reportError(t, connErr, false)

	if want := "\nError: error sending request: dial tcp 127.0.0.1:9: connect: connection refused\n"; printed != want {
		t.Errorf("printed %q, want %q", printed, want)
	}
	if got == nil || got.Error() != "" {
		t.Fatalf("Error returned %v, want an error marked as already reported", got)
	}
	if !errors.Is(got, cause) {
		t.Errorf("the reported error lost its cause: %#v", got)
	}
}
