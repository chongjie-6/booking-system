// @vitest-environment jsdom
import { afterEach, expect, it, vi } from "vitest";
import { cleanup, render, screen } from "@testing-library/react";
import { MemoryRouter, Route, Routes } from "react-router";
import Done from "./page";
import { QueryClient, QueryClientProvider } from "@tanstack/react-query";

afterEach(() => {
  cleanup();
  vi.unstubAllGlobals();
});

// A fresh cache per test, so one test's data never shows in another.
const withQueries = ({ children }: { children: React.ReactNode }) => (
  <QueryClientProvider client={new QueryClient({ defaultOptions: { queries: { retry: false } } })}>{children}</QueryClientProvider>
);

const open = () =>
  render(
    <MemoryRouter initialEntries={["/bookings/AB12CD34"]}>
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
        seats: [{ row: "C", number: 4 }],
      },
    }),
  );
  vi.stubGlobal("fetch", fetch);
  open();
  expect(await screen.findByRole("heading", { name: "Toy Story" })).toBeTruthy();
  expect(screen.getByText("C4")).toBeTruthy();
  expect(screen.getByText("Mildura · Screen 2")).toBeTruthy();
  expect(screen.getByText(/7:00\spm/)).toBeTruthy(); // 9:00 UTC on Mildura's clock, wherever the test runs
  expect(fetch).toHaveBeenCalledWith("/bookings/AB12CD34", expect.anything());
});

it("falls back to the reference when the booking can't be fetched", async () => {
  vi.stubGlobal("fetch", vi.fn(async () => Response.json({}, { status: 401 })));
  open();
  expect(await screen.findByText(/Show reference AB12CD34 at the door/)).toBeTruthy();
});
