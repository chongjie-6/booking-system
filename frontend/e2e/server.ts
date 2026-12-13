import { execFileSync, spawn } from 'node:child_process'
import { generateKeyPairSync } from 'node:crypto'
import { openSync } from 'node:fs'
import { resolve } from 'node:path'
import pg from 'pg'
import { ADMIN_DB, API, DB, OUT, SITE, STRIPE } from './settings.ts'

// Starts the backend on an empty booking_e2e database, which it migrates. It runs outside backend/, so it never reads
// backend/.env: without RESEND_API_KEY no emails go out, and new accounts needn't verify theirs.
const admin = new pg.Client(ADMIN_DB)
await admin.connect()
await admin.query('DROP DATABASE IF EXISTS booking_e2e WITH (FORCE)')
await admin.query('CREATE DATABASE booking_e2e')
await admin.end()

const server = resolve(OUT, process.platform === 'win32' ? 'server.exe' : 'server')
execFileSync('go', ['build', '-o', server, './cmd'], { cwd: '../backend', stdio: 'inherit' })
const log = openSync(resolve(OUT, 'backend.log'), 'w')
spawn(server, {
  cwd: OUT,
  stdio: ['ignore', log, log],
  env: {
    REDIS_ADDRESS: 'localhost:6379',
    ...process.env,
    DATABASE_URL: DB,
    PORT: new URL(API).port,
    ALLOWED_ORIGINS: SITE,
    KAFKA_ADDRESS: 'localhost:1', // must be set, but nothing here needs it up
    JWT_PRIVATE_KEY: generateKeyPairSync('ec', { namedCurve: 'P-256' }).privateKey.export({ type: 'sec1', format: 'pem' }).toString(),
    STRIPE_API_URL: STRIPE,
    STRIPE_SECRET_KEY: 'sk_fake',
    STRIPE_PUBLISHABLE_KEY: 'pk_fake',
    TRUST_PROXY: 'true', // so each test can come from its own IP, with its own rate limits
  },
}).on('exit', (code) => {
  console.error('The backend stopped; see e2e/.out/backend.log')
  process.exit(code ?? 1)
})
