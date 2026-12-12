// @vitest-environment jsdom
import { afterEach, expect, it, vi } from "vitest";
import { cleanup, fireEvent, render, screen } from "@testing-library/react";
import { QueryClient, QueryClientProvider } from "@tanstack/react-query";
import { SeatEditor } from "./venues";

afterEach(() => {
  cleanup();
  vi.unstubAllGlobals();
});

it("edits a screen's seats: types, gaps, size, and never removing a sold seat", async () => {
  // Two rows of three, with no B2 (an aisle), and A1 sold.
  const seats = [
    { row: "A", number: 1, type: "standard", sold: true },
    { row: "A", number: 2, type: "standard", sold: false },
    { row: "A", number: 3, type: "premium", sold: false },
    { row: "B", number: 1, type: "standard", sold: false },
    { row: "B", number: 3, type: "standard", sold: false },
  ];
  let saved: unknown;
  const fetch = vi.fn(async (_path: string, init?: RequestInit) => {
    if (init?.method === "PUT") saved = JSON.parse(init.body as string);
    return Response.json({ data: init?.method === "PUT" ? null : seats });
  });
  vi.stubGlobal("fetch", fetch);
  const onSaved = vi.fn();
  render(
    <QueryClientProvider client={new QueryClient()}>
      <SeatEditor roomID="r1" onSaved={onSaved} />
    </QueryClientProvider>,
  );

  expect(await screen.findByRole("button", { name: "B2: No seat (a gap or aisle)" })).toBeTruthy();
  expect(screen.getByRole("button", { name: "A3: Premium seat" })).toBeTruthy();

  const brush = screen.getByRole("combobox", { name: "Clicking a place makes it" });
  fireEvent.change(brush, { target: { value: "none" } });
  fireEvent.click(screen.getByRole("button", { name: "A1: Standard seat, sold" }));
  expect(screen.getByText(/A1 has been sold, so it can't be removed/)).toBeTruthy();
  fireEvent.click(screen.getByRole("button", { name: "A2: Standard seat" }));

  fireEvent.change(brush, { target: { value: "wheelchair" } });
  fireEvent.click(screen.getByRole("button", { name: "B1: Standard seat" }));
  // A wider grid adds standard seats; a shorter one leaves row B out.
  fireEvent.change(screen.getByRole("spinbutton", { name: "Seats per row" }), { target: { value: "4" } });
  fireEvent.change(screen.getByRole("spinbutton", { name: "Rows" }), { target: { value: "1" } });
  fireEvent.click(screen.getByRole("button", { name: "Save seats" }));

  await vi.waitFor(() => expect(onSaved).toHaveBeenCalled());
  expect(fetch).toHaveBeenCalledWith("/admin/rooms/r1/seats", expect.objectContaining({ method: "PUT" }));
  expect(saved).toEqual({
    seats: [
      { row: "A", number: 1, type: "standard" },
      { row: "A", number: 3, type: "premium" },
      { row: "A", number: 4, type: "standard" },
    ],
  });
});
