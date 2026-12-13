// @vitest-environment jsdom
import { StrictMode } from "react";
import { afterEach, expect, it, vi } from "vitest";
import { cleanup, fireEvent, render, screen } from "@testing-library/react";
import { MemoryRouter, useLocation } from "react-router";
import { QueryClient, QueryClientProvider } from "@tanstack/react-query";
import type { ChosenSeat, Seat, Showtime, TicketType } from "@/lib/data";
import type { Entry } from "@/lib/routes";
import SeatPicker from "./page";

afterEach(() => {
  cleanup();
  vi.unstubAllGlobals();
});

const seat = (number: number, taken = false): Seat => ({
  seatID: `F${number}`,
  row: "F",
  number,
  type: "standard",
  priceCents: 1650,
  taken,
});
const adult: TicketType = { ticketTypeID: "a", name: "Adult", note: "", discountCents: 0, under18: false };
const child: TicketType = { ticketTypeID: "c", name: "Child", note: "under 15", discountCents: 500, under18: true };
const chosen = (number: number, ticket = adult): ChosenSeat => ({ ...seat(number), ticket });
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

function Probe() {
  return <output data-testid="entry">{JSON.stringify(useLocation().state)}</output>;
}

const open = (state: Entry | null, load: () => Response, film = showtime) => {
  vi.stubGlobal("fetch", vi.fn(async (path: string) => (path === "/ticket-types" ? Response.json({ data: [adult, child] }) : load())));
  render(
    <StrictMode>
      <QueryClientProvider client={new QueryClient({ defaultOptions: { queries: { retry: false } } })}>
        <MemoryRouter initialEntries={[{ pathname: "/sessions/e", state }]}>
          <SeatPicker showtime={film} />
          <Probe />
        </MemoryRouter>
      </QueryClientProvider>
    </StrictMode>,
  );
};

it("drops seats taken since, and keeps the choice in the history entry", async () => {
  open({ pushed: true, seats: [chosen(1), chosen(2)] }, () => Response.json({ data: [seat(1, true), seat(2), seat(3), seat(4)] }));

  expect(await screen.findByText(/Someone else just took F1, so it's no longer/)).toBeTruthy();
  expect(screen.getByText("1 seat: F2")).toBeTruthy();

  fireEvent.click(screen.getByRole("button", { name: /seat 4,/ }));
  fireEvent.click(screen.getByRole("button", { name: /seat 3,/ }));
  expect(screen.getByText("3 seats: F2, F3, F4")).toBeTruthy();
  fireEvent.click(screen.getByRole("button", { name: /seat 2,/ }));
  expect(screen.getByText("2 seats: F3, F4")).toBeTruthy();

  expect(JSON.parse(screen.getByTestId("entry").textContent!)).toEqual({ pushed: true, seats: [chosen(3), chosen(4)] });
  // Still there, so the seat map doesn't move under the pointer while the user picks a replacement.
  expect(screen.getByText(/Someone else just took F1/)).toBeTruthy();
});

it("prices each seat by who it's for, and keeps that in the history entry", async () => {
  // Coming back with a child's ticket, and one of a type staff have deleted since.
  const gone = { ...child, ticketTypeID: "gone", name: "Student" };
  open({ seats: [chosen(1, child), chosen(2, gone)] }, () => Response.json({ data: [seat(1), seat(2), seat(3)] }));

  const first = await screen.findByRole<HTMLSelectElement>("combobox", { name: "F1" });
  expect(first.selectedOptions[0].textContent).toBe("Child, under 15: $11.50");
  expect(screen.getByRole<HTMLSelectElement>("combobox", { name: "F2" }).selectedOptions[0].textContent).toBe("Adult: $16.50");
  expect(screen.getByText("$28.00")).toBeTruthy();

  fireEvent.click(screen.getByRole("button", { name: /seat 3,/ }));
  expect(screen.getByText("$44.50")).toBeTruthy();
  fireEvent.change(screen.getByRole("combobox", { name: "F3" }), { target: { value: "c" } });
  expect(screen.getByText("$39.50")).toBeTruthy();
  expect(screen.getByText(/1 Adult, 2 Child/)).toBeTruthy();

  // The bar at the bottom can cover the choices, so it leads to them.
  fireEvent.click(screen.getByRole("button", { name: "Change ticket types" }));
  expect(document.activeElement).toBe(first);
  expect(JSON.parse(screen.getByTestId("entry").textContent!)).toEqual({ seats: [chosen(1, child), chosen(2), chosen(3, child)] });
});

it("offers no tickets for under-18s to an 18+ film", async () => {
  const r18 = { ...showtime, movie: { ...showtime.movie, rating: "R18+" } };
  open({ seats: [chosen(1, child)] }, () => Response.json({ data: [seat(1), seat(2)] }), r18);

  const first = await screen.findByRole<HTMLSelectElement>("combobox", { name: "F1" });
  expect([...first.options].map((o) => o.textContent)).toEqual(["Adult: $16.50"]);
  expect(screen.getByText("This film is R18+, so there are no tickets for under-18s.")).toBeTruthy();
  expect(screen.getByText("$16.50")).toBeTruthy();
});

it("loads the seats again after a failure", async () => {
  let up = false;
  open(null, () => (up ? Response.json({ data: [seat(1)] }) : Response.json({}, { status: 500 })));

  const retry = await screen.findByRole("button", { name: "Try again" });
  up = true;
  fireEvent.click(retry);
  expect(await screen.findByRole("button", { name: /seat 1,/ })).toBeTruthy();
  expect(screen.queryByText(/Couldn't load the seats/)).toBeNull();
});
