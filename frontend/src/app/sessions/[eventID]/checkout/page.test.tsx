// @vitest-environment jsdom
import { afterEach, expect, it, vi } from "vitest";
import { cleanup, fireEvent, render, screen } from "@testing-library/react";
import { MemoryRouter } from "react-router";
import { QueryClient, QueryClientProvider } from "@tanstack/react-query";
import type { Seat, Showtime } from "@/lib/data";
import Checkout from "./page";

const confirmPayment = vi.hoisted(() => vi.fn());
vi.mock("@stripe/stripe-js", () => ({
  loadStripe: async () => ({
    elements: () => ({ create: () => ({ mount() {}, destroy() {} }) }),
    confirmPayment,
  }),
}));

afterEach(() => {
  cleanup();
  vi.unstubAllGlobals();
});

const seats: Seat[] = [{ seatID: "s", row: "F", number: 6, type: "standard", priceCents: 1650, taken: false }];
const showtime: Showtime = {
  id: "e",
  movie: {
    movieID: "m",
    title: "Toy Story",
    genre: "Animation",
    runtimeMinutes: 81,
    rating: "G",
    synopsis: "",
    featured: false,
    posterPath: "",
    backdropPath: "",
    trailerKey: "",
    showings: [],
  },
  start: new Date("2026-06-01T09:00:00Z"),
  format: "Standard",
  room: "Screen 2",
  cinemaID: "c",
  cinema: "Mildura",
  timeZone: "Australia/Melbourne",
};

const open = (bookings: () => Response) => {
  vi.stubGlobal(
    "fetch",
    vi.fn(async (path: string) => {
      if (path === "/user") return Response.json({ data: { userID: "u", userRole: "user", firstName: "Ada", lastName: "L", email: "ada@example.com" } });
      if (path.endsWith("/hold")) return Response.json({ data: { holdSeconds: 600 } });
      if (path.endsWith("/payment")) return Response.json({ data: { clientSecret: "cs", publishableKey: "pk", amountCents: 1650 } });
      return bookings();
    }),
  );
  render(
    <QueryClientProvider client={new QueryClient({ defaultOptions: { queries: { retry: false } } })}>
      <MemoryRouter>
        <Checkout showtime={showtime} seats={seats} />
      </MemoryRouter>
    </QueryClientProvider>,
  );
};

const pay = async () => {
  await screen.findByText(/Seats held for/);
  const button = screen.getByRole<HTMLButtonElement>("button", { name: "Pay $16.50" });
  await vi.waitFor(() => expect(button.disabled).toBe(false));
  fireEvent.click(button);
};

it("keeps the hold timer on screen when the card is declined", async () => {
  confirmPayment.mockResolvedValue({ error: { message: "Your card was declined." } });
  open(() => Response.json({}, { status: 500 }));
  await pay();
  expect(await screen.findByText("Your card was declined.")).toBeTruthy();
  expect(screen.getByRole("button", { name: "Try again" })).toBeTruthy();
  expect(screen.getByText(/Seats held for/)).toBeTruthy();
});

it("drops the hold timer once the seats are gone", async () => {
  confirmPayment.mockResolvedValue({ paymentIntent: { id: "pi" } });
  open(() => Response.json({}, { status: 409 }));
  await pay();
  expect(await screen.findByRole("button", { name: "Choose other seats" })).toBeTruthy();
  expect(screen.queryByText(/Seats held for/)).toBeNull();
});

it("links to the terms before paying, in a new tab so the seats stay held", async () => {
  open(() => Response.json({}, { status: 500 }));
  const link = await screen.findByRole("link", { name: /terms/ });
  expect(link.getAttribute("href")).toBe("/terms");
  expect(link.getAttribute("target")).toBe("_blank");
});
