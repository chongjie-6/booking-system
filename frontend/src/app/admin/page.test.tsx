// @vitest-environment jsdom
import { afterEach, expect, it, vi } from "vitest";
import { cleanup, fireEvent, render, screen, within } from "@testing-library/react";
import { QueryClient, QueryClientProvider } from "@tanstack/react-query";
import { MemoryRouter, Route, Routes } from "react-router";
import Admin from "./page";

// Stands in for a phone's camera, which jsdom doesn't have: each frame reads camera.code.
const camera = vi.hoisted(() => ({ code: undefined as string | undefined, frames: 0, stop: vi.fn(), open: vi.fn() }));
vi.mock("qr/dom.js", () => ({
  QRCanvas: class {},
  rearCamera: camera.open.mockImplementation(async () => ({
    stop: camera.stop,
    readFrame: async () => {
      camera.frames++;
      return camera.code;
    },
  })),
  frameLoop: (cb: () => void) => {
    const timer = setInterval(cb, 2);
    return () => clearInterval(timer);
  },
}));

// jsdom has no dialog methods.
HTMLDialogElement.prototype.showModal = function () {
  this.open = true;
};
HTMLDialogElement.prototype.close = function () {
  this.open = false;
  this.dispatchEvent(new Event("close"));
};

afterEach(() => {
  cleanup();
  vi.unstubAllGlobals();
});

const staffOnly = "This page is for cinema staff.";

// Opens the page at Mildura's admin unless told otherwise.
const open = (path = "/admin/k") =>
  render(
    <QueryClientProvider client={new QueryClient({ defaultOptions: { queries: { retry: false } } })}>
      <MemoryRouter initialEntries={[path]}>
        <Routes>
          <Route path="/admin/:cinemaID?/:area?" element={<Admin />} />
        </Routes>
      </MemoryRouter>
    </QueryClientProvider>,
  );

it("shows only the loading message while the user loads", () => {
  vi.stubGlobal("fetch", vi.fn(() => new Promise(() => {})));
  open();
  expect(screen.getByRole("status").textContent).toBe("Loading…");
  expect(screen.queryByText(staffOnly)).toBeNull();
});

it("offers sign-in, not an error, to someone signed out", async () => {
  vi.stubGlobal("fetch", vi.fn(async () => Response.json({}, { status: 401 })));
  open();
  expect(await screen.findByRole("heading", { name: "Sign in" })).toBeTruthy();
  expect(screen.queryByRole("button", { name: "Try again" })).toBeNull();
  expect(screen.queryByText(staffOnly)).toBeNull();
});

it("offers to try again when the server is down, then shows the page once it's back", async () => {
  const user = { userID: "u", userRole: "user", firstName: "Ada", lastName: "L", email: "ada@example.com" };
  const fetch = vi.fn().mockRejectedValueOnce(new TypeError("Failed to fetch"));
  fetch.mockImplementation(async () => Response.json({ data: user }));
  vi.stubGlobal("fetch", fetch);
  open();

  const again = await screen.findByRole("button", { name: "Try again" });
  expect(screen.queryByText(staffOnly)).toBeNull();
  fireEvent.click(again);
  expect(await screen.findByText(staffOnly)).toBeTruthy();
  expect(screen.queryByRole("button", { name: "Try again" })).toBeNull();
});

const cinema = (cinemaID: string, name: string, roomID: string, room: string) => ({
  cinemaID,
  name,
  state: "VIC",
  timeZone: "Australia/Melbourne",
  hours: [],
  exceptions: [],
  rooms: [{ roomID, name: room, capacity: 100, formatIDs: ["f"] }],
  prices: [{ formatID: "i", priceCents: 2500 }],
});

