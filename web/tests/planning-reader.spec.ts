import { expect, test } from "@playwright/test";

test("liest Controller-Netzwerkdaten über den Direktlink mit reinem Lesezugriff", async ({
  page,
}) => {
  const project = { id: "projekt", name: "Lüftungszentrale", role: "reader", canWrite: false };
  await page.route("**/api/workspace", (r) =>
    r.fulfill({
      json: {
        tenantId: "firma",
        tenants: [{ id: "firma", name: "Planungsbüro" }],
        projects: [project],
        projectId: project.id,
        email: "leser@example.test",
      },
    }),
  );
  const base = "**/api/projects/projekt/";
  await page.route(base + "snapshot", (r) =>
    r.fulfill({ json: { cursor: 0, canWrite: false, rows: [] } }),
  );
  await page.route(base + "history", (r) => r.fulfill({ json: [] }));
  await page.route(base + "planning", (r) =>
    r.fulfill({
      json: {
        canManageCatalog: false,
        assignments: [],
        catalog: [],
        templates: [],
        nodes: [
          {
            id: "ddc",
            parentId: "",
            kind: "controller",
            name: "DDC Keller",
            address: "192.0.2.100",
            details: { subnet: "255.255.255.128", gateway: "192.0.2.1", vlan: "42" },
            systemTypeId: "",
            revision: 1,
            direct: true,
          },
        ],
      },
    }),
  );
  await page.goto("/planung?project=projekt&anlage=ddc");
  const details = page.getByRole("region", { name: "Netzwerkdaten" });
  await expect(details.getByText("IP-Adresse", { exact: true })).toBeVisible();
  for (const value of ["192.0.2.100", "255.255.255.128", "192.0.2.1", "42"])
    await expect(details.getByText(value, { exact: true })).toBeVisible();
  await expect(page.getByRole("button", { name: "DDC Keller bearbeiten" })).toHaveCount(0);
});
