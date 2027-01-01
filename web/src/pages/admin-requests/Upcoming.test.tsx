import { QueryClient, QueryClientProvider } from "@tanstack/react-query";
import { act, cleanup, fireEvent, render, screen, waitFor } from "@testing-library/react";
import { MemoryRouter } from "react-router";
import { afterEach, expect, it, vi } from "vitest";
import { mediaRequestFromV2 } from "@/api/v2/requests";
import { V2ProblemError } from "@/api/v2/request";
import { RequestQueue } from "./RequestQueue";
import { requestQueueActions, requestQueueView } from "./requestQueueModel";

const { counts, list } = vi.hoisted(() => ({ counts: vi.fn(), list: vi.fn() }));
vi.mock("@/api/v2/adminRequests", async (original) => ({
  ...(await original<typeof import("@/api/v2/adminRequests")>()),
  getAdminRequestCountsV2: counts,
  listAdminRequestQueuePageV2: list,
}));
vi.mock("@/hooks/queries/admin/users", () => ({ useAdminUsers: () => ({ data: [] }) }));

const film = mediaRequestFromV2({
  id: "film",
  title: "The Silent Orbit",
  status: "approved",
  state: "approved",
  is_anime: false,
  provider: "tmdb",
  season_progress: [],
  outcome: "active",
  source: "direct",
  media_type: "movie",
  tmdb_id: 123,
  seasons: [],
  targets: [],
  created_at: "2026-12-30T00:00:00Z",
  updated_at: "2026-12-30T00:00:00Z",
  queue_release: {
    kind: "digital",
    waiting: true,
    eligible_on: "2027-01-08",
    as_of_day: "2026-12-30",
    days_until: 9,
  },
});
const initial = {
  needs_approval: 0,
  in_progress: 1,
  actionable: 0,
  upcoming: 1,
  done: 0,
  failed: 0,
  as_of_day: "2026-12-30",
};
function show(url: string, split = true) {
  const client = new QueryClient({ defaultOptions: { queries: { retry: false } } });
  render(
    <MemoryRouter initialEntries={[url]}>
      <QueryClientProvider client={client}>
        <RequestQueue split={split} />
      </QueryClientProvider>
    </MemoryRouter>,
  );
  return client;
}
afterEach(() => {
  cleanup();
  vi.resetAllMocks();
});

it("opens actionable on an explicit zero, links to the waiting row and keeps the cancel guard", async () => {
  counts.mockResolvedValue(initial);
  list.mockImplementation(async ({ view }) => ({ items: view === "upcoming" ? [film] : [] }));
  show("/");
  const link = await screen.findByText(/View upcoming releases/);
  expect(screen.getAllByRole("tab")).toHaveLength(5);
  expect(list.mock.calls[0]?.[0].view).toBe("actionable");
  fireEvent.click(link);
  expect(await screen.findByText(/Digital · Jan 8, 2027 · in 9 days/)).toBeVisible();
  expect(requestQueueView(film)).toBe("upcoming");
  expect(requestQueueActions(film)).toEqual(["cancel"]);
  expect(requestQueueActions({ ...film, status: "downloading" })).toEqual([]);
});

it("never sends a split filter for a legacy server, even from a saved link", async () => {
  counts.mockResolvedValue({ in_progress: 1, needs_approval: 0, failed: 0, done: 0 });
  list.mockResolvedValue({ items: [] });
  show("/?view=upcoming", false);
  await waitFor(() => expect(list).toHaveBeenCalled());
  expect(screen.getAllByRole("tab")).toHaveLength(4);
  expect(list.mock.calls.every(([filter]) => filter.view === "in_progress")).toBe(true);
});

it("drops stale pages on the server day change and hides cached rows after losing permission", async () => {
  counts.mockResolvedValue(initial);
  list.mockResolvedValue({ items: [film], nextCursor: "old" });
  const client = show("/?view=upcoming");
  await screen.findByText(/in 9 days/);
  counts.mockResolvedValue({ ...initial, as_of_day: "2026-12-31" });
  list.mockResolvedValue({
    items: [{ ...film, queue_release: { ...film.queue_release, days_until: 8 } }],
  });
  await act(async () => {
    await client.invalidateQueries();
  });
  await screen.findByText(/in 8 days/);
  expect(list.mock.lastCall?.[0].snapshot).toContain("2026-12-31");
  expect(list.mock.lastCall?.[1].cursor).toBeUndefined();
  const denied = Object.assign(new Error(), { status: 403 });
  Object.setPrototypeOf(denied, V2ProblemError.prototype);
  counts.mockRejectedValue(denied);
  await act(async () => {
    await client.invalidateQueries();
  });
  await waitFor(() => expect(screen.queryByText(/in 8 days/)).toBeNull());
});
