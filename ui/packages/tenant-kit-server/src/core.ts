// The parts of this package that need no SvelteKit, for a tenant's plain Node code and tests: this entry, unlike the
// package's main one, does not import '$app/server'. Each is the same export as the main entry's.
export { deviceLabel } from './device-label.js';
export { refusalOf, type Refusal } from './refusal.js';
export {
	BadRequestSchema,
	QuotaFailureSchema,
	RetryInfoSchema
} from './gen/google/rpc/error_details_pb.js';
export {
	PermTenantkitUsersManage,
	PermTenantkitUsersRead
} from './gen/tenantkit/identity/v1/permissions.gen.js';
