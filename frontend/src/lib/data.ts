// Shapes returned by GET /movies and GET /events/{id}/seats
// format e.g. 'IMAX'; cinemaID and cinema are the site the room is in; timeZone is its clock, e.g. 'Australia/Perth'
export type Showing = {
  eventID: string
  startsAt: string
  format: string
  room: string
  cinemaID: string
  cinema: string
  timeZone: string
}

export type Movie = {
  movieID: string
  title: string
  genre: string
  runtimeMinutes: number
  rating: string
  synopsis: string
  featured: boolean
  posterPath: string // TMDB image path, '' when there's none
  backdropPath: string // likewise
  trailerKey: string // YouTube video key, '' when there's none
  showings: Showing[]
}

// Shape returned by GET /cinemas, by name. lat and lng are WGS84 degrees. opens and closes are today's hours on the
// cinema's clock ("HH:MM"), null when it's closed today; note says why the hours differ today, e.g. 'Christmas Day'.
export type Cinema = {
  cinemaID: string
  name: string
  address: string
  city: string
  state: string
  lat: number
  lng: number
  timeZone: string
  opens: string | null
  closes: string | null
  note: string
}
export type Place = Pick<Cinema, 'lat' | 'lng'>

// Kilometres between two places along the Earth's surface (haversine, on a sphere: within 0.5% of the real ellipsoid).
export function distanceKm(a: Place, b: Place): number {
  const rad = (deg: number) => (deg * Math.PI) / 180
  const h = Math.sin(rad(b.lat - a.lat) / 2) ** 2 +
    Math.cos(rad(a.lat)) * Math.cos(rad(b.lat)) * Math.sin(rad(b.lng - a.lng) / 2) ** 2
  return 2 * 6371 * Math.asin(Math.sqrt(h))
}

export const formatKm = (km: number) => (km < 1 ? 'Under 1 km' : `${Math.round(km).toLocaleString('en-AU')} km`)

export type Seat = {
  seatID: string
  row: string
  number: number // numbered from the left of the row, not counting gaps
  col: number // where it's drawn: the column on the seat map, counting gaps such as aisles
  type: 'standard' | 'wheelchair' | 'companion' | 'premium'
  priceCents: number // the showing's format price at its cinema plus the seat type's surcharge, before any ticket type's discount
  taken: boolean
}

// Shape returned by GET /ticket-types, smallest discount first. note says who can have one, e.g. 'under 15'; under18
// types aren't sold for 18+ films.
export type TicketType = { ticketTypeID: string; name: string; note: string; discountCents: number; under18: boolean }

// Whether a film is for adults only, however its rating is written, e.g. 'R18+' or 'R 18+'. Matches the backend.
export const adultsOnly = (rating: string) => /18\s*\+/.test(rating)

// A seat being booked, with who it's for
export type ChosenSeat = Seat & { ticket: TicketType }

// The ticket types a film can be sold with: the server refuses tickets for under-18s to an 18+ film.
export const typesFor = (rating: string, types: TicketType[]) => (adultsOnly(rating) ? types.filter((t) => !t.under18) : types)

// Each seat keeps its ticket type, at its price now, or gets the first if it's gone or can't be sold for this film.
export const retype = (seats: ChosenSeat[], types: TicketType[]) =>
  seats.map((s) => ({ ...s, ticket: types.find((t) => t.ticketTypeID === s.ticket.ticketTypeID) ?? types[0] ?? s.ticket }))

export type Showtime = {
  id: string
  movie: Movie
  start: Date
  format: string
  room: string
  cinemaID: string
  cinema: string
  timeZone: string
}

// totalCents is what Stripe charged, which can differ from the seats' prices if a price changed during checkout.
export type Booking = {
  ref: string
  name: string
  email: string
  showtime: Showtime
  seats: SeatPlace[]
  tickets: string // by type, e.g. '2 Adult, 1 Child'
  totalCents: number
}

