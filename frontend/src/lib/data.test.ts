import { describe, expect, it } from "vitest";
import {
  adultsOnly,
  canCancel,
  dayKey,
  distanceKm,
  formatKm,
  formatTime,
  findSessions,
  findShowtime,
  fromParams,
  fromWallTime,
  hoursToday,
  seatLabel,
  showtimesFor,
  slug,
  splitBookings,
  ticketSummary,
  toParams,
  total,
  wallTime,
  type Movie,
  type UserBooking,
} from "./data";

const movie = (showings: Movie["showings"]): Movie => ({
  movieID: "m1",
  title: "Film",
  genre: "Drama",
  runtimeMinutes: 90,
  rating: "M",
  synopsis: "",
  featured: false,
  posterPath: "",
  backdropPath: "",
  trailerKey: "",
  showings,
});

const booking = (ref: string, startsAt: string): UserBooking => ({
  bookingID: ref,
  ref,
  eventID: "e",
  title: "Film",
  backdropPath: "",
  startsAt,
  cinema: "Mildura",
  timeZone: "Australia/Melbourne",
  room: "Screen 1",
  totalCents: 1500,
  tickets: "1 Adult",
  seats: [{ row: "C", number: 4 }],
});

describe("data", () => {
  it("makes URL slugs from titles", () => {
    expect(slug("Spider-Man: Into the Spider-Verse")).toBe("spider-man-into-the-spider-verse");
    expect(slug("  WALL·E!  ")).toBe("wall-e");
  });

  it("splits bookings into upcoming (soonest first) and past (latest first)", () => {
    const now = Date.parse("2026-06-01T12:00:00Z");
    const fromApi = [
      booking("LATER", "2026-06-03T10:00:00Z"),
      booking("SOON", "2026-06-02T10:00:00Z"),
      booking("RECENT", "2026-05-31T10:00:00Z"),
      booking("OLD", "2026-05-01T10:00:00Z"),
    ];
    const { upcoming, past } = splitBookings(fromApi, now);
    expect(upcoming.map((b) => b.ref)).toEqual(["SOON", "LATER"]);
    expect(past.map((b) => b.ref)).toEqual(["RECENT", "OLD"]);
    expect(fromApi[0].ref).toBe("LATER"); // the API's list isn't reordered in place
  });

  it("finds sessions by cinema, film, and day and time of day on the cinema's clock", () => {
    // Perth is UTC+8 all year, so these are 8:00, 10:00 and 19:00 on 1 June, and 13:00 on 2 June, there.
    const at = (eventID: string, startsAt: string, cinemaID: string) =>
      ({ eventID, startsAt, format: "Standard", room: "Screen 1", cinemaID, cinema: cinemaID, timeZone: "Australia/Perth" });
    const films = [
      movie([at("past", "2026-06-01T00:00:00Z", "c1"), at("am", "2026-06-01T02:00:00Z", "c1"), at("pm", "2026-06-01T11:00:00Z", "c2")]),
      { ...movie([at("next", "2026-06-02T05:00:00Z", "c1")]), movieID: "m2" },
    ];
    const now = new Date("2026-06-01T01:00:00Z");
    const ids = (q: Partial<Parameters<typeof findSessions>[1]>) =>
      findSessions(films, { cinemas: [], movies: [], days: [], times: [], ...q }, now).map((s) => s.id);
    expect(ids({})).toEqual(["am", "pm", "next"]);
    expect(ids({ cinemas: ["c1"] })).toEqual(["am", "next"]);
    expect(ids({ movies: ["m2"] })).toEqual(["next"]);
    expect(ids({ days: ["2026-06-01"], times: ["evening"] })).toEqual(["pm"]);
    expect(ids({ cinemas: ["c2"], times: ["morning"] })).toEqual([]);
  });

  it("measures distance between places", () => {
    const melbourne = { lat: -37.8102, lng: 144.9628 };
    const mildura = { lat: -34.1855, lng: 142.161 };
    expect(distanceKm(melbourne, melbourne)).toBe(0);
    expect(distanceKm(melbourne, mildura)).toBeCloseTo(475.3, 0); // as the crow flies; about 540 km by road
    expect(distanceKm({ lat: 0, lng: 179.5 }, { lat: 0, lng: -179.5 })).toBeCloseTo(111.2, 0); // across the date line
    expect(formatKm(0.4)).toBe("Under 1 km");
    expect(formatKm(1234.4)).toBe("1,234 km");
  });

  it("keeps a session search in the URL", () => {
    const q = { cinemas: ["a", "b"], movies: [], days: ["2026-06-01"], times: ["evening" as const] };
    expect(toParams(q).toString()).toBe("cinemas=a%2Cb&days=2026-06-01&times=evening");
    expect(fromParams(toParams(q))).toEqual(q);
    expect(fromParams(new URLSearchParams("times=evening,toString,lunch")).times).toEqual(["evening"]);
  });

  it("finds showtimes by event and by day", () => {
    // 21:30 on 1 June in Perth, though already 2 June on Sydney's and UTC+10's clocks; and 10:00 on 2 June in Perth.
    const at = (eventID: string, startsAt: string, room: string) =>
      ({ eventID, startsAt, format: "IMAX", room, cinemaID: "c1", cinema: "Perth", timeZone: "Australia/Perth" });
    const m = movie([at("a", "2026-06-01T13:30:00Z", "Screen 1"), at("b", "2026-06-02T02:00:00Z", "Screen 2")]);
    expect(findShowtime([m], "b")?.room).toBe("Screen 2");
    expect(findShowtime([m], "missing")).toBeUndefined();
    expect(showtimesFor(m, new Date(2026, 5, 1)).map((s) => s.id)).toEqual(["a"]);
  });

  it("allows cancelling until an hour before the showing", () => {
    const now = Date.parse("2026-06-01T12:00:00Z");
    expect(canCancel({ startsAt: "2026-06-01T13:00:01Z" }, now)).toBe(true);
    expect(canCancel({ startsAt: "2026-06-01T13:00:00Z" }, now)).toBe(false);
    expect(canCancel({ startsAt: "2026-05-31T13:00:00Z" }, now)).toBe(false);
  });

  it("reads and writes times on a cinema's clock", () => {
    const t = new Date("2026-12-05T11:30:00Z");
    expect(wallTime(t, "Australia/Perth")).toBe("2026-12-05T19:30");
    expect(wallTime(t, "Australia/Sydney")).toBe("2026-12-05T22:30"); // daylight saving: UTC+11
    expect(formatTime(t, "Australia/Perth")).toMatch(/^7:30\spm$/i);
    expect(fromWallTime("2026-12-05T19:30", "Australia/Perth").toISOString()).toBe(t.toISOString());
    expect(fromWallTime("2026-12-05T22:30", "Australia/Sydney").toISOString()).toBe(t.toISOString());
    expect(fromWallTime("2026-07-05T19:30", "Australia/Sydney").toISOString()).toBe("2026-07-05T09:30:00.000Z"); // UTC+10
    // 2:30 comes twice as daylight saving ends; either is a fair reading, and it gives the second.
    expect(fromWallTime("2026-04-05T02:30", "Australia/Sydney").toISOString()).toBe("2026-04-04T16:30:00.000Z");
    expect(dayKey(new Date("2026-12-05T14:30:00Z"), "Australia/Sydney")).toBe("2026-12-06"); // after midnight in Sydney
    expect(dayKey(new Date("2026-12-05T14:30:00Z"), "Australia/Perth")).toBe("2026-12-05"); // but not yet in Perth
    const local = new Date(2026, 10, 24, 19, 30);
    expect(fromWallTime(wallTime(local), Intl.DateTimeFormat().resolvedOptions().timeZone).getTime()).toBe(local.getTime());
  });

  it("describes a cinema's hours today", () => {
    expect(hoursToday({ opens: "09:30", closes: "01:00", note: "" })).toMatch(/^Open today 9:30\sam to 1:00\sam$/);
    expect(hoursToday({ opens: null, closes: null, note: "Christmas Day" })).toBe("Closed today · Christmas Day");
  });

  it("tells 18+ films however their rating is written", () => {
    for (const r of ["R18+", "R 18+", "r18+", "X 18+"]) expect(adultsOnly(r)).toBe(true);
    for (const r of ["MA15+", "M", "PG", ""]) expect(adultsOnly(r)).toBe(false);
  });

  it("formats seats, tickets and totals", () => {
    const adult = { ticketTypeID: "a", name: "Adult", note: "", discountCents: 0, under18: false };
    const child = { ticketTypeID: "c", name: "Child", note: "under 15", discountCents: 500, under18: true };
    const free = { ticketTypeID: "f", name: "Carer", note: "", discountCents: 100000, under18: false };
    expect(seatLabel({ row: "C", number: 4 })).toBe("C4");
    expect(total([{ priceCents: 1550, ticket: child }, { priceCents: 1550, ticket: adult }, { priceCents: 1850, ticket: adult }])).toBe("$44.50");
    expect(total([{ priceCents: 1550, ticket: free }])).toBe("$0.50"); // the least Stripe takes, as on the backend
    expect(ticketSummary([{ ticket: child }, { ticket: adult }, { ticket: adult }])).toBe("2 Adult, 1 Child");
  });
});
