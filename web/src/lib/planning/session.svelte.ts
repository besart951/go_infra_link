import { invalidMessage } from "$lib/validation";
import { readWorkspace, type Workspace, type Project } from "$lib/workspace/api";
import type { EditorRow } from "$lib/editor/session.svelte";

import type { CatalogMetadata } from "./catalog";

export const nodeLabels = {
  building: "Gebäude",
  cabinet: "Schaltschrank",
  controller: "SPS-Controller",
  system: "SPS-System",
};
export const entryLabels = {
  system_part: "Anlagenteil",
  system_type: "Anlagentyp",
  state_text: "Zustandstext",
  unit: "Einheit",
  alarm_type: "Alarmtyp",
  device_type: "Apparat",
  alarm_field: "Alarmfeld",
  alarm_definition: "Alarmdefinition",
  notification_class: "Meldeklasse",
};
export type NodeKind = keyof typeof nodeLabels;
export type EntryKind = keyof typeof entryLabels;
export type StructureDetails = {
  code?: string;
  buildingGroup?: number;
  number?: string;
  gaDevice?: string;
  description?: string;
  location?: string;
  subnet?: string;
  gateway?: string;
  vlan?: string;
  documentName?: string;
};
export type Facility = {
  id: string;
  parentId: string;
  kind: NodeKind;
  name: string;
  address: string;
  revision: number;
  direct: boolean;
  details?: StructureDetails;
  systemTypeId: string;
};
export type Entry = {
  id: string;
  parentId: string;
  kind: EntryKind;
  name: string;
  notificationId: string;
  metadata?: CatalogMetadata;
  code: string;
  numberMin: number;
  numberMax: number;
  revision: number;
};
export type Assignment = {
  deviceId: string;
  systemId: string;
  alarmId: string;
  revision: number;
};
export type Template = {
  id: string;
  name: string;
  version: number;
  sourceId?: string;
  sourceVersion?: number;
};
export type Planning = {
  project?: { name: string; revision: number; canManage: boolean };
  deviceLinks?: {
    deviceId: string;
    projectId: string;
    name: string;
    direct: boolean;
    inherited: boolean;
  }[];
  nodes: Facility[];
  catalog: Entry[];
  assignments: Assignment[];
  templates: Template[];
  canManageCatalog: boolean;
};
export type History = {
  id: string;
  entityId: string;
  kind: string;
  action: string;
  revision: number;
  before: unknown;
  after: unknown;
  actor: string;
  at: string;
};
export type Result = { id: string; revision: number };
class PlanningError extends Error {
  constructor(
    readonly status: number,
    readonly code: string,
    readonly count: number,
    readonly field?: string,
    readonly reason?: string,
  ) {
    super("planning_request_failed");
  }
}
async function request<T>(path: string, payload?: object): Promise<T> {
  const response = await fetch(path, {
    method: payload ? "POST" : "GET",
    mode: "same-origin",
    cache: "no-store",
    headers: payload ? { "Content-Type": "application/json" } : undefined,
    body: payload ? JSON.stringify(payload) : undefined,
  });
  if (!response.ok) {
    const body = await response.json().catch(() => ({}));
    throw new PlanningError(response.status, body.code, body.count, body.field, body.reason);
  }
  return response.json();
}

export class PlanningSession {
  data = $state.raw<Planning>({
    nodes: [],
    catalog: [],
    assignments: [],
    templates: [],
    canManageCatalog: false,
  });
  history = $state.raw<History[]>([]);
  rows = $state.raw<EditorRow[]>([]);
  workspace = $state.raw<Workspace | null>(null);
  project = $state.raw<Project | null>(null);
  canWrite = $state(false);
  phase = $state<"loading" | "ready" | "denied" | "error">("loading");
  busy = $state(false);
  message = $state("");
  invalidField = $state("");
  invalidReason = $state("");
  private loads = 0;
  private path: string;
  private readonly unconfirmed = new Map<string, string>();
  constructor(readonly id: string) {
    this.path = "/api/projects/" + encodeURIComponent(id);
  }
  /** Loads the project; a quiet reload after a remote change keeps the page on a passing network error. */
  async load(quiet = false) {
    // Only the newest load counts, so a slow background reload cannot undo a fresh save.
    const current = ++this.loads;
    try {
      const [workspace, data, snapshot, history] = await Promise.all([
        readWorkspace(),
        request<Planning>(this.path + "/planning"),
        request<{ rows: EditorRow[]; canWrite: boolean }>(this.path + "/snapshot"),
        request<History[]>(this.path + "/history"),
      ]);
      if (current !== this.loads) return;
      const project = workspace.projects.find((item) => item.id === this.id);
      if (!project) throw new PlanningError(403, "access_denied", 0);
      this.workspace = workspace;
      this.project = project;
      this.rows = snapshot.rows;
      this.canWrite = snapshot.canWrite;
      this.data = data;
      this.history = history;
      this.phase = "ready";
    } catch (error) {
      if (current !== this.loads) return;
      const denied = error instanceof PlanningError && [401, 403, 404].includes(error.status);
      if (quiet && !denied) return;
      this.phase = denied ? "denied" : "error";
      this.project = null;
      this.canWrite = false;
    }
  }
  async change(payload: object, route = "planning"): Promise<Result | null> {
    if (this.busy || !this.canWrite) return null;
    this.busy = true;
    this.message = "";
    this.invalidField = "";
    const key = route + "/" + JSON.stringify(payload);
    const operationId =
      this.unconfirmed.get(key) ??
      ("operationId" in payload && typeof payload.operationId === "string"
        ? payload.operationId
        : crypto.randomUUID());
    this.unconfirmed.set(key, operationId);
    try {
      const result = await request<Result>(this.path + "/" + route, { ...payload, operationId });
      this.unconfirmed.delete(key);
      await this.load();
      this.message = "Änderung gespeichert.";
      return result;
    } catch (error) {
      if (error instanceof PlanningError) {
        this.invalidField = error.field ?? "";
        this.invalidReason = error.reason ?? "";
        if (error.status < 500) this.unconfirmed.delete(key);
        if (error.code === "in_use" || error.code === "referenced") {
          this.message = error.count
            ? `Der Eintrag wird ${error.count}-mal verwendet. Entfernen Sie zuerst seine Zuordnungen.`
            : "Dieser Eintrag wird noch verwendet. Entfernen Sie zuerst seine Zuordnungen.";
        } else if (error.status === 409) {
          this.message =
            "Der Stand hat sich geändert. Prüfen Sie die aktuelle Version und übernehmen Sie Ihre Änderung erneut.";
          await this.load();
        } else if (error.status === 403 || error.status === 401) {
          this.message = "Für diese Änderung fehlt die Berechtigung.";
          await this.load();
        } else if (error.code === "invalid_value" && error.field) {
          this.message = invalidMessage(error.reason, "Prüfen Sie das markierte Feld.");
        } else if (error.status === 422 || error.status === 400) {
          this.message =
            "Die Änderung ist ungültig. Prüfen Sie Name, übergeordneten Eintrag und Zuordnungen.";
        } else this.message = "Die Änderung konnte nicht bestätigt werden.";
      } else
        this.message = "Die Änderung konnte nicht bestätigt werden. Prüfen Sie Ihre Verbindung.";
      return null;
    } finally {
      this.busy = false;
    }
  }
}
