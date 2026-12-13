import { randomInt } from 'node:crypto'
import { writeFileSync } from 'node:fs'
import { expect, test as base, type BrowserContext, type Page } from '@playwright/test'
import pg from 'pg'
import { CAMERA, DB } from './settings.ts'
import { FakeStripe } from './stripe.ts'

const db = new pg.Pool({ connectionString: DB })
const stripe = new FakeStripe()
let eventID: string

// person opens the site as someone new, in their own browser and from their own IP.
const test = base.extend<{ person: () => Promise<Page> }>({
  person: async ({ browser }, provide) => {
    const contexts: BrowserContext[] = []
    await provide(async () => {
      const ip = [10, randomInt(256), randomInt(256), randomInt(256)].join('.')
      const context = await browser.newContext({ extraHTTPHeaders: { 'X-Real-IP': ip } })
      contexts.push(context)
      await context.route(/fonts\.(googleapis|gstatic)\.com/, (route) => route.abort())
      await stripe.fakeCardForm(context)
      return context.newPage()
    })
    for (const context of contexts) await context.close()
  },
})

// A film on in 3 hours, on one row of 8 seats at $16.50. Playwright runs this again after a failure, so it clears up first.
test.beforeAll(async () => {
  await stripe.start()
  await db.query(`TRUNCATE movies, cinemas, users CASCADE`)
  await db.query(`DELETE FROM event_formats WHERE name = 'Test format'`)
  const { rows } = await db.query(`
    WITH cinema AS (
      INSERT INTO cinemas (name, address, city, state, country, postal_code, lat, lng, time_zone)
      VALUES ('Test Cinema', '1 Test St', 'Melbourne', 'VIC', 'AU', '3000', -37.81, 144.96, 'Australia/Melbourne') RETURNING cinema_id
    ), room AS (
      INSERT INTO rooms (cinema_id, name, capacity) SELECT cinema_id, 'Screen 1', 8 FROM cinema RETURNING room_id
    ), format AS (
      INSERT INTO event_formats (name, base_price_cents) VALUES ('Test format', 1650) RETURNING format_id
    ), movie AS (
      INSERT INTO movies (title, genre, runtime_minutes, rating) VALUES ('The Test Film', 'Drama', 90, 'PG') RETURNING movie_id
    ), seats AS (
      INSERT INTO seats (room_id, row_label, seat_number, col) SELECT room_id, 'A', n, n FROM room, generate_series(1, 8) n
    )
    INSERT INTO events (movie_id, room_id, format_id, starts_at)
    SELECT movie_id, room_id, format_id, now() + interval '3 hours' FROM movie, room, format RETURNING event_id`)
  eventID = rows[0].event_id
})

test.afterAll(async () => {
  stripe.stop()
  await db.end()
})

const PASSWORD = 'correct-horse-9'

// Signs up and then in, with whichever form the page shows.
async function signUp(page: Page, firstName: string, email: string) {
  const main = page.getByRole('main')
  await main.getByRole('button', { name: 'Create an account' }).click()
  await main.getByLabel('First name').fill(firstName)
  await main.getByLabel('Last name').fill('Tester')
  await main.getByLabel('Email').fill(email)
  await main.getByLabel('Password', { exact: true }).fill(PASSWORD)
  await main.getByRole('button', { name: 'Create account' }).click()
  await signIn(page)
}

async function signIn(page: Page, email?: string) {
  const main = page.getByRole('main')
  await expect(main.getByRole('heading', { name: 'Sign in' })).toBeVisible()
  if (email) await main.getByLabel('Email').fill(email)
  await main.getByLabel('Password', { exact: true }).fill(PASSWORD)
  await main.getByRole('button', { name: 'Sign in' }).click()
}

const seat = (page: Page, n: number) => page.getByRole('button', { name: new RegExp(`^Row A, seat ${n}\\b`) })

// Plays the ticket's QR code, as the customer's screen shows it, to the browser's camera.
async function holdUpTicket(page: Page) {
  const luma = await page.locator('img.qr').evaluate(async (img: HTMLImageElement) => {
    await img.decode()
    const canvas = new OffscreenCanvas(640, 480)
    const c = canvas.getContext('2d')!
    c.fillStyle = '#888'
    c.fillRect(0, 0, 640, 480)
    c.drawImage(img, 200, 120, 240, 240)
    const { data } = c.getImageData(0, 0, 640, 480)
    return Array.from({ length: 640 * 480 }, (_, i) => data[i * 4])
  })
  const grey = Buffer.alloc((640 * 480) / 2, 128)
  writeFileSync(CAMERA, Buffer.concat([Buffer.from('YUV4MPEG2 W640 H480 F10:1 Ip A1:1 C420jpeg\nFRAME\n'), Buffer.from(luma), grey]))
}

