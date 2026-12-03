import { invalidMessage } from "$lib/validation";
import { readWorkspace, WorkspaceError, type Workspace } from "$lib/workspace/api";
import type { Entry, EntryKind, Result } from "$lib/planning/session.svelte";

export type CatalogHistory = {
  id: string;
  entityId: string;
  operation: string;
  revision: number;
  before: Entry | null;
  after: Entry | null;
  actor: string;
  occurredAt: string;
};

class CatalogError extends Error {
  constructor(
    readonly status: number,
    readonly code: string,
    readonly count: number,
    readonly field?: string,
    readonly reason?: string,
  ) {
    super("catalog_request_failed");
  }
}

/** Company master data: catalogue and alarm entries outside a project. */
export class CatalogSession {
  catalog = $state.raw<Entry[]>([]);
  canManage = $state(false);
  workspace = $state.raw<Workspace | null>(null);
  phase = $state<"loading" | "ready" | "signed-out" | "choose" | "denied" | "error">("loading");
  busy = $state(false);
  message = $state("");
  invalidField = $state("");
  private readonly unconfirmed = new Map<string, string>();

  private get query() {
    return "?tenant=" + encodeURIComponent(this.workspace?.tenantId ?? "");
  }

  private async request<T>(path: string, payload?: object): Promise<T> {
    const response = await fetch(path + this.query, {
      method: payload ? "POST" : "GET",
      mode: "same-origin",
      cache: "no-store",
      headers: payload ? { "Content-Type": "application/json" } : undefined,
      body: payload ? JSON.stringify(payload) : undefined,
    });
    if (!response.ok) {
      const body = await response.json().catch(() => ({}));
      throw new CatalogError(response.status, body.code, body.count, body.field, body.reason);
    }
    return response.json();
  }

  async load() {
    try {
      this.workspace = await readWorkspace();
      if (!this.workspace.tenantId) {
        this.phase = "choose";
        return;
      }
      const data = await this.request<{ catalog: Entry[]; canManage: boolean }>("/api/catalog");
      this.catalog = data.catalog;
      this.canManage = data.canManage;
      this.phase = "ready";
    } catch (error) {
      const status =
        error instanceof CatalogError || error instanceof WorkspaceError ? error.status : 0;
      if (status === 401) this.phase = "signed-out";
      else if (status === 403 || status === 404) this.phase = "denied";
      else this.phase = "error";
    }
  }

  entries(kind: EntryKind) {
    return this.catalog.filter((entry) => entry.kind === kind);
  }

  history(id: string) {
    return this.request<CatalogHistory[]>("/api/catalog/" + encodeURIComponent(id) + "/history");
  }

  async change(payload: object): Promise<Result | null> {
    if (this.busy || !this.canManage) return null;
    this.busy = true;
    this.message = "";
    this.invalidField = "";
    const key = JSON.stringify(payload);
    const operationId = this.unconfirmed.get(key) ?? crypto.randomUUID();
    this.unconfirmed.set(key, operationId);
    try {
      const result = await this.request<Result>("/api/catalog", { ...payload, operationId });
      this.unconfirmed.delete(key);
      await this.load();
      this.message = "Änderung gespeichert.";
      return result;
    } catch (error) {
      if (!(error instanceof CatalogError)) {
        this.message = "Die Änderung konnte nicht bestätigt werden. Prüfen Sie Ihre Verbindung.";
        return null;
      }
      this.invalidField = error.field ?? "";
      if (error.status < 500) this.unconfirmed.delete(key);
      if (error.code === "in_use") {
        this.message = error.count
          ? `Der Eintrag wird ${error.count}-mal verwendet. Entfernen Sie zuerst seine Zuordnungen.`
          : "Dieser Eintrag wird noch verwendet. Entfernen Sie zuerst seine Zuordnungen.";
      } else if (error.status === 409) {
        this.message =
          "Der Stand hat sich geändert. Prüfen Sie die aktuelle Version und übernehmen Sie Ihre Änderung erneut.";
        await this.load();
      } else if (error.status === 401 || error.status === 403) {
        this.message = "Für diese Änderung fehlt die Berechtigung.";
        await this.load();
      } else if (error.code === "invalid_value" && error.field) {
        this.message = invalidMessage(error.reason, "Prüfen Sie das markierte Feld.");
      } else if (error.status === 422 || error.status === 400) {
        this.message = "Die Änderung ist ungültig. Prüfen Sie Name und Zuordnungen.";
      } else this.message = "Die Änderung konnte nicht bestätigt werden.";
      return null;
    } finally {
      this.busy = false;
    }
  }
}
