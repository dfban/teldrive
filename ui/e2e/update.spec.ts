import { expect, type Page, test } from "@playwright/test";
import { installPreferencesApi } from "./fixtures/preferences";

type UpdateStatusFixture = {
  currentVersion: string;
  latestVersion?: string;
  updateAvailable: boolean;
  canSelfUpdate: boolean;
  blockReason?: "container" | "nix" | "not_writable" | "unsupported_platform" | "dev_build";
  platform: string;
  releaseUrl?: string;
  releaseNotes?: string;
};

async function installUpdateApi(
  page: Page,
  options: {
    capabilities?: string[];
    updateStatus: UpdateStatusFixture;
    onApply?: (body: unknown) => void;
  },
) {
  await page.route(
    (url) => url.pathname.startsWith("/api/"),
    async (route) => {
      const url = new URL(route.request().url());
      const path = url.pathname;
      if (path === "/api/v1/me") {
        return route.fulfill({
          json: {
            userId: 1,
            displayName: "Admin User",
            username: "admin",
            premium: false,
            role: "owner",
            capabilities: options.capabilities ?? ["system.maintenance"],
            createdAt: "2026-04-20T08:00:00Z",
          },
        });
      }
      if (path === "/api/v1/system/update" && route.request().method() === "GET") {
        return route.fulfill({ json: options.updateStatus });
      }
      if (path === "/api/v1/system/update" && route.request().method() === "POST") {
        const body = route.request().postDataJSON();
        options.onApply?.(body);
        return route.fulfill({
          json: {
            status: "updated",
            previousVersion: options.updateStatus.currentVersion,
            targetVersion: options.updateStatus.latestVersion ?? "v2.5.0",
            restarting: false,
            releaseUrl: options.updateStatus.releaseUrl,
          },
        });
      }
      if (path === "/api/v1/files/statistics/drive") {
        return route.fulfill({ json: { totalFiles: 1, totalBytes: 1, openUploads: 0 } });
      }
      return route.fulfill({ status: 404, json: { code: "not_found", title: "not found" } });
    },
  );
  await installPreferencesApi(page);
}

test("never requests official updates in administrator settings", async ({ page }) => {
  const requests: string[] = [];
  page.on("request", req => {
    if (new URL(req.url()).pathname === "/api/v1/system/update") requests.push(req.method());
  });
  await page.setViewportSize({ width: 1280, height: 800 });
  await installUpdateApi(page, {
    updateStatus: {
      currentVersion: "v2.4.0",
      latestVersion: "v2.5.0",
      updateAvailable: true,
      canSelfUpdate: true,
      platform: "linux/amd64",
      releaseUrl: "https://github.com/tgdrive/teldrive/releases/tag/v2.5.0",
      releaseNotes: "Added cross-platform self-update.",
    },
  });
  await page.goto("/settings");
  await expect(page.getByRole("heading", { name: "Account", exact: true })).toBeVisible();
  await expect(page.getByText("New update")).toBeHidden();
  expect(requests).toEqual([]);
});
