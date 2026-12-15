-- tenantkit: kit-owned. tenantkit.yaml's acl.one_role_per_resource (spec 2026-12-09 §6.9): a user holds at most one role
-- on a resource. Applied only when the option is set, as the stream kit_one_role_per_resource after the kit's own; a
-- second role on a resource is refused (acl.ErrOneRolePerResource).
CREATE UNIQUE INDEX grants_one_role_per_resource ON grants (user_id, resource_type, resource_id);
