package activity

import (
	"context"

	"daemon-village/internal/roles"
)

// Source is an app that needs code of its own, because it sends no webhooks or
// needs custom logic. It only reads, and never puts credentials in an error.
type Source interface {
	Name() string
	// Roles are the parts its container plays, and Events all it may report.
	Roles() []roles.Role
	Events() []Type
	// Run reports events until the context ends.
	Run(ctx context.Context, emit func(Event)) error
}
