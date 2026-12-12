// @vitest-environment jsdom
import { afterEach, expect, it, vi } from "vitest";
import { cleanup, fireEvent, render, screen } from "@testing-library/react";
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
