package kql

import (
	"context"
	"fmt"
)

// fakeResolver is the shared ResourceTypeResolver test double for this package.
type fakeResolver struct {
	types map[string]string
	err   error
}

func (f *fakeResolver) ResolveResourceType(ctx context.Context, kind string) (string, error) {
	if f.err != nil {
		return "", f.err
	}
	t, ok := f.types[kind]
	if !ok {
		return "", fmt.Errorf("fakeResolver: unknown kind %q", kind)
	}
	return t, nil
}

var errFakeResolve = fmt.Errorf("fakeResolver: forced error")
