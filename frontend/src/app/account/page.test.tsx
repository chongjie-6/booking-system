// @vitest-environment jsdom
import { afterEach, expect, it, vi } from "vitest";
import { cleanup, fireEvent, render, screen } from "@testing-library/react";
import { MemoryRouter } from "react-router";
import Account from "./page";
import { QueryClient, QueryClientProvider } from "@tanstack/react-query";

afterEach(() => {
  cleanup();
  vi.unstubAllGlobals();
});

// A fresh cache per test, so one test's data never shows in another.
const withQueries = ({ children }: { children: React.ReactNode }) => (
  <QueryClientProvider client={new QueryClient({ defaultOptions: { queries: { retry: false } } })}>{children}</QueryClientProvider>
);

const booking = (ref: string, inMinutes: number) => ({
  bookingID: `id-${ref}`,
  ref,
  eventID: "e",
  title: `Film ${ref}`,
  startsAt: new Date(Date.now() + inMinutes * 60_000).toISOString(),
  cinema: "Mildura",
  timeZone: "Australia/Melbourne",
  room: "Screen 1",
  totalCents: 1500,
  seats: [{ row: "A", number: 1 }],
});

it("offers cancelling only up to an hour before, and cancels after confirming", async () => {
  let bookings = [booking("SOON", 30), booking("LATER", 180)];
  const user = { userID: "u", userRole: "user", firstName: "Ada", lastName: "L", email: "ada@example.com" };
  const fetch = vi.fn(async (path: string, init?: RequestInit) => {
    if (path === "/user") return Response.json({ data: user });
    if (init?.method === "DELETE") bookings = bookings.filter((b) => path !== `/bookings/${b.bookingID}`);
    return Response.json({ data: init?.method === "DELETE" ? null : bookings });
  });
  vi.stubGlobal("fetch", fetch);
  vi.stubGlobal("confirm", () => true);
  render(
    <MemoryRouter>
      <Account />
    </MemoryRouter>,
    { wrapper: withQueries },
  );

  await screen.findByRole("heading", { name: "Film LATER" });
  expect(screen.queryByRole("button", { name: "Cancel booking SOON" })).toBeNull();
  fireEvent.click(screen.getByRole("button", { name: "Cancel booking LATER" }));

  expect(await screen.findByText(/Your booking for Film LATER is cancelled/)).toBeTruthy();
  expect(fetch).toHaveBeenCalledWith("/bookings/id-LATER", expect.objectContaining({ method: "DELETE" }));
  await vi.waitFor(() => expect(screen.queryByRole("heading", { name: "Film LATER" })).toBeNull());
});

it("asks for the user once when the server is down, though the sign-in form reads it too", async () => {
  const fetch = vi.fn().mockRejectedValue(new TypeError("Failed to fetch"));
  vi.stubGlobal("fetch", fetch);
  render(
    <MemoryRouter>
      <Account />
    </MemoryRouter>,
    { wrapper: withQueries },
  );

  await screen.findByRole("heading", { name: "Sign in" });
  await new Promise((r) => setTimeout(r, 100));
  expect(fetch).toHaveBeenCalledTimes(1);
});