// Shape returned by GET /bookings, latest showing first
export type UserBooking = {
  bookingID: string
  ref: string
  eventID: string
  title: string
  backdropPath: string // TMDB image path, '' when there's none
  startsAt: string
  cinema: string
  timeZone: string
  room: string
  totalCents: number // what the seats sold for
  tickets: string // by type, e.g. '2 Adult, 1 Child'
  seats: SeatPlace[]
}

// Shapes returned by GET /admin/movies and GET /admin/rooms. booked counts sold seats; a showing with any is locked.
export type AdminShowing = {
  eventID: string
  startsAt: string
  formatID: string
  format: string
  roomID: string
  room: string
  timeZone: string
  booked: number
}
export type AdminMovie = Pick<Movie, 'movieID' | 'title' | 'genre' | 'runtimeMinutes' | 'rating' | 'synopsis' | 'featured'> & {
  tmdbID: number | null
  showings: AdminShowing[]
}

// Shapes returned by GET /admin/cinemas, for setting up cinemas. Times are "HH:MM" on the cinema's clock; weekday 0 is
// Sunday; closes at or before opens means after midnight. An exception with no opens and closes is closed all day.
export type DayHours = { weekday: number; opens: string; closes: string }
export type HoursException = { day: string; opens: string | null; closes: string | null; note: string }
export type CinemaRoom = { roomID: string; name: string; capacity: number; formatIDs: string[] }
export type AdminCinema = Omit<Cinema, 'opens' | 'closes' | 'note'> & {
  country: string
  postalCode: string
  hours: DayHours[]
  exceptions: HoursException[]
  rooms: CinemaRoom[]
  // What it charges for a format in place of the format's usual price
  prices: { formatID: string; priceCents: number }[]
}
// GET /admin/rooms/{id}/seats. A sold seat can't be removed, only given another type.
export type RoomSeat = { row: string; number: number; col: number; type: Seat['type']; sold: boolean }
// GET /admin/staff
export type StaffMember = { userID: string; name: string; email: string }

// Shape returned by GET /admin/bookings?ref=, for checking a booking in at the door. room includes the cinema.
export type DoorBooking = {
  bookingID: string
  ref: string
  name: string
  title: string
  startsAt: string
  timeZone: string
  room: string
  seats: string[]
  tickets: string // by type, e.g. '2 Adult, 1 Child'
  checkedInAt: string | null
}
// A builtIn format, e.g. IMAX, can be repriced but not renamed or deleted.
export type Format = { formatID: string; name: string; basePriceCents: number; builtIn: boolean }
export type Surcharge = { seatType: Seat['type']; surchargeCents: number }

// What a ticket needs, so it can show a booking from the API as well as a showtime being booked
export type SeatPlace = Pick<Seat, 'row' | 'number'>
export type TicketShowtime = Pick<Showtime, 'start' | 'room' | 'cinema' | 'timeZone'> & { movie: Pick<Movie, 'title'> }

export const MAX_SEATS = 10

// The browser's today and the days after, as local midnights: the calendar days sessions are listed under. A week, as
// far ahead as GET /movies has sessions for films that are showing now.
export function upcomingDays(count = 7): Date[] {
  const today = new Date()
  today.setHours(0, 0, 0, 0)
  return Array.from({ length: count }, (_, i) => new Date(today.getFullYear(), today.getMonth(), today.getDate() + i))
}

const toShowtime = (movie: Movie, s: Showing): Showtime => ({
  id: s.eventID,
  movie,
  start: new Date(s.startsAt),
  format: s.format,
  room: s.room,
  cinemaID: s.cinemaID,
  cinema: s.cinema,
  timeZone: s.timeZone,
})

// The film's sessions on a calendar day, which for each session is its date on its cinema's clock.
export function showtimesFor(movie: Movie, day: Date): Showtime[] {
  const key = dayKey(day)
  return movie.showings.map((s) => toShowtime(movie, s)).filter((s) => dayKey(s.start, s.timeZone) === key)
}

