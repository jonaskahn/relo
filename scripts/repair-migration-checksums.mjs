#!/usr/bin/env node
// Rewrite stale checksums in a state database's schema_migrations table so a
// restored migration file set opens again. This is for the one known case where
// the recorded checksums came from a build whose only change to migration files
// was stripping comments (41d73a8f), later restored in bef2d5db. The SQL is
// unchanged, so no schema or data changes are involved. Do not use it to paper
// over a real migration edit: an applied migration with no file in this build is
// refused, not guessed at.
//
// Relo must be stopped before running this.

import { createHash } from 'node:crypto';
import { existsSync, readFileSync, readdirSync } from 'node:fs';
import { homedir } from 'node:os';
import { join, resolve } from 'node:path';
import { DatabaseSync } from 'node:sqlite';

const usage = `Usage: node scripts/repair-migration-checksums.mjs [options]

Rewrites recorded migration checksums to match the migration files in this
checkout. Prints a plan first; apply only with --yes.

Options:
  --db <path>          state database (default: $RELO_HOME/state.sqlite or ~/.relo/state.sqlite)
  --migrations <dir>   migration files (default: this checkout's embedded migrations)
  --dry-run            show what would change, write nothing
  --yes                apply the changes (required to write)
  --no-backup          skip the timestamped VACUUM INTO backup
  -h, --help           show this help

Examples:
  node scripts/repair-migration-checksums.mjs --dry-run
  node scripts/repair-migration-checksums.mjs --yes
`;

function die(message) {
  console.error(`error: ${message}`);
  process.exit(1);
}

const args = process.argv.slice(2);
const options = { db: null, migrations: null, dryRun: false, yes: false, backup: true };
for (let i = 0; i < args.length; i++) {
  const arg = args[i];
  if (arg === '-h' || arg === '--help') {
    console.log(usage);
    process.exit(0);
  }
  if (arg === '--dry-run') {
    options.dryRun = true;
    continue;
  }
  if (arg === '--yes') {
    options.yes = true;
    continue;
  }
  if (arg === '--no-backup') {
    options.backup = false;
    continue;
  }
  if (arg === '--db' || arg === '--migrations') {
    const value = args[++i];
    if (!value) die(`${arg} needs a path`);
    options[arg === '--db' ? 'db' : 'migrations'] = value;
    continue;
  }
  die(`unknown argument: ${arg}\n${usage}`);
}

const dbPath = options.db ?? join(process.env.RELO_HOME || join(homedir(), '.relo'), 'state.sqlite');
const migrationsDir = options.migrations ??
  resolve(import.meta.dirname, '..', 'daemon', 'internal', 'adapters', 'sqlite', 'migrations');

if (!existsSync(dbPath)) die(`state database not found: ${dbPath}`);
if (!existsSync(migrationsDir)) die(`migrations directory not found: ${migrationsDir}`);

// Matches sqlite.loadMigration: sha256 of the raw file bytes.
const migrations = readdirSync(migrationsDir)
  .filter((name) => name.endsWith('.sql'))
  .map((name) => {
    const match = /^(\d{4})_/.exec(name);
    if (!match) die(`migration file has no version prefix: ${name}`);
    const body = readFileSync(join(migrationsDir, name));
    return {
      version: Number(match[1]),
      name,
      checksum: createHash('sha256').update(body).digest('hex'),
    };
  })
  .sort((a, b) => a.version - b.version);
if (!migrations.length) die(`no .sql migrations in ${migrationsDir}`);

const known = new Map(migrations.map((m) => [m.version, m]));
const db = new DatabaseSync(dbPath);
let applied;
try {
  applied = db.prepare('SELECT version, checksum FROM schema_migrations').all();
} catch (error) {
  db.close();
  die(`cannot read schema_migrations: ${error.message}`);
}

const recorded = new Map(applied.map((row) => [Number(row.version), row.checksum]));
for (const version of recorded.keys()) {
  if (!known.has(version)) {
    db.close();
    die(`applied migration ${version} has no file in this build; this needs a different repair, not a checksum rewrite`);
  }
}

const stale = migrations.filter((m) => recorded.has(m.version) && recorded.get(m.version) !== m.checksum);
const short = (sum) => String(sum).slice(0, 12);

console.log(`Database:   ${dbPath}`);
console.log(`Migrations: ${migrationsDir}`);
console.log(`Applied ${recorded.size}, embedded ${migrations.length}, stale ${stale.length}`);
if (!stale.length) {
  console.log('All applied checksums already match. Nothing to do.');
  db.close();
  process.exit(0);
}
for (const m of stale) {
  console.log(`  ${String(m.version).padStart(4)}  ${m.name}  ${short(recorded.get(m.version))} -> ${short(m.checksum)}`);
}

if (options.dryRun) {
  console.log('Dry run: no changes written.');
  db.close();
  process.exit(0);
}
if (!options.yes) {
  db.close();
  die('refusing to write without --yes (stop Relo first, then re-run with --yes)');
}

if (options.backup) {
  const stamp = new Date().toISOString().replace(/[-:.]/g, '').replace('T', '-').replace('Z', '');
  const backup = `${dbPath}.checksum-repair-${stamp}.bak`;
  db.exec(`VACUUM INTO '${backup.replace(/'/g, "''")}'`);
  console.log(`Backup:     ${backup}`);
}

const update = db.prepare('UPDATE schema_migrations SET checksum = ? WHERE version = ?');
db.exec('BEGIN IMMEDIATE');
try {
  for (const m of stale) update.run(m.checksum, m.version);
  db.exec('COMMIT');
} catch (error) {
  db.exec('ROLLBACK');
  db.close();
  die(`failed to rewrite checksums: ${error.message}`);
}

const after = new Map(db.prepare('SELECT version, checksum FROM schema_migrations').all()
  .map((row) => [Number(row.version), row.checksum]));
const remaining = stale.filter((m) => after.get(m.version) !== m.checksum);
db.close();
if (remaining.length) die(`${remaining.length} checksum(s) still differ after the repair`);

console.log(`Rewrote ${stale.length} checksum(s). You can start Relo again.`);
