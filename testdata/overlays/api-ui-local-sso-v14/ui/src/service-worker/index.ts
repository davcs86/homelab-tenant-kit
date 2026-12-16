import { self } from '$app/service-worker';

// Kit CI's overlay: a service worker typed as a worker, by its own tsconfig.json beside it. ExtendableEvent is a
// worker type only, so the kit's ui/tsconfig.json, which types src/ with DOM, must leave this directory out.
self.addEventListener('install', (event: ExtendableEvent) => {
	event.waitUntil(self.skipWaiting());
});