// Signed in as staff, with two cinemas (screens showing Standard only, IMAX at their own $25), two formats, nothing on
// and two ticket types. Returns the fetch, to check what was sent.
const asStaff = (found: unknown[] = [], movies: unknown[] = [], at?: string) => {
  const fetch = vi.fn(async (path: string, init?: RequestInit) => {
    if (path === "/user") return Response.json({ data: { userID: "u", userRole: "admin", firstName: "Ada", lastName: "L", email: "ada@example.com" } });
    if (init?.method && init.method !== "GET") return Response.json({ data: null });
    if (path === "/admin/movies") return Response.json({ data: movies });
    if (path === "/admin/formats")
      return Response.json({
        data: [
          { formatID: "f", name: "Standard", basePriceCents: 1650, builtIn: true },
          { formatID: "i", name: "IMAX", basePriceCents: 2250, builtIn: true },
        ],
      });
    if (path === "/admin/cinemas")
      return Response.json({ data: [cinema("k", "Mildura", "r1", "Screen 1"), cinema("b", "Bendigo", "r2", "Screen 2")] });
    if (path === "/ticket-types")
      return Response.json({
        data: [
          { ticketTypeID: "a", name: "Adult", note: "", discountCents: 0, under18: false },
          { ticketTypeID: "c", name: "Child", note: "under 15", discountCents: 500, under18: true },
        ],
      });
    return Response.json({ data: path.startsWith("/admin/bookings") ? found : [] });
  });
  vi.stubGlobal("fetch", fetch);
  open(at);
  return fetch;
};

it("asks for a cinema first, then shows only its showings and screens", async () => {
  const showing = (eventID: string, roomID: string, room: string) => ({
    eventID,
    startsAt: "2026-06-01T09:00:00Z",
    formatID: "f",
    format: "Standard",
    roomID,
    room,
    timeZone: "Australia/Melbourne",
    booked: 0,
  });
  const film = {
    movieID: "m",
    title: "Toy Story",
    rating: "G",
    featured: false,
    showings: [showing("e1", "r1", "Mildura · Screen 1"), showing("e2", "r2", "Bendigo · Screen 2")],
  };
  asStaff([], [film], "/admin");
  expect(await screen.findByRole("heading", { name: "Choose a cinema" })).toBeTruthy();
  // Neither cinema has opening hours yet, so neither can have showings.
  expect(screen.getAllByText("No opening hours yet")).toHaveLength(2);
  expect(screen.queryByRole("button", { name: "Add cinema" })).toBeNull();
  fireEvent.click(screen.getByRole("button", { name: "Add a cinema" }));
  expect(within(screen.getByRole("dialog")).getByRole("button", { name: "Add cinema" })).toBeTruthy();
  fireEvent.click(screen.getByRole("button", { name: "Close" }));
  expect(screen.queryByRole("dialog")).toBeNull();
  expect(screen.queryByRole("heading", { name: "Check in" })).toBeNull();

  // A cinema opens on checking in, for the door.
  fireEvent.click(screen.getByRole("link", { name: "Mildura" }));
  expect(await screen.findByRole("heading", { level: 1, name: "Mildura" })).toBeTruthy();
  expect(screen.getByRole("heading", { name: "Check in" })).toBeTruthy();
  expect(screen.getByRole("link", { name: "Check in" }).getAttribute("aria-current")).toBe("page");

  fireEvent.click(screen.getByRole("link", { name: "Films and showings" }));
  const films = within((await screen.findByRole("heading", { name: "Films" })).closest("section")!);
  fireEvent.click(films.getByText("1 upcoming showing here").closest("summary")!);
  expect(await films.findByText(/Screen 1 · Standard/)).toBeTruthy();
  expect(films.queryByText(/Screen 2/)).toBeNull();
  const screens = films.getByRole("combobox", { name: "Screen" });
  expect(within(screens).getAllByRole("option").map((o) => o.textContent)).toEqual(["Choose a screen", "Screen 1 (100 seats)"]);
  const formats = () => within(films.getByRole("combobox", { name: "Format" })).getAllByRole("option").map((o) => o.textContent);
  expect(formats()).toEqual(["Choose a screen first"]);
  fireEvent.change(screens, { target: { value: "r1" } });
  expect(formats()).toEqual(["Choose a format", "Standard ($16.50 a seat)"]);

  fireEvent.click(screen.getByRole("link", { name: "All cinemas" }));
  expect(await screen.findByRole("heading", { name: "Choose a cinema" })).toBeTruthy();
});

