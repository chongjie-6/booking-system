// @vitest-environment jsdom
import { afterEach, expect, it, vi } from "vitest";
import { cleanup, render, screen } from "@testing-library/react";
import { ErrorBoundary } from "./ErrorBoundary";

afterEach(() => {
  cleanup();
  vi.restoreAllMocks();
});

function Broken(): never {
  throw new Error("seats is undefined");
}

it("shows a way out, not a blank page, when a page crashes", () => {
  const log = vi.spyOn(console, "error").mockImplementation(() => {});
  render(
    <ErrorBoundary>
      <Broken />
    </ErrorBoundary>,
  );

  expect(screen.getByRole("heading", { name: "Something went wrong" })).toBeTruthy();
  expect(screen.getByRole("button", { name: "Reload the page" })).toBeTruthy();
  // Full page loads, since the app's own state may be what's broken.
  expect(screen.getByRole("link", { name: "See what's showing" }).getAttribute("href")).toBe("/");
  expect(screen.getByRole("link", { name: "your account" }).getAttribute("href")).toBe("/account");
  expect(screen.queryByText(/seats is undefined/)).toBeNull();
  expect(log).toHaveBeenCalled();
});

it("stays out of the way when nothing is wrong", () => {
  render(
    <ErrorBoundary>
      <p>Now showing</p>
    </ErrorBoundary>,
  );
  expect(screen.getByText("Now showing")).toBeTruthy();
  expect(screen.queryByText("Something went wrong")).toBeNull();
});
