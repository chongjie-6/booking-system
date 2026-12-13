// @vitest-environment jsdom
import { afterEach, expect, it, vi } from "vitest";
import { cleanup, fireEvent, render, screen } from "@testing-library/react";
import { QueryClient, QueryClientProvider } from "@tanstack/react-query";
import { SeatEditor } from "./venues";

afterEach(() => {
  cleanup();
  vi.unstubAllGlobals();
});

// A1 to A3, and B1 and B2 with an aisle between them, in column 2. A1 is sold.
const seats = [
  { row: "A", number: 1, col: 1, type: "standard", sold: true },
  { row: "A", number: 2, col: 2, type: "standard", sold: false },
  { row: "A", number: 3, col: 3, type: "premium", sold: false },
  { row: "B", number: 1, col: 1, type: "standard", sold: false },
  { row: "B", number: 2, col: 3, type: "standard", sold: false },
];

// Opens the editor on Screen 1 with those seats. sent holds what each save sent, by path; save() saves and returns the
// seats sent.
async function edit() {
  const sent: Record<string, unknown> = {};
  const fetch = vi.fn(async (path: string, init?: RequestInit) => {
    if (init?.method === "PUT") sent[path] = JSON.parse(init.body as string);
    return Response.json({ data: init?.method === "PUT" ? null : seats });
  });
  vi.stubGlobal("fetch", fetch);
  const onSaved = vi.fn();
  render(
    <QueryClientProvider client={new QueryClient()}>
      <SeatEditor room={{ roomID: "r1", name: "Screen 1", capacity: 5, formatIDs: [] }} onSaved={onSaved} />
    </QueryClientProvider>,
  );
  expect(await screen.findByRole("button", { name: "B, column 2: No seat (a gap or aisle)" })).toBeTruthy();
  const brush = (kind: string) =>
    fireEvent.change(screen.getByRole("combobox", { name: "Clicking a place makes it" }), { target: { value: kind } });
  const save = async () => {
    fireEvent.click(screen.getByRole("button", { name: "Save changes" }));
    await vi.waitFor(() => expect(onSaved).toHaveBeenCalled());
    return sent["/admin/rooms/r1/seats"];
  };
  return { brush, save, sent };
}

it("saves the name and seats together, sending only what changed, and cancels back to the last save", async () => {
  const { brush, sent } = await edit();
  const name = screen.getByRole<HTMLInputElement>("textbox", { name: "Name" });
  const save = () => screen.getByRole<HTMLButtonElement>("button", { name: "Save changes" });
  const cancel = () => screen.getByRole<HTMLButtonElement>("button", { name: "Cancel changes" });
  expect(save().disabled).toBe(true);
  expect(cancel().disabled).toBe(true);

  // A new name alone renames the screen and leaves its seats as they are.
  fireEvent.change(name, { target: { value: " Screen 9 " } });
  fireEvent.click(save());
  expect(await screen.findByText("Changes saved.")).toBeTruthy();
  expect(sent).toEqual({ "/admin/rooms/r1": { name: "Screen 9" } });
  expect(cancel().disabled).toBe(true);

  // Cancelling puts back the last save: the new name, and the seats as they were.
  brush("none");
  fireEvent.click(screen.getByRole("button", { name: "A2: Standard seat" }));
  fireEvent.change(name, { target: { value: "Screen 10" } });
  expect(screen.queryByText("Changes saved.")).toBeNull();
  fireEvent.click(cancel());
  expect(name.value).toBe("Screen 9");
  expect(screen.getByRole("button", { name: "A2: Standard seat" })).toBeTruthy();
  expect(save().disabled).toBe(true);
});

it("edits a screen's seats: types, gaps, size, and numbers counted from the left", async () => {
  const { brush, save } = await edit();
  expect(screen.getByRole("button", { name: "B2: Standard seat" })).toBeTruthy();
  expect(screen.getByRole("button", { name: "A1: Standard seat, sold" })).toBeTruthy();

  // A gap in A2's place makes A3 the new A2.
  brush("none");
  fireEvent.click(screen.getByRole("button", { name: "A2: Standard seat" }));
  expect(screen.getByRole("button", { name: "A2: Premium seat" })).toBeTruthy();

  brush("wheelchair");
  fireEvent.click(screen.getByRole("button", { name: "B1: Standard seat" }));
  // A wider grid adds standard seats; a shorter one leaves row B out.
  fireEvent.change(screen.getByRole("spinbutton", { name: "Places per row" }), { target: { value: "4" } });
  expect(screen.getByRole("button", { name: "A3: Standard seat" })).toBeTruthy();
  fireEvent.change(screen.getByRole("spinbutton", { name: "Rows" }), { target: { value: "1" } });

  expect(await save()).toEqual({
    seats: [
      { row: "A", col: 1, type: "standard" },
      { row: "A", col: 3, type: "premium" },
      { row: "A", col: 4, type: "standard" },
    ],
  });
});

it("runs an aisle down a whole column, and changes a whole row's seats around it", async () => {
  const { brush, save } = await edit();

  brush("none");
  fireEvent.click(screen.getByRole("button", { name: "All of column 2" }));
  expect(screen.getByRole("button", { name: "A2: Premium seat" })).toBeTruthy();

  // Row B's seats turn premium, and its aisle stays.
  brush("premium");
  fireEvent.click(screen.getByRole("button", { name: "All of row B" }));
  expect(screen.getByRole("button", { name: "B2: Premium seat" })).toBeTruthy();
  expect(screen.getByRole("button", { name: "B, column 2: No seat (a gap or aisle)" })).toBeTruthy();

  // A column that's all aisle fills back in.
  brush("standard");
  fireEvent.click(screen.getByRole("button", { name: "All of column 2" }));
  expect(screen.getByRole("button", { name: "B3: Premium seat" })).toBeTruthy();

  expect(await save()).toEqual({
    seats: [
      { row: "A", col: 1, type: "standard" },
      { row: "A", col: 2, type: "standard" },
      { row: "A", col: 3, type: "premium" },
      { row: "B", col: 1, type: "premium" },
      { row: "B", col: 2, type: "standard" },
      { row: "B", col: 3, type: "premium" },
    ],
  });
});