const toyStory = {
  bookingID: "b",
  ref: "AB12CD34",
  name: "Grace H",
  title: "Toy Story",
  startsAt: "2026-06-01T09:00:00Z",
  timeZone: "Australia/Melbourne",
  room: "Mildura · Screen 2",
  seats: ["C4", "C5"],
  tickets: "1 Adult, 1 Child",
  checkedInAt: null as string | null,
};

it("checks a booking in by its reference, and warns when it's used again", async () => {
  const booking = { ...toyStory };
  const fetch = asStaff([booking]);
  fireEvent.change(await screen.findByRole("textbox", { name: "Booking reference" }), { target: { value: "ab12cd34" } });
  fireEvent.click(screen.getByRole("button", { name: "Find booking" }));
  expect(await screen.findByText(/Seats C4, C5 · 1 Adult, 1 Child/)).toBeTruthy();

  // It says so once the check-in itself works, as looking the booking up again could fail on a door's patchy wifi.
  fireEvent.click(screen.getByRole("button", { name: "Check in 2 people" }));
  expect(await screen.findByText("Checked in.")).toBeTruthy();
  expect(screen.queryByRole("button", { name: "Check in 2 people" })).toBeNull();
  expect(fetch).toHaveBeenCalledWith("/admin/bookings/b/check-in", expect.objectContaining({ method: "POST" }));

  booking.checkedInAt = "2026-06-01T08:50:00Z";
  fireEvent.click(screen.getByRole("button", { name: "Find booking" }));
  expect((await screen.findByRole("alert")).textContent).toMatch(/Already checked in at 6:50\spm/);
});

it("finds a booking by scanning its QR code", async () => {
  const fetch = asStaff([toyStory]);
  camera.code = undefined;
  fireEvent.click(await screen.findByRole("button", { name: "Scan tickets" }));
  await vi.waitFor(() => expect(camera.frames).toBeGreaterThan(2));
  camera.code = "AB12CD34";
  expect(await screen.findByText(/Grace H/)).toBeTruthy();

  // Still in view for many frames, but looked up once.
  const before = camera.frames;
  await vi.waitFor(() => expect(camera.frames).toBeGreaterThan(before + 5));
  expect(fetch.mock.calls.filter(([path]) => path === "/admin/bookings?ref=AB12CD34")).toHaveLength(1);

  fireEvent.click(screen.getByRole("button", { name: "Stop scanning" }));
  expect(camera.stop).toHaveBeenCalled();
});

it("says what to do when the camera is blocked", async () => {
  asStaff();
  camera.open.mockRejectedValueOnce(new DOMException("denied", "NotAllowedError"));
  fireEvent.click(await screen.findByRole("button", { name: "Scan tickets" }));
  expect((await screen.findByRole("alert")).textContent).toMatch(/Allow the camera/);
});

it("pages through films 10 at a time", async () => {
  const films = Array.from({ length: 11 }, (_, i) => ({ movieID: `m${i}`, title: `Film ${i + 1}`, rating: "M", featured: false, showings: [] }));
  asStaff([], films, "/admin/k/films");
  const section = within((await screen.findByRole("heading", { name: "Films" })).closest("section")!);
  expect(section.getByText("Film 10")).toBeTruthy();
  expect(section.queryByText("Film 11")).toBeNull();
  expect(section.getByRole<HTMLButtonElement>("button", { name: "Previous" }).disabled).toBe(true);

  fireEvent.click(section.getByRole("button", { name: "Next" }));
  expect(section.getByText("Film 11")).toBeTruthy();
  expect(section.queryByText("Film 1")).toBeNull();
  expect(section.getByText("Page 2 of 2")).toBeTruthy();
  expect(section.getByRole<HTMLButtonElement>("button", { name: "Next" }).disabled).toBe(true);
});

