package kind

import "testing"

func TestOf(t *testing.T) {
	brief := []string{
		"ReadAll",
		"kubectl rollout",
		"nil pointer dereference",
		"context deadline exceeded",
	}
	for _, s := range brief {
		if got := Of(s); got != Brief {
			t.Errorf("%q -> %s, want brief", s, got)
		}
	}
	full := []string{
		"dial tcp 10.1.2.3:6379: connect: connection refused",
		"ERROR order-service checkout failed\nthe handler timed out",
	}
	for _, s := range full {
		if got := Of(s); got != Full {
			t.Errorf("%q -> %s, want full", s, got)
		}
	}
}