// What the quick-book bar searches for, kept in the sessions page's URL. An empty list matches anything;
// cinemas and movies are IDs, days are dayKeys.
export type SessionSearch = { cinemas: string[]; movies: string[]; days: string[]; times: TimeOfDay[] }
export const TIMES = { morning: 'Before 12pm', afternoon: '12pm to 5pm', evening: 'After 5pm' }
export type TimeOfDay = keyof typeof TIMES
export const MAX_CINEMAS = 5

// The cinemas last chosen in the quick-book bar, so it starts on them next visit.
export const savedCinemas = () => localStorage.getItem('cinemas')?.split(',').filter(Boolean) ?? []

export function timeOfDay(d: Date, timeZone?: string): TimeOfDay {
  const hour = Number(wallTime(d, timeZone).slice(11, 13))
  return hour < 12 ? 'morning' : hour < 17 ? 'afternoon' : 'evening'
}
// A time's date as YYYY-MM-DD on a clock: a cinema's, or the browser's if timeZone is left out.
export const dayKey = (d: Date, timeZone?: string) => wallTime(d, timeZone).slice(0, 10)

// Every showing still to start that matches the search, in the movies' order then soonest first. Days and times of day
// are on each session's cinema's clock.
export function findSessions(movies: Movie[], q: SessionSearch, now: Date): Showtime[] {
  const any = <T>(list: T[], v: T) => !list.length || list.includes(v)
  return movies
    .flatMap((m) => m.showings.map((s) => toShowtime(m, s)))
    .filter((s) => s.start > now && any(q.cinemas, s.cinemaID) && any(q.movies, s.movie.movieID) &&
      any(q.days, dayKey(s.start, s.timeZone)) && any(q.times, timeOfDay(s.start, s.timeZone)))
}

export function toParams(q: SessionSearch) {
  return new URLSearchParams(Object.entries(q).filter(([, v]) => v.length).map(([k, v]) => [k, v.join(',')]))
}

// Reads a search back from a URL, which anyone can edit, so unknown times are dropped.
export function fromParams(p: URLSearchParams): SessionSearch {
  const list = (key: string) => p.get(key)?.split(',').filter(Boolean) ?? []
  return {
    cinemas: list('cinemas'),
    movies: list('movies'),
    days: list('days'),
    times: list('times').filter((t): t is TimeOfDay => Object.hasOwn(TIMES, t)),
  }
}

export function findShowtime(movies: Movie[], eventID: string): Showtime | undefined {
  for (const movie of movies) {
    const s = movie.showings.find((s) => s.eventID === eventID)
    if (s) return toShowtime(movie, s)
  }
}

export const posterURL = (path: string) => `https://image.tmdb.org/t/p/w342${path}`
export const backdropURL = (path: string) => `https://image.tmdb.org/t/p/w1280${path}`

// Films without a TMDB poster get a drawn one, in a stable colour from the film's ID.
export function hue(movieID: string): number {
  let h = 0
  for (const ch of movieID) h = (h * 31 + ch.charCodeAt(0)) % 360
  return h
}

export const slug = (title: string) => title.toLowerCase().replace(/[^a-z0-9]+/g, '-').replace(/^-|-$/g, '')

// The API sends the latest showing first; upcoming ones read better soonest first.
export function splitBookings(bookings: UserBooking[], now: number) {
  const upcoming = bookings.filter((b) => Date.parse(b.startsAt) > now).reverse()
  const past = bookings.filter((b) => Date.parse(b.startsAt) <= now)
  return { upcoming, past }
}

export const ticketShowtime = (b: UserBooking): TicketShowtime => ({
  movie: { title: b.title },
  start: new Date(b.startsAt),
  cinema: b.cinema,
  room: b.room,
  timeZone: b.timeZone,
})

// Matches the backend: bookings can be cancelled and refunded up to an hour before the showing.
export const canCancel = (b: Pick<UserBooking, 'startsAt'>, now: number) => Date.parse(b.startsAt) - now > 60 * 60 * 1000

export const seatLabel = (s: SeatPlace) => `${s.row}${s.number}`

