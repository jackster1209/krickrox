import { QueryClient, QueryClientProvider } from "@tanstack/react-query";
import { render, screen, waitFor } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { expect, it, vi } from "vitest";
import { PlaybackPolicy } from "./PlaybackPolicy";

const api = vi.hoisted(() => vi.fn());
vi.mock("@/api/client", () => ({
  captureProfileRequestContext: () => ({ profileId: "test" }),
  isCapturedProfileAuthorityActive: () => true,
}));
vi.mock("@/api/v2/request", () => ({ v2: api }));

it("saves a complete revision on the selected device and resets all local fields", async () => {
  const user = userEvent.setup();
  const rule = { network: "", hevc: "", decoder_kbps: 0, level_kbps: 0 };
  const effective = {
    ...rule,
    network: "advisory",
    network_scope: "global",
    hevc: "reported",
    decoder_scope: "upstream",
  };
  let view = {
    hevc_available: true,
    bandwidth_available: false,
    registered: true,
    effective,
    inherited: effective,
    local: { revision: 2, rule },
  };
  api.mockImplementation(async (key: string, opts: { body: typeof view.local }) => {
    if (key.startsWith("PUT"))
      view = { ...view, local: { revision: view.local.revision + 1, rule: opts.body.rule } };
    return view;
  });
  render(
    <QueryClientProvider client={new QueryClient()}>
      <PlaybackPolicy user={7} device="tv" />
    </QueryClientProvider>,
  );
  await user.click(screen.getByText("Playback policy"));
  await user.selectOptions(
    await screen.findByLabelText("HEVC decoder bitrate for original video"),
    "override",
  );
  expect(screen.queryByLabelText("Automatic bandwidth estimates")).toBeNull();
  const save = screen.getByRole("button", { name: "Save policy" });
  expect(save).toBeDisabled();
  await user.type(screen.getByLabelText("Decoder limit (kbps)"), "80000");
  await user.click(save);
  await waitFor(() =>
    expect(api).toHaveBeenCalledWith(
      "PUT /api/v2/admin/playback-policy",
      expect.objectContaining({
        query: { user_id: "7", device_id: "tv" },
        body: { revision: 2, rule: { ...rule, hevc: "override", decoder_kbps: 80000 } },
      }),
    ),
  );
  await user.click(await screen.findByRole("button", { name: "Reset to inherited values" }));
  await waitFor(() =>
    expect(api).toHaveBeenCalledWith(
      "PUT /api/v2/admin/playback-policy",
      expect.objectContaining({ body: { revision: 3, rule } }),
    ),
  );
});
