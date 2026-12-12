// @vitest-environment jsdom
import { afterEach, expect, it, vi } from "vitest";
import { cleanup, fireEvent, render, screen } from "@testing-library/react";
import { QueryClient, QueryClientProvider } from "@tanstack/react-query";
import { Auth } from "./Auth";

afterEach(() => {
  cleanup();
  vi.unstubAllGlobals();
});

const ada = { userID: "u", userRole: "user", firstName: "Ada", lastName: "L", email: "ada@example.com" };

// Renders Auth against a fake API: responses maps a path to its reply, and anything else is signed out.
function setup(props: Parameters<typeof Auth>[0], responses: Record<string, () => Response>) {
  const fetch = vi.fn<(path: string, init?: RequestInit) => Promise<Response>>(async (path) => responses[path]?.() ?? Response.json({}, { status: 401 }));
  vi.stubGlobal("fetch", fetch);
  render(
    <QueryClientProvider client={new QueryClient({ defaultOptions: { queries: { retry: false } } })}>
      <Auth {...props} />
    </QueryClientProvider>,
  );
  return (path: string) => JSON.parse(fetch.mock.calls.find(([p]) => p === path)![1]!.body as string);
}

const field = (label: string) => screen.getByLabelText<HTMLInputElement>(label);
const type = (label: string, value: string) => fireEvent.change(field(label), { target: { value } });
const click = (name: string) => fireEvent.click(screen.getByRole("button", { name }));
const submit = () => fireEvent.submit(document.querySelector("form")!);

it("keeps the typed email when moving between forms", async () => {
  const sent = setup({}, { "/auth/password/forgot": () => Response.json({}) });
  type("Email", ada.email);
  click("Forgot your password?");
  expect(field("Email").value).toBe(ada.email);
  submit();
  await screen.findByText(/we've sent it a link to reset/);
  expect(sent("/auth/password/forgot")).toEqual({ email: ada.email });

  click("Back to sign in");
  expect(field("Email").value).toBe(ada.email);
  expect(screen.queryByRole("status")).toBeNull();
});

it("goes from registering to signing in, then swaps the notice for a wrong-password error", async () => {
  const sent = setup({}, { "/auth/register": () => Response.json({ data: ada }) });
  click("Create an account");
  type("First name", "Ada");
  type("Last name", "L");
  type("Email", ada.email);
  type("Password", "correct horse");
  submit();
  await screen.findByText(`We've sent a link to ${ada.email}. Open it to finish signing up.`);
  expect(sent("/auth/register")).toEqual({ firstName: "Ada", lastName: "L", email: ada.email, password: "correct horse" });

  expect(screen.getByRole("heading", { name: "Sign in" })).toBeTruthy();
  expect(field("Email").value).toBe(ada.email);
  expect(field("Password").value).toBe("");
  submit();
  await screen.findByText("Wrong email or password.");
  expect(screen.queryByRole("status")).toBeNull();
});

it("resets the password with the emailed token, then asks to sign in", async () => {
  const sent = setup({ mode: "reset", token: "t" }, { "/auth/password/reset": () => Response.json({}) });
  type("New password", "correct horse");
  submit();
  await screen.findByText("Password changed. Sign in with your new password.");
  expect(sent("/auth/password/reset")).toEqual({ token: "t", newPassword: "correct horse" });
});

it("verifies the emailed token only once clicked, then signs in", async () => {
  const onSignedIn = vi.fn();
  const sent = setup(
    { mode: "verify", token: "t", onSignedIn },
    { "/auth/email/verify": () => Response.json({}), "/user": () => Response.json({ data: ada }) },
  );
  expect(fetch).not.toHaveBeenCalledWith("/auth/email/verify", expect.anything());
  submit();
  await vi.waitFor(() => expect(onSignedIn).toHaveBeenCalledOnce());
  expect(sent("/auth/email/verify")).toEqual({ token: "t" });
});