// Matches the backend: a discount never takes a seat below the least Stripe charges.
export const ticketCents = (seat: Pick<Seat, 'priceCents'>, t: TicketType) => Math.max(50, seat.priceCents - t.discountCents)
type Priced = Pick<ChosenSeat, 'priceCents' | 'ticket'>
export const totalCents = (seats: Priced[]) => seats.reduce((t, s) => t + ticketCents(s, s.ticket), 0)
export const total = (seats: Priced[]) => money.format(totalCents(seats) / 100)

// Seats' tickets by type, smallest discount first like the API's, e.g. '2 Adult, 1 Child'.
export function ticketSummary(seats: Pick<ChosenSeat, 'ticket'>[]) {
  const counts = new Map<string, number>()
  for (const { ticket } of seats.toSorted((a, b) => a.ticket.discountCents - b.ticket.discountCents))
    counts.set(ticket.name, (counts.get(ticket.name) ?? 0) + 1)
  return [...counts].map(([name, n]) => `${n} ${name}`).join(', ')
}

export const money = new Intl.NumberFormat('en-AU', { style: 'currency', currency: 'AUD' })
export const formatRuntime = (minutes: number) => `${Math.floor(minutes / 60)}h ${minutes % 60}m`

// Session times show on their cinema's clock wherever the viewer is, so every formatter takes a time zone (left out, the
// browser's). Making a formatter is slow and the listings format thousands of times, so there's one per style and zone.
const styles = {
  time: { hour: 'numeric', minute: '2-digit' },
  day: { weekday: 'short', day: 'numeric', month: 'short' },
  wall: { year: 'numeric', month: '2-digit', day: '2-digit', hour: '2-digit', minute: '2-digit', hourCycle: 'h23' },
} satisfies Record<string, Intl.DateTimeFormatOptions>
const formatters = new Map<string, Intl.DateTimeFormat>()
function formatter(style: keyof typeof styles, timeZone?: string) {
  const key = `${style} ${timeZone}`
  let f = formatters.get(key)
  if (!f) formatters.set(key, (f = new Intl.DateTimeFormat('en-AU', { ...styles[style], timeZone })))
  return f
}

export const formatTime = (d: Date, timeZone?: string) => formatter('time', timeZone).format(d)
export const formatDay = (d: Date, timeZone?: string) => formatter('day', timeZone).format(d)

// ponytail: never evicted; it holds one string per session start and zone, a few thousand at most per page load.
const walls = new Map<string, string>()

// A time's date and time on a clock, as a datetime-local input's value, e.g. 2026-11-24T19:30.
export function wallTime(d: Date, timeZone?: string) {
  const key = `${timeZone} ${d.getTime()}`
  let wall = walls.get(key)
  if (wall === undefined) {
    const p = Object.fromEntries(formatter('wall', timeZone).formatToParts(d).map((x) => [x.type, x.value]))
    walls.set(key, (wall = `${p.year}-${p.month}-${p.day}T${p.hour}:${p.minute}`))
  }
  return wall
}

// The instant a wall-clock time (a datetime-local value) names on a zone's clock. Guesses the zone's offset, then
// corrects it once, which is exact except in the hour that daylight saving skips.
export function fromWallTime(local: string, timeZone: string) {
  const asUTC = Date.parse(`${local}Z`)
  const offset = (t: number) => Date.parse(`${wallTime(new Date(t), timeZone)}Z`) - t
  return new Date(asUTC - offset(asUTC - offset(asUTC)))
}

// An "HH:MM" time of day as people read it, e.g. "9:30 am".
export const formatClock = (hhmm: string) => formatTime(new Date(`2000-01-01T${hhmm}`))

// A cinema's hours today, e.g. "Open today 9:30 am to 1:00 am", or "Closed today · Christmas Day".
export function hoursToday(c: Pick<Cinema, 'opens' | 'closes' | 'note'>) {
  const note = c.note ? ` · ${c.note}` : ''
  return c.opens && c.closes ? `Open today ${formatClock(c.opens)} to ${formatClock(c.closes)}${note}` : `Closed today${note}`
}
