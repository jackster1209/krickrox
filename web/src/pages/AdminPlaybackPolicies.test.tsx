import { QueryClient, QueryClientProvider } from "@tanstack/react-query";
import { render, screen, waitFor } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { MemoryRouter } from "react-router";
import { expect, it, vi } from "vitest";
import { parseMbps, formatMbps } from "./playbackMbps";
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

function setup(
  conflict = false,
  enabled = false,
  overrides: Record<string, unknown> = {},
  lookup = vi.fn(),
  linked = true,
) {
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
    scopes: linked ? [{ scope: {}, blocked: false, links }] : [],
    objects: links.map((l) => ({ id: l.id, name: l.id, enabled: true, ...overrides })),
  };
  const state = {
    config,
    choices: {
      types: ["phone", "tv", "tablet", "desktop"],
      locations: ["remote", "local"],
      platforms: ["android", "ios"],
    },
    templates: [
      { category: "video", key: "max_playback_bitrate" },
      { category: "video", key: "dimensions", modes: ["720p"] },
    ],
  };
  api
    .mockReset()
    .mockImplementation(
      async (key: string, options: { body: { action: string; enabled: boolean } }) => {
        if (key.endsWith("/options")) return lookup(options.body);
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
it("preserves exact decimal kbps without rounding", () => {
  expect(parseMbps("")).toBeUndefined();
  for (const [text, rate] of [
    ["0.1", 100],
    ["2.5", 2500],
    ["2.501", 2501],
    ["5", 5000],
    ["1000", 1000000],
  ] as const) {
    expect(parseMbps(text)).toBe(rate);
    expect(formatMbps(rate)).toBe(text);
  }
  for (const text of ["0", "-5", "1.0001", "0.099", "1001", "NaN", "1e2", "2.5x"])
    expect(parseMbps(text)).toBeNull();
});
const writes = () =>
  api.mock.calls.filter(([key]) => key.startsWith("PUT")).map(([, arg]) => arg.body);
const button = (name: string) => screen.getByRole("button", { name });
it("saves mobile conditions and the exact combined limit with keyboard navigation", async () => {
  const user = setup();
  await user.click(await screen.findByText("Policy Objects"));
  await user.type(screen.getByLabelText("Name"), "Remote Mobile Devices");
  const input = screen.getByLabelText("Maximum playback bitrate");
  await user.type(input, "1.0001");
  expect(button("Save")).toBeDisabled();
  await user.clear(input);
  await user.type(input, "5");
  const trigger = button("Include device types");
  await user.click(trigger);
  await user.keyboard("{ArrowDown}[Space]{ArrowDown}{ArrowDown}[Space]");
  expect(screen.getByRole("checkbox", { name: "Phone" })).toBeChecked();
  expect(screen.getByRole("checkbox", { name: "Tablet" })).toBeChecked();
  await user.keyboard("{Escape}");
  expect(trigger).toHaveFocus();
  await user.click(button("Exclude device types"));
  expect(screen.getByRole("checkbox", { name: /Phone/ })).toBeDisabled();
  await user.keyboard("{Escape}");
  await user.click(button("Include locations"));
  await user.click(screen.getByRole("checkbox", { name: "Remote" }));
  await user.keyboard("{Escape}");
  await user.click(button("Save"));
  expect(writes()).toHaveLength(1);
  expect(writes()[0].object.conditions).toEqual([
    { field: "type", include: ["phone", "tablet"] },
    { field: "location", include: ["remote"] },
  ]);
  expect(writes()[0].object.settings).toEqual([
    { key: "max_playback_bitrate", mode: "limit", kbps: 5000 },
  ]);
});
it("retains overlaps and unresolved saved identities through failures and pagination", async () => {
  const lookup = vi
    .fn()
    .mockRejectedValueOnce(new Error("offline"))
    .mockImplementation(({ offset }) => ({
      rows: [
        { value: offset ? "2:same" : "1:same", label: offset ? "Second screen" : "First screen" },
      ],
      more: !offset,
      selected: [{ value: "1:same", label: "Renamed screen" }],
    }));
  const user = setup(
    false,
    true,
    {
      conditions: [
        { field: "type", include: ["phone"], exclude: ["phone"] },
        { field: "receiver", include: ["1:same", "3:gone"] },
      ],
    },
    lookup,
  );
  await user.click(await screen.findByText("Policy Objects"));
  await user.click(screen.getByText("First"));
  await user.click(await screen.findByText("Retry"));
  expect(await screen.findByText(/Renamed screen/)).toBeInTheDocument();
  expect(screen.getByText(/Included and excluded/)).toBeInTheDocument();
  await user.click(button("Include receivers"));
  await user.click(button("Next"));
  await user.click(await screen.findByRole("checkbox", { name: "Second screen" }));
  await user.keyboard("{Escape}");
  await user.click(button("Save"));
  expect(writes()[0].object.conditions).toEqual([
    { field: "type", include: ["phone"], exclude: ["phone"] },
    { field: "receiver", include: ["1:same", "3:gone", "2:same"] },
  ]);
});
it("shows persisted impact, defaults to cancel and requires confirmation after stale edits", async () => {
  const user = setup(true);
  await user.click(await screen.findByText("Policy Objects"));
  expect(screen.queryByText("Delete policy")).toBeNull();
  await user.click(screen.getByText("First"));
  await user.type(screen.getByLabelText("Name"), " draft");
  await user.click(button("Delete policy"));
  expect(screen.getByRole("alertdialog")).toHaveTextContent("Global");
  expect(screen.getByRole("alertdialog")).not.toHaveTextContent("draft");
  expect(button("Cancel")).toHaveFocus();
  await user.keyboard("{Escape}");
  expect(writes()).toHaveLength(0);
  await user.click(button("Delete policy"));
  await user.click(button("Unlink and delete"));
  await screen.findByText(/newer edit/);
  expect(button("Delete policy")).toBeDisabled();
  expect(writes()).toEqual([{ action: "unlink_delete", id: "First", generation: 3 }]);
});
it("keeps unlinked deletion explicit and cancels without a write", async () => {
  const user = setup(false, false, {}, vi.fn(), false);
  await user.click(await screen.findByText("Policy Objects"));
  await user.click(screen.getByText("First"));
  await user.click(button("Delete policy"));
  await user.click(button("Cancel"));
  expect(writes()).toEqual([]);
  await user.click(button("Delete policy"));
  await user.click(button("Delete"));
  await screen.findByText("Policy deleted.");
  expect(writes()).toEqual([{ action: "delete", id: "First", generation: 3 }]);
});
it("reopens precise saved values, removes one chip and clears an inherited cap", async () => {
  const user = setup(false, true, {
    conditions: [{ field: "type", include: ["phone", "tablet"] }],
    settings: [{ key: "max_playback_bitrate", mode: "limit", kbps: 2501 }],
  });
  await user.click(await screen.findByText("Policy Objects"));
  await user.click(screen.getByText("First"));
  const input = screen.getByLabelText("Maximum playback bitrate");
  expect(input).toHaveValue("2.501");
  await user.clear(input);
  await user.click(button("Remove Include device types Tablet"));
  await user.click(button("Save"));
  expect(writes()[0].object.conditions).toEqual([{ field: "type", include: ["phone"] }]);
  expect(writes()[0].object.settings).toEqual([]);
});

it("round-trips a fully configured receiver without displacing another setting", async () => {
  const settings = [
    { key: "network", mode: "automatic" },
    { key: "decoder", mode: "reported" },
    { key: "level", mode: "override", kbps: 80000 },
    { key: "dimensions", mode: "720p" },
    { key: "vc1", mode: "enabled" },
  ];
  const additional_setting = { key: "max_playback_bitrate", mode: "limit", kbps: 2501 };
  const user = setup(false, true, { settings, additional_setting }, vi.fn(), false);
  await user.click(await screen.findByText("Policy Objects"));
  await user.click(screen.getByText("First"));
  expect(screen.getByLabelText("Maximum playback bitrate")).toHaveValue("2.501");
  await user.click(button("Save"));
  expect(writes()[0].object).toMatchObject({ settings, additional_setting });
});
