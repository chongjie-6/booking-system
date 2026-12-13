// @vitest-environment jsdom
import { StrictMode } from "react";
import { afterEach, expect, it, vi } from "vitest";
import { cleanup, fireEvent, render, screen } from "@testing-library/react";
import { MemoryRouter, Route, Routes, useLocation } from "react-router";
import { QueryClient, QueryClientProvider } from "@tanstack/react-query";
import type { ChosenSeat, Showtime, TicketType } from "@/lib/data";
import type { Entry } from "@/lib/routes";
import Tickets from "./page";

afterEach(() => {
  cleanup();
  vi.unstubAllGlobals();
});

const adult: TicketType = { ticketTypeID: "a", name: "Adult", note: "", discountCents: 0, under18: false };
const child: TicketType = { ticketTypeID: "c", name: "Child", note: "under 15", discountCents: 500, under18: true };
const chosen = (number: number, ticket = adult, priceCents = 1650): ChosenSeat => ({
  seatID: `F${number}`,
  row: "F",
  number,
  col: number,
  type: "standard",
  priceCents,
  taken: false,
  ticket,
});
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

// As the app does, the page gets its seats from the history entry.
function Page({ film }: { film: Showtime }) {
  const { pathname, state } = useLocation();
  return (
    <>
      <Tickets showtime={film} seats={(state as Entry).seats!} />
      <output data-testid="entry">{JSON.stringify(state)}</output>
      <output data-testid="path">{pathname}</output>
    </>
  );
}

const open = (seats: ChosenSeat[], film = showtime) => {
  vi.stubGlobal("fetch", vi.fn(async () => Response.json({ data: [adult, child] })));
  render(
    <StrictMode>
      <QueryClientProvider client={new QueryClient({ defaultOptions: { queries: { retry: false } } })}>
        <MemoryRouter
          initialEntries={[
            { pathname: "/sessions/e", state: { seats } },
            { pathname: "/sessions/e/tickets", state: { pushed: true, seats } },
          ]}
          initialIndex={1}
        >
          <Routes>
            <Route path="/sessions/:eventID/*" element={<Page film={film} />} />
          </Routes>
        </MemoryRouter>
      </QueryClientProvider>
    </StrictMode>,
  );
};

it("counts who's coming from nothing, and keeps that in the history entry", async () => {
  open([chosen(1), chosen(2), chosen(3)]);

  expect(await screen.findByText("$11.50")).toBeTruthy();
  expect(screen.getByText("3 seats still need tickets.")).toBeTruthy();
  expect(screen.getByText("$0.00")).toBeTruthy();
  const checkout = screen.getByRole<HTMLButtonElement>("button", { name: "Continue to checkout" });
  expect(checkout.disabled).toBe(true);
  expect(screen.getByRole<HTMLButtonElement>("button", { name: "One fewer Adult" }).disabled).toBe(true);

  const moreAdults = screen.getByRole<HTMLButtonElement>("button", { name: "One more Adult" });
  const moreChildren = screen.getByRole<HTMLButtonElement>("button", { name: "One more Child" });
  fireEvent.click(moreChildren);
  fireEvent.click(moreAdults);
  expect(screen.getByText("1 Adult, 1 Child")).toBeTruthy();
  expect(screen.getByText("1 seat still needs a ticket.")).toBeTruthy();
  expect(screen.getByText("$28.00")).toBeTruthy();
  fireEvent.click(moreChildren);
  expect(screen.getByText("1 Adult, 2 Child")).toBeTruthy();
  expect(screen.getByText("$39.50")).toBeTruthy();
  expect(moreAdults.disabled).toBe(true);
  expect(checkout.disabled).toBe(false);
  expect(JSON.parse(screen.getByTestId("entry").textContent!)).toMatchObject({ counts: { a: 1, c: 2 } });

  fireEvent.click(screen.getByRole("button", { name: "One fewer Child" }));
  expect(screen.getByText("1 Adult, 1 Child")).toBeTruthy();
  expect(checkout.disabled).toBe(true);
});

it("goes back to the seats from the progress steps", async () => {
  open([chosen(1)]);
  fireEvent.click(await screen.findByRole("button", { name: "Seats" }));
  expect(screen.getByTestId("path").textContent).toBe("/sessions/e");
  expect(screen.queryByRole("button", { name: "Payment" })).toBeNull();
});

it("offers no tickets for under-18s to an 18+ film, and prices across seats", async () => {
  const r18 = { ...showtime, movie: { ...showtime.movie, rating: "R18+" } };
  open([chosen(1), chosen(2, adult, 1950)], r18);

  expect(await screen.findByText("This film is R18+, so there are no tickets for under-18s.")).toBeTruthy();
  expect(screen.queryByText("Child")).toBeNull();
  expect(screen.getByText("$16.50 to $19.50")).toBeTruthy();
  fireEvent.click(screen.getByRole("button", { name: "One more Adult" }));
  fireEvent.click(screen.getByRole("button", { name: "One more Adult" }));
  expect(screen.getByText("2 Adult")).toBeTruthy();
  expect(screen.getByText("$36.00")).toBeTruthy();
});
