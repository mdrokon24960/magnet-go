package transport

import (
	"context"
	"strings"

	"github.com/golang-jwt/jwt/v5"
	"github.com/magnet/identity/app"
	"github.com/magnet/infra/middleware"
	pb "github.com/magnet/infra/proto"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
)

// GRPCServer implements the identityv1.IdentityServiceServer interface.
type GRPCServer struct {
	pb.UnimplementedIdentityServiceServer
	authApp *app.AuthApp
	rbacApp *app.RBACApp
	secret  string
}

func NewGRPCServer(authApp *app.AuthApp, rbacApp *app.RBACApp, secret string) *GRPCServer {
	return &GRPCServer{
		authApp: authApp,
		rbacApp: rbacApp,
		secret:  secret,
	}
}

func (s *GRPCServer) ValidateToken(ctx context.Context, req *pb.ValidateTokenRequest) (*pb.ValidateTokenResponse, error) {
	raw := strings.TrimPrefix(req.Token, "Bearer ")
	claims := &middleware.Claims{}
	_, err := jwt.ParseWithClaims(raw, claims, func(*jwt.Token) (any, error) {
		return []byte(s.secret), nil
	})
	if err != nil {
		return &pb.ValidateTokenResponse{Valid: false}, nil
	}
	return &pb.ValidateTokenResponse{
		Valid:   true,
		UserId:  claims.UserID,
		Email:   claims.Email,
		Roles:   claims.Roles,
	}, nil
}

func (s *GRPCServer) GetUserPermissions(ctx context.Context, req *pb.GetUserPermissionsRequest) (*pb.GetUserPermissionsResponse, error) {
	perms, err := s.rbacApp.GetPermissions(ctx, req.UserId)
	if err != nil {
		return nil, status.Error(codes.Internal, "failed to get permissions")
	}
	return &pb.GetUserPermissionsResponse{Permissions: perms}, nil
}

func (s *GRPCServer) GetUserByID(ctx context.Context, req *pb.GetUserByIDRequest) (*pb.UserResponse, error) {
	u, err := s.rbacApp.GetUser(ctx, req.UserId)
	if err != nil {
		return nil, status.Error(codes.NotFound, "user not found")
	}
	roles := make([]string, len(u.Roles))
	for i, r := range u.Roles {
		roles[i] = r.Name
	}
	return &pb.UserResponse{
		UserId:   u.ID,
		Username: u.Username,
		Email:    u.Email,
		Status:   string(u.Status),
		Roles:    roles,
	}, nil
}

func (s *GRPCServer) ListUsers(ctx context.Context, req *pb.ListUsersRequest) (*pb.ListUsersResponse, error) {
	users, total, err := s.authApp.ListUsers(ctx, req.Page, req.PageSize)
	if err != nil {
		return nil, status.Error(codes.Internal, "failed to list users")
	}

	pbUsers := make([]*pb.UserResponse, len(users))
	for i, u := range users {
		rolesRow, _ := s.authApp.ListRolesForUser(ctx, u.ID)
		roles := make([]string, len(rolesRow))
		for j, rr := range rolesRow {
			roles[j] = rr.Name
		}

		pbUsers[i] = &pb.UserResponse{
			UserId:   u.ID.String(),
			Username: u.Username,
			Email:    u.Email,
			Status:   string(u.Status),
			Roles:    roles,
		}
	}
	return &pb.ListUsersResponse{Users: pbUsers, Total: total}, nil
}

func (s *GRPCServer) ListRoles(ctx context.Context, req *pb.ListRolesRequest) (*pb.ListRolesResponse, error) {
	roles, err := s.authApp.ListRoles(ctx)
	if err != nil {
		return nil, status.Error(codes.Internal, "failed to list roles")
	}

	pbRoles := make([]*pb.RoleResponse, len(roles))
	for i, r := range roles {
		perms, _ := s.authApp.ListPermissionsForRole(ctx, r.ID)
		pbRoles[i] = &pb.RoleResponse{
			Id:          r.ID.String(),
			Name:        r.Name,
			Description: r.Description.String,
			IsSystem:    r.IsSystem,
			Permissions: perms,
		}
	}
	return &pb.ListRolesResponse{Roles: pbRoles}, nil
}

