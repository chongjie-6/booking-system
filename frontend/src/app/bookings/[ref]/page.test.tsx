// @vitest-environment jsdom
import { afterEach, expect, it, vi } from "vitest";
import { cleanup, fireEvent, render, screen } from "@testing-library/react";
import { MemoryRouter, Route, Routes } from "react-router";
import { Header } from "@/components/Header";
import Done from "./page";
import { QueryClient, QueryClientProvider } from "@tanstack/react-query";

// jsdom has no dialog methods, and the header keeps its sign-in drawer closed with one.
HTMLDialogElement.prototype.close = () => {};

afterEach(() => {
  cleanup();
  vi.unstubAllGlobals();
});

// A fresh cache per test, so one test's data never shows in another.
const withQueries = ({ children }: { children: React.ReactNode }) => (
  <QueryClientProvider client={new QueryClient({ defaultOptions: { queries: { retry: false } } })}>{children}</QueryClientProvider>
);

const open = (state?: unknown) =>
  render(
    <MemoryRouter initialEntries={[{ pathname: "/bookings/AB12CD34", state }]}>
      <Header />
      <Routes>
        <Route path="/bookings/:ref" element={<Done />} />
      </Routes>
    </MemoryRouter>,
    { wrapper: withQueries },
  );

it("shows the ticket for a booking opened from a link", async () => {
  const fetch = vi.fn(async () =>
    Response.json({
      data: {
        bookingID: "b",
        ref: "AB12CD34",
        eventID: "e",
        title: "Toy Story",
        startsAt: "2026-06-01T09:00:00Z",
        cinema: "Mildura",
        timeZone: "Australia/Melbourne",
        room: "Screen 2",
        totalCents: 1500,
        tickets: "1 Child",
        seats: [{ row: "C", number: 4 }],
      },
    }),
  );
  vi.stubGlobal("fetch", fetch);
  open();
  expect(await screen.findByRole("heading", { name: "Toy Story" })).toBeTruthy();
  expect(screen.getByText("C4")).toBeTruthy();
  expect(screen.getByText("1 Child")).toBeTruthy();
  expect(screen.getByRole("img", { name: /QR code/ }).getAttribute("src")).toBe("/bookings/AB12CD34/qr");
  expect(screen.getByText("Mildura · Screen 2")).toBeTruthy();
  expect(screen.getByText(/7:00\spm/)).toBeTruthy(); // 9:00 UTC on Mildura's clock, wherever the test runs
  expect(fetch).toHaveBeenCalledWith("/bookings/AB12CD34", expect.anything());
});

it("shows not found to someone signed out", async () => {
  vi.stubGlobal("fetch", vi.fn(async () => Response.json({}, { status: 401 })));
  open();
  expect(await screen.findByRole("heading", { name: "Booking not found" })).toBeTruthy();
  expect(screen.queryByText(/AB12CD34/)).toBeNull();
});

const justBooked = {
  booking: {
    ref: "AB12CD34",
    name: "Ada",
    email: "ada@example.com",
    showtime: { movie: { title: "Toy Story", backdropPath: "" }, start: new Date(), cinema: "Mildura", room: "Screen 2" },
    seats: [{ row: "C", number: 4 }],
    totalCents: 1500,
  },
};
// Signed in, with every booking request answered with bookingStatus.
const signedInAs = (firstName: string, email: string, bookingStatus = 404) =>
  vi.stubGlobal(
    "fetch",
    vi.fn(async (path: string) => {
      if (path === "/user") return Response.json({ data: { userID: email, userRole: "user", firstName, lastName: "L", email } });
      return Response.json({}, { status: path === "/auth/logout" ? 200 : bookingStatus });
    }),
  );

it("falls back to the reference when the booking can't be fetched", async () => {
  signedInAs("Ada", "ada@example.com", 500);
  open();
  expect(await screen.findByText(/Show reference AB12CD34 at the door/)).toBeTruthy();
});

it("shows not found once the owner of the booking just made signs out", async () => {
  signedInAs("Ada", "ada@example.com");
  open(justBooked);
  expect(await screen.findByText(/ada@example.com/)).toBeTruthy();

  fireEvent.click(await screen.findByRole("button", { name: "Sign out" }));
  expect(await screen.findByRole("heading", { name: "Booking not found" })).toBeTruthy();
  expect(screen.queryByText(/AB12CD34/)).toBeNull();
});

it("doesn't show a booking in this tab's history to someone else who signs in", async () => {
  signedInAs("Bob", "bob@example.com");
  open(justBooked);
  expect(await screen.findByRole("heading", { name: "Booking not found" })).toBeTruthy();
  expect(screen.queryByText(/AB12CD34/)).toBeNull();
});
