package cardigann

import (
	"errors"
	"strings"
	"testing"
)

func TestFilterChainRun(t *testing.T) {
	t.Parallel()
	errStep := errors.New("step failed")
	add := func(s string) filterStep {
		return func(value string, _ map[string]any) (string, error) { return value + s, nil }
	}
	fail := func(string, map[string]any) (string, error) { return "", errStep }
	grow := func(string, map[string]any) (string, error) { return strings.Repeat("x", maxFilterValue+1), nil }
	tests := []struct {
		name    string
		chain   filterChain
		want    string
		wantErr error
	}{
		{name: "no filters", chain: nil, want: "a"},
		{name: "in order", chain: filterChain{add("b"), add("c")}, want: "abc"},
		{name: "stops at the first error", chain: filterChain{add("b"), fail, add("c")}, wantErr: errStep},
		{name: "result at the size limit", chain: filterChain{func(string, map[string]any) (string, error) { return strings.Repeat("x", maxFilterValue), nil }}, want: strings.Repeat("x", maxFilterValue)},
		{name: "result over the size limit", chain: filterChain{grow, add("c")}, wantErr: errFilterTooLarge},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			got, err := tt.chain.run("a", nil)
			if !errors.Is(err, tt.wantErr) {
				t.Fatalf("run() error = %v, want %v", err, tt.wantErr)
			}
			if got != tt.want {
				t.Errorf("run() = %q, want %q", got, tt.want)
			}
		})
	}
}