func (s *GRPCServer) ListPermissions(ctx context.Context, req *pb.ListPermissionsRequest) (*pb.ListPermissionsResponse, error) {
	perms, err := s.authApp.ListPermissions(ctx)
	if err != nil {
		return nil, status.Error(codes.Internal, "failed to list permissions")
	}

	pbPerms := make([]*pb.PermissionResponse, len(perms))
	for i, p := range perms {
		pbPerms[i] = &pb.PermissionResponse{
			Id:       p.ID.String(),
			Slug:     p.Slug,
			Resource: p.Resource,
		}
	}
	return &pb.ListPermissionsResponse{Permissions: pbPerms}, nil
}

func (s *GRPCServer) ProvisionUser(ctx context.Context, req *pb.ProvisionUserRequest) (*pb.UserResponse, error) {
	u, err := s.authApp.Register(ctx, req.Username, req.Email, req.Password)
	if err != nil {
		return nil, status.Error(codes.AlreadyExists, err.Error())
	}
	return &pb.UserResponse{
		UserId:   u.ID,
		Username: u.Username,
		Email:    u.Email,
		Status:   string(u.Status),
	}, nil
}

func (s *GRPCServer) DeleteUser(ctx context.Context, req *pb.DeleteUserRequest) (*pb.DeleteUserResponse, error) {
	err := s.authApp.DeleteUser(ctx, req.UserId)
	if err != nil {
		return nil, status.Error(codes.Internal, "failed to delete user")
	}
	return &pb.DeleteUserResponse{Success: true}, nil
}

func (s *GRPCServer) UpdateUserStatus(ctx context.Context, req *pb.UpdateUserStatusRequest) (*pb.UpdateUserStatusResponse, error) {
	err := s.authApp.UpdateStatus(ctx, req.UserId, req.Status)
	if err != nil {
		return nil, status.Error(codes.Internal, "failed to update user status")
	}
	return &pb.UpdateUserStatusResponse{Success: true}, nil
}

func (s *GRPCServer) UpdateUserRole(ctx context.Context, req *pb.UpdateUserRoleRequest) (*pb.UpdateUserRoleResponse, error) {
	var err error
	actorID := "" // In a real system, get from JWT context.
	if req.Revoke {
		err = s.rbacApp.RevokeRole(ctx, actorID, req.UserId, req.RoleName)
	} else {
		err = s.rbacApp.AssignRole(ctx, actorID, req.UserId, req.RoleName)
	}

	if err != nil {
		return nil, status.Error(codes.Internal, "failed to update role")
	}
	return &pb.UpdateUserRoleResponse{Success: true}, nil
}

func (s *GRPCServer) CreateRole(ctx context.Context, req *pb.CreateRoleRequest) (*pb.RoleResponse, error) {
	row, err := s.rbacApp.CreateRole(ctx, req.Name, req.Description, req.Permissions)
	if err != nil {
		return nil, status.Error(codes.Internal, "failed to create role")
	}
	return &pb.RoleResponse{
		Id:          row.ID,
		Name:        row.Name,
		Description: row.Description,
		IsSystem:    row.IsSystem,
		Permissions: req.Permissions,
	}, nil
}

func (s *GRPCServer) UpdateRole(ctx context.Context, req *pb.UpdateRoleRequest) (*pb.RoleResponse, error) {
	err := s.rbacApp.UpdateRole(ctx, req.RoleId, req.Description, req.Permissions)
	if err != nil {
		return nil, status.Error(codes.Internal, "failed to update role")
	}
	return &pb.RoleResponse{
		Id:          req.RoleId,
		Description: req.Description,
		Permissions: req.Permissions,
	}, nil
}

func (s *GRPCServer) DeleteRole(ctx context.Context, req *pb.DeleteRoleRequest) (*pb.DeleteRoleResponse, error) {
	err := s.rbacApp.DeleteRole(ctx, req.RoleId)
	if err != nil {
		return nil, status.Error(codes.Internal, "failed to delete role")
	}
	return &pb.DeleteRoleResponse{Success: true}, nil
}