it("only reprices built-in formats", async () => {
  asStaff([], [], "/admin/k/prices");
  await screen.findByRole("heading", { name: "Formats" });
  const standard = within(screen.getByText("Standard · usually $16.50 a seat").closest("li")!);
  expect(standard.queryByRole("button", { name: "Delete" })).toBeNull();
  fireEvent.click(standard.getByRole("button", { name: "Change usual price" }));
  expect(standard.getByRole<HTMLInputElement>("textbox", { name: "Name, e.g. IMAX" }).readOnly).toBe(true);
});

it("prices each format at the cinema, sending only what changed", async () => {
  const fetch = asStaff([], [], "/admin/k/prices");
  const prices = within((await screen.findByRole("heading", { name: "Prices at Mildura" })).closest("section")!);
  const field = (name: string) => prices.getByRole<HTMLInputElement>("spinbutton", { name });
  expect(field("Standard (usual $16.50)").value).toBe("16.50");
  expect(field("IMAX (usual $22.50)").value).toBe("25.00");
  const sent = () => fetch.mock.calls.filter(([path]) => String(path).includes("/prices/"));

  fireEvent.click(prices.getByRole("button", { name: "Save prices" }));
  expect(await prices.findByText("Prices saved.")).toBeTruthy();
  expect(sent()).toHaveLength(0);

  fireEvent.change(field("Standard (usual $16.50)"), { target: { value: "18" } });
  fireEvent.change(field("IMAX (usual $22.50)"), { target: { value: "" } });
  fireEvent.click(prices.getByRole("button", { name: "Save prices" }));
  await vi.waitFor(() => expect(sent()).toHaveLength(2));
  expect(fetch).toHaveBeenCalledWith("/admin/cinemas/k/prices/f", expect.objectContaining({ method: "PUT", body: JSON.stringify({ priceCents: 1800 }) }));
  expect(fetch).toHaveBeenCalledWith("/admin/cinemas/k/prices/i", expect.objectContaining({ method: "DELETE" }));
});

it("adds and edits ticket types", async () => {
  const fetch = asStaff([], [], "/admin/k/prices");
  const section = within((await screen.findByRole("heading", { name: "Ticket types" })).closest("section")!);
  expect(section.getByText("Adult · full price")).toBeTruthy();
  expect(section.getByText("Child (under 15) · $5.00 off · not for 18+ films")).toBeTruthy();

  fireEvent.change(section.getByRole("textbox", { name: /^Name/ }), { target: { value: "Senior" } });
  fireEvent.change(section.getByRole("textbox", { name: /^Who/ }), { target: { value: "65 and over" } });
  fireEvent.change(section.getByRole("spinbutton", { name: /off/ }), { target: { value: "4.5" } });
  expect(section.getByRole<HTMLInputElement>("checkbox", { name: /under-18s/ }).checked).toBe(false);
  fireEvent.click(section.getByRole("button", { name: "Add ticket type" }));
  expect(await section.findByText("Senior added.")).toBeTruthy();
  expect(fetch).toHaveBeenCalledWith(
    "/admin/ticket-types",
    expect.objectContaining({ method: "POST", body: JSON.stringify({ name: "Senior", note: "65 and over", discountCents: 450, under18: false }) }),
  );

  fireEvent.click(section.getAllByRole("button", { name: "Edit" })[1]);
  fireEvent.click(section.getByRole("button", { name: "Save ticket type" }));
  expect(await section.findByText("Ticket type saved.")).toBeTruthy();
  expect(fetch).toHaveBeenCalledWith(
    "/admin/ticket-types/c",
    expect.objectContaining({ method: "PUT", body: JSON.stringify({ name: "Child", note: "under 15", discountCents: 500, under18: true }) }),
  );
});
