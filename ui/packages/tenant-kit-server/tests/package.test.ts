import { execFileSync } from 'node:child_process';
import { mkdtempSync, readFileSync, rmSync } from 'node:fs';
import { tmpdir } from 'node:os';
import { join } from 'node:path';
import { describe, expect, it } from 'vitest';

const root = new URL('..', import.meta.url).pathname;

// Every condition name used anywhere in an exports map.
function conditions(exports: unknown): string[] {
	if (typeof exports !== 'object' || exports === null) return [];
	return Object.entries(exports).flatMap(([key, value]) => [
		...(key.startsWith('.') ? [] : [key]),
		...conditions(value)
	]);
}

describe('package', () => {
	it('the package exposes no browser entry', () => {
		const dir = mkdtempSync(join(tmpdir(), 'tenant-kit-server-pack-'));
		try {
			execFileSync('pnpm', ['run', '--silent', 'build'], { cwd: root, stdio: 'pipe' });
			execFileSync('pnpm', ['pack', '--pack-destination', dir], { cwd: root, stdio: 'pipe' });
			execFileSync('sh', ['-c', 'tar -xzf *.tgz'], { cwd: dir });
			const pkg = JSON.parse(readFileSync(join(dir, 'package', 'package.json'), 'utf8'));

			expect([...new Set(conditions(pkg.exports))].sort()).toEqual(['node', 'types']);
			expect(pkg.browser).toBeUndefined();
			const entry = pkg.exports['.'];
			const js = readFileSync(join(dir, 'package', entry.node), 'utf8');
			expect(js).toContain("import '$app/server';");
			const types = readFileSync(join(dir, 'package', entry.types), 'utf8');
			expect(types).toContain('createApiClient');
			// Kit v1.4.2: the session list's device label, which a tenant's own sign-in needs too.
			expect(types).toMatch(/\bdeviceLabel\b/);
		} finally {
			rmSync(dir, { recursive: true, force: true });
		}
	}, 60_000);

	// Kit v1.4.2: a tenant's plain Node tests import the parts that need no SvelteKit from ./core; the main entry still
	// refuses to load outside SvelteKit ($app/server).
	it('the core entry loads in plain Node, without SvelteKit', () => {
		// Unpacked inside the package, so the tarball's imports resolve to its installed dependencies.
		const dir = mkdtempSync(join(root, '.pack-'));
		try {
			execFileSync('pnpm', ['run', '--silent', 'build'], { cwd: root, stdio: 'pipe' });
			execFileSync('pnpm', ['pack', '--pack-destination', dir], { cwd: root, stdio: 'pipe' });
			execFileSync('sh', ['-c', 'tar -xzf *.tgz'], { cwd: dir });
			const pkgDir = join(dir, 'package');
			const pkg = JSON.parse(readFileSync(join(pkgDir, 'package.json'), 'utf8'));
			expect(Object.keys(pkg.exports['./core'])).toEqual(['types', 'node']);
			const node = (script: string) =>
				execFileSync('node', ['--input-type=module', '-e', script], {
					cwd: pkgDir,
					encoding: 'utf8',
					stdio: 'pipe'
				});
			const out = node(`
				const core = await import('@hom3lab/tenant-kit-server/core');
				const { Code, ConnectError } = await import('@connectrpc/connect');
				console.log(JSON.stringify({
					keys: Object.keys(core).sort(),
					refusal: core.refusalOf(new ConnectError('too_many_attempts', Code.ResourceExhausted)),
					notRefusal: core.refusalOf(new Error('x')) ?? null,
					device: core.deviceLabel('Mozilla/5.0 (Windows NT 10.0; Win64; x64) Firefox/140.0')
				}));`);
			expect(JSON.parse(out)).toEqual({
				keys: [
					'BadRequestSchema',
					'PermTenantkitUsersManage',
					'PermTenantkitUsersRead',
					'QuotaFailureSchema',
					'RetryInfoSchema',
					'deviceLabel',
					'refusalOf'
				],
				refusal: { code: 8, name: 'too_many_attempts' },
				notRefusal: null,
				device: 'Firefox on Windows'
			});
			expect(() => node(`await import('@hom3lab/tenant-kit-server');`)).toThrow(
				/Cannot find package '\$app'/
			);
		} finally {
			rmSync(dir, { recursive: true, force: true });
		}
	}, 60_000);
});
