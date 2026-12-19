package commands

import "github.com/akane-bot/akane/internal/domain/command"

// Roles resolves the caller's role from configured JID lists. It is a simple
// static policy for v1; a database-backed policy can implement the same method.
type Roles struct {
	owners map[string]bool
	admins map[string]bool
}

func NewRoles(owners, admins []string) *Roles {
	return &Roles{owners: set(owners), admins: set(admins)}
}

// Role reports the highest role matching sender. Owner wins over admin.
func (r *Roles) Role(_, sender string) command.Role {
	switch {
	case r.owners[sender]:
		return command.RoleOwner
	case r.admins[sender]:
		return command.RoleAdmin
	default:
		return command.RoleUser
	}
}

func set(in []string) map[string]bool {
	m := make(map[string]bool, len(in))
	for _, v := range in {
		if v != "" {
			m[v] = true
		}
	}
	return m
}
