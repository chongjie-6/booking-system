// @vitest-environment jsdom
import { afterEach, expect, it, vi } from "vitest";
import { cleanup, fireEvent, render, screen, within } from "@testing-library/react";
import { MemoryRouter } from "react-router";
import { QueryClient, QueryClientProvider } from "@tanstack/react-query";
import App from "@/App";

// jsdom has no media queries, dialog methods or scrolling. App asks for the first as it's imported.
vi.hoisted(() => {
  window.matchMedia = () => ({ matches: false, addEventListener() {}, removeEventListener() {} }) as unknown as MediaQueryList;
});
HTMLDialogElement.prototype.close = () => {};
HTMLDialogElement.prototype.showModal = function () {
  this.open = true;
};
window.scrollTo = () => {};

afterEach(() => {
  cleanup();
  vi.unstubAllGlobals();
});

const open = (path: string) => {
  vi.stubGlobal("fetch", vi.fn(async () => Response.json({}, { status: 401 })));
  render(
    <QueryClientProvider client={new QueryClient({ defaultOptions: { queries: { retry: false } } })}>
      <MemoryRouter initialEntries={[path]}>
        <App />
      </MemoryRouter>
    </QueryClientProvider>,
  );
};

it("links to the privacy policy and terms from the foot of every page", () => {
  open("/movies/coming-soon");
  const foot = within(screen.getByRole("navigation", { name: "Legal" }));

  fireEvent.click(foot.getByRole("link", { name: "Privacy" }));
  expect(screen.getByRole("heading", { level: 1, name: "Privacy policy" })).toBeTruthy();
  fireEvent.click(foot.getByRole("link", { name: "Terms" }));
  expect(screen.getByRole("heading", { level: 1, name: "Terms" })).toBeTruthy();
});

// A new tab, so reading them doesn't lose a half-filled form or the seats held at checkout.
it("shows both before an account is made, in a new tab", async () => {
  open("/terms");
  fireEvent.click(await screen.findByRole("button", { name: "Sign in" }));
  fireEvent.click(screen.getByRole("button", { name: "Create an account" }));
  const form = within(screen.getByRole("heading", { name: "Create an account" }).closest("form")!);

  for (const [name, href] of [["terms", "/terms"], ["privacy policy", "/privacy"]]) {
    const link = form.getByRole("link", { name: new RegExp(name) });
    expect(link.getAttribute("href")).toBe(href);
    expect(link.getAttribute("target")).toBe("_blank");
  }
});
