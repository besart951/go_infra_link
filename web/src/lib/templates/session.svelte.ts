import { readWorkspace, WorkspaceError, type Workspace } from "$lib/workspace/api";
import type { Entry, Result } from "$lib/planning/session.svelte";

export type TemplateVersion = { version: number; actor: string; createdAt: string };
export type CompanyTemplate = {
  id: string;
  name: string;
  apparatIds: string[];
  activeVersion: number;
  revision: number;
  usage: number;
  versions: TemplateVersion[];
};
export type TemplateObject = Record<string, string | undefined>;
export type TemplateBody = {
  device: Record<string, string | undefined>;
  childIds?: string[];
  children: TemplateObject[];
};

class TemplateError extends Error {
  constructor(
    readonly status: number,
    readonly code: string,
    readonly count: number,
    readonly field?: string,
  ) {
    super("template_request_failed");
  }
}

/** Company object data: versioned device templates outside a project. */
export class TemplatesSession {
  templates = $state.raw<CompanyTemplate[]>([]);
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
      throw new TemplateError(response.status, body.code, body.count, body.field);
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
      const [templates, catalog] = await Promise.all([
        this.request<{ templates: CompanyTemplate[]; canManage: boolean }>("/api/templates"),
        this.request<{ catalog: Entry[] }>("/api/catalog"),
      ]);
      this.templates = templates.templates;
      this.canManage = templates.canManage;
      this.catalog = catalog.catalog;
      this.phase = "ready";
    } catch (error) {
      const status =
        error instanceof TemplateError || error instanceof WorkspaceError ? error.status : 0;
      if (status === 401) this.phase = "signed-out";
      else if (status === 403 || status === 404) this.phase = "denied";
      else this.phase = "error";
    }
  }

  body(id: string, version: number) {
    return this.request<TemplateBody>(
      "/api/templates/" + encodeURIComponent(id) + "/versions/" + version,
    );
  }

  name(id: string) {
    return this.catalog.find((entry) => entry.id === id)?.name ?? "Nicht verfügbar";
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
      const result = await this.request<Result>("/api/templates", { ...payload, operationId });
      this.unconfirmed.delete(key);
      await this.load();
      this.message = "Änderung gespeichert.";
      return result;
    } catch (error) {
      if (!(error instanceof TemplateError)) {
        this.message = "Die Änderung konnte nicht bestätigt werden. Prüfen Sie Ihre Verbindung.";
        return null;
      }
      this.invalidField = error.field ?? "";
      if (error.status < 500) this.unconfirmed.delete(key);
      if (error.code === "in_use")
        this.message = `Die Vorlage wird in ${error.count} Projekt${error.count === 1 ? "" : "en"} verwendet.`;
      else if (error.status === 409) {
        this.message = "Die Vorlage wurde inzwischen geändert. Prüfen Sie die aktuelle Version.";
        await this.load();
      } else if (error.status === 401 || error.status === 403)
        this.message = "Für diese Änderung fehlt die Berechtigung.";
      else if (error.field === "name") this.message = "Dieser Name ist leer oder bereits vergeben.";
      else if (error.code === "invalid_value")
        this.message = "Prüfen Sie die BACnet-Objekte und Angaben der Vorlage.";
      else this.message = "Die Änderung konnte nicht bestätigt werden.";
      return null;
    } finally {
      this.busy = false;
    }
  }
}
