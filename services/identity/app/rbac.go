package app

import (
	"context"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgtype"
	"github.com/magnet/identity/domain"
	"github.com/magnet/identity/repository"
	"github.com/magnet/infra/mq"
)

// RBACApp handles user and role administration.
type RBACApp struct {
	repo  *repository.Queries
	pub   Publisher
	cache Cache // nil-safe: cache ops skipped when nil
}

func NewRBACApp(repo *repository.Queries, pub Publisher, c Cache) *RBACApp {
	return &RBACApp{repo: repo, pub: pub, cache: c}
}

// GetUser returns user details and their roles.
func (r *RBACApp) GetUser(ctx context.Context, id string) (*domain.User, error) {
	uid, err := uuid.Parse(id)
	if err != nil {
		return nil, err
	}
	row, err := r.repo.GetUserByID(ctx, uid)
	if err != nil {
		return nil, ErrUserNotFound
	}
	rolesRow, _ := r.repo.GetRolesForUser(ctx, uid)

	roles := make([]domain.Role, len(rolesRow))
	for i, rr := range rolesRow {
		roles[i] = domain.Role{
			ID:          rr.ID.String(),
			Name:        rr.Name,
			Description: rr.Description.String,
			IsSystem:    rr.IsSystem,
		}
	}

	u := &domain.User{
		ID:       row.ID.String(),
		Username: row.Username,
		Email:    row.Email,
		Status:   domain.UserStatus(row.Status),
		Roles:    roles,
	}
	u.Permissions = u.PermissionSlugs()
	return u, nil
}

// AssignRole assigns a role to a user. Admin/SuperAdmin only internally.
func (r *RBACApp) AssignRole(ctx context.Context, actorID string, userID string, roleName string) error {
	uid, err := uuid.Parse(userID)
	if err != nil {
		return err
	}
	role, err := r.repo.GetRoleByName(ctx, roleName)
	if err != nil {
		return ErrRoleNotFound
	}
	if err := r.repo.AssignRoleToUser(ctx, repository.AssignRoleToUserParams{
		UserID: uid,
		RoleID: role.ID,
	}); err != nil {
		return err
	}

	actorUid, _ := uuid.Parse(actorID)
	// Audit
	_ = r.repo.LogAudit(ctx, repository.LogAuditParams{
		ActorID:  actorUid,
		Action:   "assign_role",
		Resource: pgtype.Text{String: "user:" + userID + ":role:" + roleName, Valid: true},
	})

	// Invalidate permission cache so next request re-fetches from DB
	if r.cache != nil {
		_ = r.cache.InvalidatePermissions(ctx, userID)
	}

	// Notify
	if r.pub != nil {
		_ = r.pub.PublishToExchange(ctx, mq.ExchangeIdentity, "user.role_assigned", map[string]string{
			"actor_id": actorID,
			"user_id":  userID,
			"role":     roleName,
		})
	}

	return nil
}

// RevokeRole revokes a role and invalidates the permission cache.
func (r *RBACApp) RevokeRole(ctx context.Context, actorID, userID, roleName string) error {
	uid, _ := uuid.Parse(userID)
	role, err := r.repo.GetRoleByName(ctx, roleName)
	if err != nil {
		return ErrRoleNotFound
	}
	_ = r.repo.RevokeRoleFromUser(ctx, repository.RevokeRoleFromUserParams{
		UserID: uid,
		RoleID: role.ID,
	})

	// Invalidate permission cache immediately
	if r.cache != nil {
		_ = r.cache.InvalidatePermissions(ctx, userID)
	}

	return nil
}

// GetPermissions returns list of flattened permission slugs.
// Used by gRPC Server for ValidateToken.
func (r *RBACApp) GetPermissions(ctx context.Context, id string) ([]string, error) {
	// Try cache first
	if r.cache != nil {
		if perms, err := r.cache.GetPermissions(ctx, id); err == nil && perms != nil {
			return perms, nil
		}
	}
	uid, err := uuid.Parse(id)
	if err != nil {
		return nil, err
	}
	return r.repo.GetPermissionsForUser(ctx, uid)
}

func (r *RBACApp) CreateRole(ctx context.Context, name, desc string, permissions []string) (*domain.Role, error) {
	row, err := r.repo.CreateRole(ctx, repository.CreateRoleParams{
		Name: name,
		Description: pgtype.Text{String: desc, Valid: true},
	})
	if err != nil {
		return nil, err
	}

	for _, perm := range permissions {
		_ = r.repo.AddPermissionToRole(ctx, repository.AddPermissionToRoleParams{
			RoleID: row.ID,
			Slug:   perm,
		})
	}

	return &domain.Role{
		ID: row.ID.String(),
		Name: row.Name,
		Description: row.Description.String,
		IsSystem: row.IsSystem,
	}, nil
}

func (r *RBACApp) UpdateRole(ctx context.Context, id string, desc string, permissions []string) error {
	uid, err := uuid.Parse(id)
	if err != nil {
		return err
	}
	
	_, err = r.repo.UpdateRole(ctx, repository.UpdateRoleParams{
		ID: uid,
		Description: pgtype.Text{String: desc, Valid: true},
	})
	if err != nil {
		return err
	}

	_ = r.repo.DeletePermissionsForRole(ctx, uid)

	for _, perm := range permissions {
		_ = r.repo.AddPermissionToRole(ctx, repository.AddPermissionToRoleParams{
			RoleID: uid,
			Slug:   perm,
		})
	}
	return nil
}

func (r *RBACApp) DeleteRole(ctx context.Context, id string) error {
	uid, err := uuid.Parse(id)
	if err != nil {
		return err
	}
	return r.repo.DeleteRole(ctx, uid)
}
