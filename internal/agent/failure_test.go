package agent

import (
	"errors"
	"strings"
	"testing"

	"github.com/emmyfong/snow/internal/provider"
)

func TestFailureMessageOmitsKind(t *testing.T) {
	for _, kind := range []provider.Kind{provider.KindBadKey, provider.KindNoKey, provider.KindModelNotFound, provider.KindRateLimited, provider.KindOverloaded, provider.KindContextTooLong, provider.KindNetwork, provider.KindOther} {
		t.Run(kind.String(), func(t *testing.T) {
			const cause = "vendor detail"
			got := failure(&provider.Error{Kind: kind, Err: errors.New(cause)})
			if got.Message != cause || strings.Contains(got.Message, kind.String()) {
				t.Fatalf("message = %q, want only %q", got.Message, cause)
			}
		})
	}
	if got := failure(&provider.Error{Kind: provider.KindBadKey}); got.Message != "" {
		t.Fatalf("nil cause message = %q, want empty", got.Message)
	}
}

func TestSaveFailureDropsRepeatedTitle(t *testing.T) {
	if got := saveFailure(errors.New("save conversation: disk full")); got.Message != "disk full" {
		t.Fatalf("message = %q, want disk full", got.Message)
	}
}
