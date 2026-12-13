// @vitest-environment jsdom
import { afterEach, expect, it, vi } from "vitest";
import { cleanup, fireEvent, render, screen, within } from "@testing-library/react";
import { QueryClient, QueryClientProvider } from "@tanstack/react-query";
import Admin from "./page";

afterEach(() => {
  cleanup();
  vi.unstubAllGlobals();
});

const staffOnly = "This page is for cinema staff.";

const open = () =>
  render(
    <QueryClientProvider client={new QueryClient({ defaultOptions: { queries: { retry: false } } })}>
      <Admin />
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

// Signed in as staff, with nothing on and two ticket types. Returns the fetch, to check what was sent.
const asStaff = (found: unknown[] = []) => {
  const fetch = vi.fn(async (path: string, init?: RequestInit) => {
    if (path === "/user") return Response.json({ data: { userID: "u", userRole: "admin", firstName: "Ada", lastName: "L", email: "ada@example.com" } });
    if (init?.method && init.method !== "GET") return Response.json({ data: null });
    if (path === "/ticket-types")
      return Response.json({
        data: [
          { ticketTypeID: "a", name: "Adult", note: "", discountCents: 0 },
          { ticketTypeID: "c", name: "Child", note: "under 15", discountCents: 500 },
        ],
      });
    return Response.json({ data: path.startsWith("/admin/bookings") ? found : [] });
  });
  vi.stubGlobal("fetch", fetch);
  open();
  return fetch;
};

it("shows who a booking's tickets are for at the door", async () => {
  asStaff([
    { bookingID: "b", ref: "AB12CD34", name: "Grace H", title: "Toy Story", startsAt: "2026-06-01T09:00:00Z", timeZone: "Australia/Melbourne", room: "Mildura · Screen 2", seats: ["C4", "C5"], tickets: "1 Adult, 1 Child", checkedInAt: null },
  ]);
  fireEvent.change(await screen.findByRole("textbox", { name: "Booking reference" }), { target: { value: "AB12CD34" } });
  fireEvent.click(screen.getByRole("button", { name: "Find booking" }));
  expect(await screen.findByText(/Seats C4, C5 · 1 Adult, 1 Child/)).toBeTruthy();
});

it("adds and edits ticket types", async () => {
  const fetch = asStaff();
  const section = within((await screen.findByRole("heading", { name: "Ticket types" })).closest("section")!);
  expect(section.getByText("Adult · full price")).toBeTruthy();
  expect(section.getByText("Child (under 15) · $5.00 off")).toBeTruthy();

  fireEvent.change(section.getByRole("textbox", { name: /^Name/ }), { target: { value: "Senior" } });
  fireEvent.change(section.getByRole("textbox", { name: /^Who/ }), { target: { value: "65 and over" } });
  fireEvent.change(section.getByRole("spinbutton", { name: /off/ }), { target: { value: "4.5" } });
  fireEvent.click(section.getByRole("button", { name: "Add ticket type" }));
  expect(await section.findByText("Senior added.")).toBeTruthy();
  expect(fetch).toHaveBeenCalledWith(
    "/admin/ticket-types",
    expect.objectContaining({ method: "POST", body: JSON.stringify({ name: "Senior", note: "65 and over", discountCents: 450 }) }),
  );

  fireEvent.click(section.getAllByRole("button", { name: "Edit" })[1]);
  fireEvent.click(section.getByRole("button", { name: "Save ticket type" }));
  expect(await section.findByText("Ticket type saved.")).toBeTruthy();
  expect(fetch).toHaveBeenCalledWith(
    "/admin/ticket-types/c",
    expect.objectContaining({ method: "PUT", body: JSON.stringify({ name: "Child", note: "under 15", discountCents: 500 }) }),
  );
});