test('books seats for an adult and a child, and lets them in once', async ({ person }) => {
  const ada = await person()
  await ada.goto('/sessions')
  await ada.getByRole('link', { name: /^The Test Film at Test Cinema/ }).click()
  await seat(ada, 4).click()
  await seat(ada, 5).click()
  await ada.getByRole('button', { name: 'Continue', exact: true }).click()
  await ada.getByRole('button', { name: 'One more Adult' }).click()
  await ada.getByRole('button', { name: 'One more Child' }).click()
  await ada.getByRole('button', { name: 'Continue to checkout' }).click()

  await signUp(ada, 'Ada', 'ada@e2e.test')
  await expect(ada.getByText(/Seats held for/)).toBeVisible()

  // While Ada pays, nobody else can have those seats.
  const bob = await person()
  await bob.goto(`/sessions/${eventID}`)
  await expect(seat(bob, 4)).toBeDisabled()
  await expect(seat(bob, 5)).toBeDisabled()
  await expect(seat(bob, 6)).toBeEnabled()

  await ada.getByRole('button', { name: 'Pay $28.00' }).click()
  await expect(ada.getByRole('heading', { name: 'Booking confirmed' })).toBeVisible()
  const ticket = ada.getByRole('article', { name: 'Ticket' })
  await expect(ticket).toContainText('A4, A5')
  await expect(ticket).toContainText('1 Adult, 1 Child')
  await expect(ticket).toContainText('$28.00')
  const ref = await ticket.locator('.ref').innerText()
  await holdUpTicket(ada)

  // Sam joins at home, is made staff, and signs in on the door's phone.
  const sam = await person()
  await sam.goto('/account')
  await signUp(sam, 'Sam', 'sam@e2e.test')
  await expect(sam.getByRole('button', { name: 'Sign out' })).toBeVisible()
  await db.query(`UPDATE users SET user_role = 'admin' WHERE email = 'sam@e2e.test'`)
  const staff = await person()
  await staff.goto('/admin')
  await signIn(staff, 'sam@e2e.test')
  await staff.getByRole('link', { name: 'Test Cinema' }).click()

  await staff.getByRole('button', { name: 'Scan tickets' }).click()
  await expect(staff.getByText(/Ada Tester · The Test Film .* Seats A4, A5 · 1 Adult, 1 Child/)).toBeVisible()
  await staff.getByRole('button', { name: 'Check in 2 people' }).click()
  await expect(staff.getByText('Checked in.')).toBeVisible()

  await staff.getByRole('button', { name: 'Stop scanning' }).click()
  await staff.getByLabel('Booking reference').fill(ref)
  await staff.getByRole('button', { name: 'Find booking' }).click()
  await expect(staff.getByRole('alert')).toContainText('Already checked in')
})

test('refunds a cancelled booking and frees its seat', async ({ person }) => {
  const cat = await person()
  await cat.goto(`/sessions/${eventID}`)
  await seat(cat, 1).click()
  await cat.getByRole('button', { name: 'Continue', exact: true }).click()
  await cat.getByRole('button', { name: 'One more Adult' }).click()
  await cat.getByRole('button', { name: 'Continue to checkout' }).click()
  await signUp(cat, 'Cat', 'cat@e2e.test')
  await cat.getByRole('button', { name: 'Pay $16.50' }).click()
  await expect(cat.getByRole('heading', { name: 'Booking confirmed' })).toBeVisible()

  await cat.getByRole('link', { name: 'See all your bookings' }).click()
  cat.on('dialog', (dialog) => dialog.accept())
  await cat.getByRole('button', { name: /^Cancel booking/ }).click()
  await expect(cat.getByText('No upcoming bookings.')).toBeVisible()
  const { rows } = await db.query(`SELECT user_id FROM users WHERE email = 'cat@e2e.test'`)
  const payment = [...stripe.intents.values()].find((i) => i.metadata.user_id === rows[0].user_id && i.status === 'succeeded')
  expect(payment?.latest_charge?.amount_refunded).toBe(1650)

  const dan = await person()
  await dan.goto(`/sessions/${eventID}`)
  await expect(seat(dan, 1)).toBeEnabled()
})
