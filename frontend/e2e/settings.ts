import { mkdirSync } from 'node:fs'
import { resolve } from 'node:path'

export const SITE = 'http://localhost:5299'
export const API = 'http://localhost:8099'
export const STRIPE = 'http://localhost:8098' // the fake in stripe.ts

// Everything a run writes, ignored by git
export const OUT = resolve('e2e/.out')
mkdirSync(OUT, { recursive: true })

// The video the browser's fake camera plays
export const CAMERA = resolve(OUT, 'camera.y4m')

// The runs get a database of their own, next to the one DATABASE_URL names, as each run starts by deleting it.
export const ADMIN_DB = process.env.DATABASE_URL ?? 'postgres://booking:booking@localhost:5432/booking'
const db = new URL(ADMIN_DB)
db.pathname = '/booking_e2e'
export const DB = db.href
