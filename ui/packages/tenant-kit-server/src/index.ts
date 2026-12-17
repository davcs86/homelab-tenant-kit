// SvelteKit refuses to bundle this package into code that runs in the browser. Plain Node cannot load this entry;
// ./core (src/core.ts) holds the parts that need no SvelteKit.
import '$app/server';

export { loadEnv, type EnvSpec, type EnvVar } from './env.js';
export { originGuard } from './origin.js';
export { sessionCookie } from './cookie.js';
export { createApiClient, type ApiClient, type ApiClientOptions, type Clients } from './client.js';
export { auth, sessionHandle, type User } from './auth.js';
export { deviceLabel } from './device-label.js';
export { healthRoutes } from './health.js';
export { offlineRoutes } from './offline.js';
export {
	createOidcFlow,
	safeReturnTo,
	type OidcClaims,
	type OidcFailure,
	type OidcFlow,
	type OidcFlowConfig,
	type OidcOutcome
} from './oidc/flow.js';
export { CALLBACK_PATH, checkIssuer, type Purpose as OidcPurpose } from './oidc/relying-party.js';
export { toHttpError, lastManagerRefused } from './errors.js';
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
