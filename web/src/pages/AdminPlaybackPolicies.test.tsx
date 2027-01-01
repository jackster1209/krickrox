import { QueryClient, QueryClientProvider } from "@tanstack/react-query";
import { render, screen, waitFor } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { MemoryRouter } from "react-router";
import { expect, it, vi } from "vitest";
import AdminPlaybackPolicies from "./AdminPlaybackPolicies";

const api = vi.hoisted(() => vi.fn());
vi.mock("@/api/client", () => ({
  captureProfileRequestContext: () => ({ profileId: "test" }),
  isCapturedProfileAuthorityActive: () => true,
}));
vi.mock("@/api/v2/adminDevices", () => ({ listAdminDevices: async () => [] }));
vi.mock("@/api/v2/request", () => ({
  v2: api,
  V2ProblemError: class extends Error {
    status = 409;
  },
}));
import { V2ProblemError } from "@/api/v2/request";

function setup(conflict = false, enabled = false) {
  const links = ["First", "Second"].map((object, i) => ({
    id: object,
    object,
    order: i + 1,
    enabled: true,
    enforced: false,
  }));
  const config = {
    generation: 3,
    enabled,
    scopes: [{ scope: {}, blocked: false, links }],
    objects: links.map((l) => ({ id: l.id, name: l.id, enabled: true })),
  };
  const state = { config, templates: [{ category: "video", key: "dimensions", modes: ["720p"] }] };
  api
    .mockReset()
    .mockImplementation(
      async (key: string, options: { body: { action: string; enabled: boolean } }) => {
        if (key.endsWith("coverage"))
          return {
            generation: 3,
            rows: [
              {
                name: "Home",
                receiver: "Screen",
                device: "test",
                account: 1,
                active: true,
                facts: {},
                fields: [{ existing: { key: "network", mode: "advisory" }, conditional: enabled }],
              },
            ],
          };
        if (key.startsWith("PUT")) {
          if (conflict)
            throw Object.assign(Object.create(V2ProblemError.prototype), { status: 409 });
          if (options.body.action === "toggle") config.enabled = options.body.enabled;
        }
        return state;
      },
    );
  render(
    <MemoryRouter>
      <QueryClientProvider client={new QueryClient()}>
        <AdminPlaybackPolicies />
      </QueryClientProvider>
    </MemoryRouter>,
  );
  return userEvent.setup();
}
it("only toggles on explicit activation", async () => {
  const user = setup();
  await user.click(await screen.findByRole("button", { name: "Enable engine" }, { timeout: 5000 }));
  await waitFor(() =>
    expect(api).toHaveBeenCalledWith(
      expect.stringMatching(/^PUT/),
      expect.objectContaining({ body: { action: "toggle", generation: 3, enabled: true } }),
    ),
  );
});
it("submits a complete keyboard reorder and stops on a stale generation", async () => {
  const user = setup(true);
  await user.click(await screen.findByText("Policy Management"));
  const button = (await screen.findAllByRole("button", { name: "Move down" }))[0];
  if (!button) throw new Error("Missing reorder control");
  button.focus();
  await user.keyboard("{Enter}");
  expect(await screen.findByRole("alert")).toHaveTextContent("newer edit");
  expect(button).toBeDisabled();
  expect(api).toHaveBeenCalledWith(
    expect.stringMatching(/^PUT/),
    expect.objectContaining({
      body: expect.objectContaining({
        action: "scope",
        generation: 3,
        branch: expect.objectContaining({
          links: [
            expect.objectContaining({ object: "Second", order: 1 }),
            expect.objectContaining({ object: "First", order: 2 }),
          ],
        }),
      }),
    }),
  );
});
it("distinguishes conditional coverage from confirmed winners", async () => {
  setup(false, true);
  expect((await screen.findByText("Home / Screen")).closest("summary")).toHaveTextContent(
    "0 / 1 · Conditional",
  );
});
it("creates disabled objects without toggling the engine", async () => {
  const user = setup();
  await user.click(await screen.findByText("Policy Objects"));
  await user.type(await screen.findByLabelText("Name"), "Phone");
  await user.selectOptions(screen.getByLabelText("Maximum delivered dimensions"), "720p");
  await user.click(screen.getByRole("button", { name: "Save" }));
  await waitFor(() =>
    expect(api).toHaveBeenCalledWith(
      expect.stringMatching(/^PUT/),
      expect.objectContaining({
        body: expect.objectContaining({
          action: "object",
          object: expect.objectContaining({
            enabled: false,
            name: "Phone",
            settings: [{ key: "dimensions", mode: "720p" }],
          }),
        }),
      }),
    ),
  );
});
