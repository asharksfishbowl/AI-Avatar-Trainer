package providers

import (
	"context"
	"fmt"
	"sort"
)

// Registry holds one or more avatar backends and routes MintSession by name.
type Registry struct {
	Default ProviderName
	byName  map[ProviderName]AvatarProvider
}

// NewRegistry builds a multi-provider registry. defaultName must exist in list.
func NewRegistry(defaultName ProviderName, list ...AvatarProvider) (*Registry, error) {
	if len(list) == 0 {
		return nil, fmt.Errorf("providers: at least one backend is required")
	}
	r := &Registry{
		Default: defaultName,
		byName:  make(map[ProviderName]AvatarProvider, len(list)),
	}
	for _, p := range list {
		r.byName[p.Name()] = p
	}
	if defaultName == "" {
		r.Default = list[0].Name()
	}
	if _, ok := r.byName[r.Default]; !ok {
		return nil, fmt.Errorf("providers: default %q is not registered", r.Default)
	}
	return r, nil
}

func (r *Registry) Name() ProviderName { return r.Default }

func (r *Registry) Names() []ProviderName {
	out := make([]ProviderName, 0, len(r.byName))
	for name := range r.byName {
		out = append(out, name)
	}
	sort.Slice(out, func(i, j int) bool { return out[i] < out[j] })
	return out
}

func (r *Registry) Get(name ProviderName) (AvatarProvider, bool) {
	if name == "" {
		name = r.Default
	}
	p, ok := r.byName[name]
	return p, ok
}

func (r *Registry) Healthy(ctx context.Context) error {
	p, ok := r.Get(r.Default)
	if !ok {
		return fmt.Errorf("providers: missing default %q", r.Default)
	}
	return p.Healthy(ctx)
}

// MintSession routes to req.Provider, or the registry default when empty.
func (r *Registry) MintSession(ctx context.Context, req SessionRequest) (*SessionTicket, error) {
	name := ProviderName(req.Provider)
	p, ok := r.Get(name)
	if !ok {
		return nil, fmt.Errorf("providers: unknown provider %q (available: %v)", req.Provider, r.Names())
	}
	return p.MintSession(ctx, req)
}

// Ensure Registry satisfies AvatarProvider for single-provider call sites.
var _ AvatarProvider = (*Registry)(nil)
