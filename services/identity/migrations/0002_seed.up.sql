-- 0002_seed.up.sql

-- 1. Insert permissions
INSERT INTO permissions (slug, resource) VALUES
    ('ticket:create', 'Ticket'),
    ('ticket:read:own', 'Ticket'),
    ('ticket:read:all', 'Ticket'),
    ('ticket:update:own', 'Ticket'),
    ('ticket:update:any', 'Ticket'),
    ('ticket:delete', 'Ticket'),
    ('ticket:assign', 'Ticket'),
    ('ticket:comment:own', 'Comment'),
    ('ticket:comment:any', 'Comment'),
    ('user:invite', 'User'),
    ('user:read:own', 'User'),
    ('user:read:all', 'User'),
    ('user:update:own', 'User'),
    ('user:update:any', 'User'),
    ('user:delete', 'User'),
    ('user:role:assign', 'User'),
    ('role:create', 'RBAC'),
    ('role:read', 'RBAC'),
    ('role:update', 'RBAC'),
    ('role:delete', 'RBAC'),
    ('permission:read', 'RBAC'),
    ('ai_model:read', 'AI'),
    ('ai_model:swap', 'AI'),
    ('ai_result:override', 'AI'),
    ('audit_log:read', 'System'),
    ('system:config:read', 'System'),
    ('system:config:update', 'System'),
    ('dashboard:read', 'System')
ON CONFLICT (slug) DO NOTHING;

-- 2. Insert roles
INSERT INTO roles (name, description, is_system) VALUES
    ('customer', 'External customer', true),
    ('support_agent', 'Support Agent', true),
    ('admin', 'Administrator', true),
    ('super_admin', 'Super Administrator', true)
ON CONFLICT (name) DO NOTHING;

-- 3. Map Customer permissions
INSERT INTO role_permissions (role_id, permission_id)
SELECT r.id, p.id FROM roles r, permissions p
WHERE r.name = 'customer' AND p.slug IN (
    'ticket:create', 'ticket:read:own', 'ticket:update:own', 'ticket:comment:own', 'user:read:own', 'user:update:own'
) ON CONFLICT DO NOTHING;

-- 4. Map Support Agent permissions
INSERT INTO role_permissions (role_id, permission_id)
SELECT r.id, p.id FROM roles r, permissions p
WHERE r.name = 'support_agent' AND p.slug IN (
    'ticket:create', 'ticket:read:own', 'ticket:read:all', 'ticket:update:any', 'ticket:comment:own', 'ticket:comment:any',
    'user:read:own', 'user:update:own'
) ON CONFLICT DO NOTHING;

-- 5. Map Admin permissions
INSERT INTO role_permissions (role_id, permission_id)
SELECT r.id, p.id FROM roles r, permissions p
WHERE r.name = 'admin' AND p.slug IN (
    'ticket:create', 'ticket:read:own', 'ticket:read:all', 'ticket:update:any', 'ticket:assign', 'ticket:comment:own', 'ticket:comment:any',
    'user:read:own', 'user:update:own', 'user:read:all', 'user:update:any', 'user:role:assign',
    'ai_model:read', 'ai_model:swap', 'ai_result:override',
    'audit_log:read', 'dashboard:read', 'system:config:read', 'permission:read', 'role:read', 'user:invite'
) ON CONFLICT DO NOTHING;

-- 6. Map Super Admin permissions (All)
INSERT INTO role_permissions (role_id, permission_id)
SELECT r.id, p.id FROM roles r, permissions p
WHERE r.name = 'super_admin'
ON CONFLICT DO NOTHING;
