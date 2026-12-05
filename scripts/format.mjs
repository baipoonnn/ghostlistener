// Runs Prettier on the files git knows about, so local-only files are left alone.
// Usage: node scripts/format.mjs --write | --check
import { execFileSync, spawnSync } from 'node:child_process';
import { createRequire } from 'node:module';

const files = execFileSync('git', ['ls-files', '-z', '--cached', '--others', '--exclude-standard'], {
	encoding: 'utf8'
})
	.split('\0')
	.filter(Boolean);
const prettier = createRequire(import.meta.url).resolve('prettier/bin/prettier.cjs');
const { status } = spawnSync(process.execPath, [prettier, '--ignore-unknown', ...process.argv.slice(2), ...files], {
	stdio: 'inherit'
});
process.exit(status ?? 1);
