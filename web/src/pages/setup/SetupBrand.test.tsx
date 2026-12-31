import { QueryClient, QueryClientProvider } from "@tanstack/react-query";
import { render, screen } from "@testing-library/react";
import { expect, it, vi } from "vitest";

import { BrandingProvider } from "@/contexts/BrandingProvider";
import { themeKeys } from "@/hooks/queries/keys";

import { SetupPage } from "./SetupFrame";

vi.mock("@/hooks/useAuth", () => ({ useAuth: () => ({ user: null, profile: null }) }));

it.each([
  [{}, "KrickRox", "/silo-wordmark-sidebar.png"],
  [{ server_name: "Silo" }, "KrickRox", "/silo-wordmark-sidebar.png"],
  [{ server_name: "Example" }, "Example", "/silo-wordmark-sidebar.png"],
  [{ server_name: "Example", wordmark_url: "/custom.svg" }, "Example", "/custom.svg"],
] as const)("shows the setup wordmark for %j", (branding, name, src) => {
  const client = new QueryClient();
  client.setQueryData(themeKeys.branding(), branding);
  render(
    <QueryClientProvider client={client}>
      <BrandingProvider>
        <SetupPage step="account">Account</SetupPage>
      </BrandingProvider>
    </QueryClientProvider>,
  );
  expect(screen.getByRole("img", { name })).toHaveAttribute("src", src);
});
