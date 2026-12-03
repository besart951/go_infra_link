import type { PresencePerson } from "$lib/workspace/presence";
import { invalidMessage, plainText } from "$lib/validation";
import { editorDraftGeneration, readEditorDraft, writeEditorDraft } from "./draft-storage";
import type { Planning, Template } from "$lib/planning/session.svelte";
import { validation, type EditorRow, type Field, type Kind, type Values } from "./model";

export type { EditorRow, Field, Kind } from "./model";

export type EditorLink = { deviceId: string; pointId: string; field: string };

export function editorLink(params: URLSearchParams): EditorLink | null {
  const deviceId = params.get("geraet") ?? "";
  const pointId = params.get("objekt") ?? "";
  const isID = /^[0-9a-f]{8}(?:-[0-9a-f]{4}){3}-[0-9a-f]{12}$/;
  if (!isID.test(deviceId) || (pointId && !isID.test(pointId))) return null;
  return { deviceId, pointId, field: params.get("feld") ?? "" };
}
export { columns, objectTypes, validation } from "./model";

type Snapshot = {
  cursor: number;
  rows: EditorRow[];
  canWrite: boolean;
  total: number;
  references?: EditorRow[];
  draftScope?: string;
};
type View = { system: string; query: string; page: number; sort: string };
type RowPage = { page: number; total: number; ids: string[] };
const pageSize = 100;
const retainLimit = 40;
type Change = { cursor: number; row: EditorRow };
type LocalDraft = {
  base: { revision: number; values: Values | null };
  values: Values;
  delete: boolean;
};
type NewDraft = {
  draftId: string;
  kind: Kind;
  parentId: string;
  values: Values;
  systemId?: string;
  templateSource?: { id: string; version: number; index: number };
};
type Batch = {
  operationId: string;
  rows: {
    id: string;
    expectedRevision: number;
    values: Values;
    delete: boolean;
    reconcile?: boolean;
  }[];
  creates: NewDraft[];
};
type StoredEditorDraft = {
  rows: Batch["rows"];
  creates: Batch["creates"];
  attempt: Batch | null;
};

export type TemplateBody = { device: Values; children: Values[]; childIds?: string[] };

export class ProjectSession {
  rows = $state.raw<EditorRow[]>([]);
  page = $state.raw<RowPage>({ page: 0, total: 0, ids: [] });
  childPages = $state.raw<Record<string, RowPage>>({});
  references = $state.raw<Record<string, EditorRow[]>>({});
  expanded = $state.raw<string[]>([]);
  childErrors = $state.raw<Record<string, string>>({});
  detailsReady = $state(false);
  private includeDetails = false;
  private view: View;
  private liveRefresh?: ReturnType<typeof setTimeout>;
  private childRequests = new Map<string, AbortController>();
  private deletedRevisions: Record<string, number> = {};
  canWrite = $state(false);
  planning = $state.raw<Pick<Planning, "nodes" | "catalog" | "assignments" | "templates">>({
    nodes: [],
    catalog: [],
    assignments: [],
    templates: [],
  });
  private drafts = $state.raw<Record<string, LocalDraft>>({});
  private creates = $state.raw<NewDraft[]>([]);
  private attempt = $state.raw<Batch | null>(null);
  private serverConflict = $state("");
  conflictId = $derived(
    this.serverConflict || this.rows.find((row) => this.conflicts(row))?.id || "",
  );
  unavailable = $derived(
    Object.keys(this.drafts).filter((id) => !this.rows.some((row) => row.id === id)).length +
      this.creates.filter((item) => !this.canPlace(item)).length,
  );
  private storageScope = "";
  private storageGeneration = editorDraftGeneration();
  private storageReady = $state(false);
  storageFailed = $state(false);
  error = $state<{ rowId: string; field: string; alarmFieldId?: string; message: string } | null>(
    null,
  );
  pending = $state(false);
  message = $state("");
  count = $derived(Object.keys(this.drafts).length + this.creates.length);
  locked = $derived(this.pending || !!this.attempt);
  displayed = $derived([
    ...this.rows,
    ...this.creates
      .filter((item) => this.canPlace(item))
      .map((item): EditorRow => ({
        id: item.draftId,
        kind: item.kind,
        parentId: item.parentId,
        revision: 0,
        values: item.values,
      })),
  ]);
  focusedRow = $state("");
  linked = $state.raw<EditorLink | null>(null);
  linkedRow = $derived.by(() => {
    const link = this.linked;
    if (!link || !this.rows.some((row) => row.id === link.deviceId && row.kind === "device"))
      return;
    return this.rows.find((row) =>
      link.pointId
        ? row.id === link.pointId && row.kind === "bacnet" && row.parentId === link.deviceId
        : row.id === link.deviceId && row.kind === "device",
    );
  });
  presence = $state(0);
  /** People with a live connection, each with where they work. */
  people = $state.raw<PresencePerson[]>([]);
  private location = "";
  private reported: string | null = null;
  status = $state<"loading" | "connecting" | "live" | "offline" | "denied">("loading");
  private cursor: number | null = null;
  private stream?: EventSource;
  private life = new AbortController();
  private retry?: ReturnType<typeof setTimeout>;
  private backoff = 500;
  private generation = 0;
  private readonly path: string;

  constructor(
    projectId: string,
    initialSystem: string,
    initialQuery: string,
    private readonly onAccessChange: () => Promise<void>,
    link: EditorLink | null = null,
  ) {
    this.view = { system: initialSystem, page: 0, query: initialQuery, sort: "designation" };
    this.path = "/api/projects/" + encodeURIComponent(projectId);
    this.linked = link;
  }

  close() {
    this.persist();
    this.life.abort();
    this.generation++;
    this.stream?.close();
    clearTimeout(this.retry);
    clearTimeout(this.liveRefresh);
    for (const controller of this.childRequests.values()) controller.abort();
  }

  async connect(snapshot = this.cursor === null): Promise<void> {
    if (this.life.signal.aborted) return;
    const generation = ++this.generation;
    this.stream?.close();
    clearTimeout(this.retry);
    try {
      if (snapshot) {
        const response = await fetch(this.path + "/editor/devices?" + this.viewQuery(), {
          cache: "no-store",
          signal: this.life.signal,
        });
        if (generation !== this.generation) return;
        if ([401, 403, 404].includes(response.status)) return this.deny();
        if (!response.ok) throw new Error("snapshot_unavailable");
        const data: Snapshot = await response.json();
        if (generation !== this.generation) return;
        this.restoreLocalDraft(data.draftScope);
        if (data.total > 0 && !data.rows.length && this.view.page > 0) {
          this.view = { ...this.view, page: Math.floor((data.total - 1) / pageSize) };
          return this.connect(true);
        }
        const draftIDs = [
          ...new Set([
            ...Object.keys(this.drafts),
            ...(this.linked ? [this.linked.deviceId, this.linked.pointId].filter(Boolean) : []),
            ...(this.focusedRow && !this.focusedRow.startsWith("draft-") ? [this.focusedRow] : []),
            ...this.creates
              .map((item) => item.parentId)
              .filter((id) => id && !id.startsWith("draft-")),
          ]),
        ];
        const retained = await this.retain(draftIDs);
        if (generation !== this.generation) return;
        const latestIDs = data.rows.map((row) => row.id);
        const orderedIDs =
          (this.count || this.focusedRow) && this.view.page === this.page.page
            ? [
                ...this.page.ids.filter((id) => latestIDs.includes(id)),
                ...latestIDs.filter((id) => !this.page.ids.includes(id)),
              ]
            : latestIDs;
        const byID = Object.fromEntries(data.rows.map((row) => [row.id, row]));
        const refreshRows = new Map(orderedIDs.map((id) => [id, byID[id]]));
        for (const row of retained) refreshRows.set(row.id, row);
        for (const row of this.rows) {
          if (
            row.kind === "bacnet" &&
            !draftIDs.includes(row.id) &&
            refreshRows.has(row.parentId) &&
            this.childPages[row.parentId]?.ids.includes(row.id)
          )
            refreshRows.set(row.id, row);
        }
        this.rows = [...refreshRows.values()];
        this.detailsReady = this.includeDetails;
        this.storageReady = !!this.storageScope;
        this.page = { page: this.view.page, total: data.total, ids: orderedIDs };
        const previousChildPages = this.childPages;
        for (const controller of this.childRequests.values()) controller.abort();
        this.expanded = this.expanded.filter(
          (id) => id.startsWith("draft-") || refreshRows.has(id),
        );
        this.childPages = Object.fromEntries(
          Object.entries(previousChildPages).filter(([id]) => this.expanded.includes(id)),
        );
        for (const id of this.expanded) {
          if (!id.startsWith("draft-")) void this.loadChildren(id, previousChildPages[id]?.page);
        }
        this.canWrite = data.canWrite;
        this.cursor = data.cursor;
        void this.refreshOptions();
      }
      this.status = "connecting";
      const source = new EventSource(this.path + "/events?after=" + this.cursor);
      this.stream = source;
      source.addEventListener("change", (event) => {
        if (generation !== this.generation || this.cursor === null) return;
        const change: Change = JSON.parse(event.data);
        if (change.cursor <= this.cursor) return;
        if (change.cursor !== this.cursor + 1) {
          void this.connect(true);
          return;
        }
        const row = change.row;
        const known = this.rows.some((item) => item.id === row.id);
        if (known) this.apply(row);
        const deleted = row.values["@deleted"] === "true";
        if (
          (row.kind === "device" && ((!known && row.revision === 1) || deleted)) ||
          !!this.view.query
        ) {
          clearTimeout(this.liveRefresh);
          this.liveRefresh = setTimeout(() => void this.connect(true), 200);
        }
        if (row.kind === "bacnet" && this.expanded.includes(row.parentId) && (!known || deleted)) {
          void this.loadChildren(row.parentId, this.childPages[row.parentId]?.page);
        }
        this.cursor = change.cursor;
      });
      source.addEventListener("presence", (event) => {
        if (generation !== this.generation) return;
        const data = JSON.parse(event.data);
        this.presence = data.count;
        this.people = data.people ?? [];
        const changed = this.canWrite !== data.canWrite;
        this.canWrite = data.canWrite;
        if (changed) void this.onAccessChange();
        this.status = "live";
        this.backoff = 500;
        void this.report();
      });
      source.addEventListener("reset", () => {
        if (generation === this.generation) void this.connect(true);
      });
      source.addEventListener("revoked", () => {
        if (generation === this.generation) void this.connect(true);
      });
      source.onerror = () => {
        if (generation !== this.generation) return;
        // Recheck permissions if the server rejected the connection before sending SSE headers.
        this.schedule(source.readyState === EventSource.CLOSED);
      };
    } catch {
      if (generation === this.generation) this.schedule(true);
    }
  }

  private schedule(snapshot: boolean) {
    this.generation++;
    this.stream?.close();
    this.status = "offline";
    this.presence = 0;
    this.people = [];
    this.reported = null;
    clearTimeout(this.retry);
    this.retry = setTimeout(
      () => void this.connect(snapshot || this.cursor === null),
      this.backoff,
    );
    this.backoff = Math.min(this.backoff * 2, 8000);
  }

  offline() {
    if (!this.life.signal.aborted && this.status !== "denied") this.schedule(false);
  }

  private deny() {
    this.persist();
    this.storageReady = false;
    if (this.cursor !== null) void this.onAccessChange();
    this.rows = [];
    this.page = { page: 0, total: 0, ids: [] };
    this.expanded = [];
    this.childPages = {};
    this.childErrors = {};
    this.references = {};
    this.deletedRevisions = {};
    for (const controller of this.childRequests.values()) controller.abort();
    this.drafts = {};
    this.creates = [];
    this.attempt = null;
    this.planning = { nodes: [], catalog: [], assignments: [], templates: [] };
    this.canWrite = false;
    this.presence = 0;
    this.people = [];
    this.reported = null;
    this.status = "denied";
    this.cursor = null;
  }

  private apply(row: EditorRow) {
    const current = this.rows.find((item) => item.id === row.id);
    if ((this.deletedRevisions[row.id] ?? 0) >= row.revision) return;
    if (row.values["@deleted"] === "true") {
      this.deletedRevisions[row.id] = row.revision;
      if (current && row.revision > current.revision)
        this.rows = this.rows.filter((item) => item.id !== row.id);
    } else if (!current) this.rows = [...this.rows, row];
    else if (row.revision > current.revision)
      this.rows = this.rows.map((item) => (item.id === row.id ? row : item));
  }

  private viewQuery() {
    return new URLSearchParams({
      q: this.view.query,
      system: this.view.system,
      offset: String(this.view.page * pageSize),
      fields: this.includeDetails ? "full" : "summary",
      sort: this.view.sort,
    });
  }

  async loadDeviceDetails() {
    if (this.detailsReady) return;
    this.includeDetails = true;
    await this.connect(true);
  }

  selectView(system: string, query: string, page = 0, sort = this.view.sort) {
    if (
      system === this.view.system &&
      query === this.view.query &&
      page === this.view.page &&
      sort === this.view.sort
    )
      return;
    this.linked = null;
    this.view = { system, query, page, sort };
    clearTimeout(this.liveRefresh);
    void this.connect(true);
  }

  async toggleChildren(id: string) {
    if (this.expanded.includes(id)) {
      this.childRequests.get(id)?.abort();
      this.expanded = this.expanded.filter((value) => value !== id);
      return;
    }
    this.expanded = [...this.expanded, id];
    if (!id.startsWith("draft-")) await this.loadChildren(id);
  }

  async loadChildren(id: string, page = this.childPages[id]?.page ?? 0) {
    this.childRequests.get(id)?.abort();
    const controller = new AbortController();
    this.childRequests.set(id, controller);
    const signal = AbortSignal.any([controller.signal, this.life.signal]);
    if (this.childErrors[id]) this.childErrors = { ...this.childErrors, [id]: "" };
    try {
      const response = await fetch(
        this.path +
          "/editor/devices/" +
          encodeURIComponent(id) +
          "/bacnet?offset=" +
          page * pageSize,
        { cache: "no-store", signal },
      );
      if (!response.ok) throw new Error("bacnet_unavailable");
      const data: Snapshot = await response.json();
      if (signal.aborted || !this.expanded.includes(id)) return;
      if (data.total > 0 && !data.rows.length && page > 0) {
        await this.loadChildren(id, Math.floor((data.total - 1) / pageSize));
        return;
      }
      for (const row of data.rows) this.apply(row);
      this.references = { ...this.references, [id]: data.references ?? [] };
      this.childPages = {
        ...this.childPages,
        [id]: { page, total: data.total, ids: data.rows.map((row) => row.id) },
      };
    } catch {
      if (!signal.aborted)
        this.childErrors = {
          ...this.childErrors,
          [id]: "BACnet-Objekte konnten nicht geladen werden.",
        };
    } finally {
      if (this.childRequests.get(id) === controller) this.childRequests.delete(id);
    }
  }

  private async retain(ids: string[]) {
    const rows: EditorRow[] = [];
    for (let i = 0; i < ids.length; i += retainLimit) {
      const params = new URLSearchParams(ids.slice(i, i + retainLimit).map((id) => ["id", id]));
      const response = await fetch(this.path + "/editor/drafts?" + params, {
        cache: "no-store",
        signal: this.life.signal,
      });
      if (!response.ok) throw new Error("draft_reconciliation_unavailable");
      rows.push(...(await response.json()));
    }
    return rows;
  }

  async refreshOptions() {
    const generation = this.generation;
    try {
      const response = await fetch(this.path + "/planning", {
        cache: "no-store",
        signal: this.life.signal,
      });
      if (!response.ok) return;
      const data: Planning = await response.json();
      if (generation === this.generation && this.status !== "denied") this.planning = data;
    } catch {
      // The next snapshot retries the catalogue and assignment read.
    }
  }

  referenceChoices(parentId: string, excluded: string) {
    const resolved = new Set<string>();
    return [...this.displayed, ...(this.references[parentId] ?? [])]
      .filter((row) => {
        if (
          row.kind !== "bacnet" ||
          row.parentId !== parentId ||
          row.id === excluded ||
          resolved.has(row.id) ||
          this.deleted(row) ||
          ((this.deletedRevisions[row.id] ?? 0) >= row.revision && row.revision > 0)
        )
          return false;
        resolved.add(row.id);
        return true;
      })
      .map((row) => ({
        id: row.id,
        name: [
          this.value(row, "fixedText"),
          this.value(row, "softwareType"),
          this.value(row, "softwareNumber"),
        ]
          .filter(Boolean)
          .join(" · "),
      }));
  }

  /** Current device sort; a leading "-" sorts descending. */
  sortKey = $state("designation");

  sortBy(field: string) {
    const next = this.sortKey === field ? "-" + field : field;
    this.sortKey = next;
    this.selectView(this.view.system, this.view.query, 0, next);
  }

  /** SPS system the device is assigned to in this project. */
  systemOf(row: EditorRow) {
    const id = this.planning.assignments.find((item) => item.deviceId === row.id)?.systemId ?? "";
    return this.planning.nodes.find((node) => node.id === id);
  }

  /**
   * The designation formed like the original InfraLink: building code and
   * group, four-digit SPS system number, GA device, then system part,
   * apparat and two-digit number. Empty while a part is missing.
   */
  /** Tells others which device this person works on; "" means the list. */
  locate(deviceId: string) {
    this.location = deviceId ? "device:" + deviceId : "";
    void this.report();
  }

  private async report() {
    const location = this.location;
    if (this.status !== "live" || this.reported === location || this.life.signal.aborted) return;
    this.reported = location;
    try {
      const response = await fetch(this.path + "/presence", {
        method: "POST",
        mode: "same-origin",
        signal: this.life.signal,
        headers: { "Content-Type": "application/json" },
        body: JSON.stringify({ location }),
      });
      if (!response.ok) throw new Error("presence_failed");
    } catch {
      // A lost report is sent again with the next presence event.
      if (this.reported === location) this.reported = null;
    }
  }

  designation(row: EditorRow) {
    if (row.kind !== "device") return "";
    const systemId =
      this.systemOf(row)?.id ??
      this.creates.find((item) => item.draftId === row.id)?.systemId ??
      "";
    return this.designationFor(
      systemId,
      this.value(row, "systemPartId"),
      this.value(row, "apparatId"),
      this.value(row, "number"),
    );
  }

  designationFor(systemId: string, partId: string, apparatId: string, number: string) {
    const node = (id = "") => this.planning.nodes.find((item) => item.id === id);
    const system = node(systemId);
    const controller = node(system?.parentId);
    const building = node(node(controller?.parentId)?.parentId);
    const code = (id: string) => this.planning.catalog.find((entry) => entry.id === id)?.code ?? "";
    const part = code(partId);
    const apparat = code(apparatId);
    const systemNumber = system?.details?.number ?? "";
    if (
      !building?.details?.code ||
      !/^[0-9]+$/.test(systemNumber) ||
      !controller?.details?.gaDevice ||
      !part ||
      !apparat ||
      !/^[0-9]+$/.test(number)
    )
      return "";
    return [
      building.details.code,
      String(building.details.buildingGroup ?? ""),
      systemNumber.padStart(4, "0"),
      controller.details.gaDevice,
      part + apparat + number.padStart(2, "0"),
    ]
      .filter(Boolean)
      .join("_");
  }

  value(row: EditorRow, field: Field) {
    return this.drafts[row.id]?.values[field] ?? row.values[field] ?? "";
  }

  has(row: EditorRow, field?: Field) {
    const draft = this.drafts[row.id];
    if (row.revision === 0) return true;
    return draft && (field ? field in draft.values : true);
  }

  deleted(row: EditorRow) {
    return !!this.drafts[row.id]?.delete;
  }

  conflicts(row: EditorRow) {
    const draft = this.drafts[row.id];
    if (!draft) return false;
    const latest = this.rows.find((item) => item.id === row.id);
    return (
      !latest ||
      this.serverConflict === row.id ||
      (latest.revision !== draft.base.revision &&
        (draft.delete ||
          (draft.base.values !== null &&
            Object.entries(draft.values).some(([field, value]) => {
              const key = field as Field;
              return (
                latest.values[key] !== draft.base.values?.[key] && latest.values[key] !== value
              );
            }))))
    );
  }

  stage(row: EditorRow, field: Field, value: string) {
    if (!this.canWrite || this.locked || this.drafts[row.id]?.delete) return;
    if (field === "fixedText") value = plainText(value);
    const changes: Values = { [field]: value };
    if (field === "systemPartId" && this.value(row, "apparatId")) {
      const entry = this.planning.catalog.find((item) => item.id === this.value(row, "apparatId"));
      if (entry?.parentId && entry.parentId !== value) changes.apparatId = "";
    }
    if (row.revision === 0) {
      this.creates = this.creates.map((item) =>
        item.draftId === row.id ? { ...item, values: { ...item.values, ...changes } } : item,
      );
    } else {
      const draft = this.drafts[row.id] ?? { base: row, values: {}, delete: false };
      const values = { ...draft.values, ...changes };
      for (const key of Object.keys(changes) as Field[]) {
        if (changes[key] === (row.values[key] ?? "")) delete values[key];
      }
      if (Object.keys(values).length === 0 && !draft.delete) this.reset(row);
      else this.drafts = { ...this.drafts, [row.id]: { ...draft, values } };
    }
    this.error = null;
    this.message = "";
  }

  add(kind: Kind, parentId: string, values: Values, system?: string) {
    if (!this.canWrite || this.locked) return "";
    const draftId = "draft-" + crypto.randomUUID();
    const systemId =
      system ?? (kind === "device" && this.view.system !== "unassigned" ? this.view.system : "");
    this.creates = [
      ...this.creates,
      { draftId, kind, parentId, values, ...(systemId && { systemId }) },
    ];
    this.message = "";
    return draftId;
  }

  remove(row: EditorRow) {
    if (!this.canWrite || this.locked) return;
    if (row.revision === 0) this.reset(row);
    else {
      // A device is deleted together with its BACnet objects when the draft is saved,
      // so drafts and new objects below it are dropped.
      const draft = this.drafts[row.id];
      const next = { ...this.drafts };
      if (row.kind === "device") {
        for (const child of this.rows) if (child.parentId === row.id) delete next[child.id];
        this.creates = this.creates.filter((item) => item.parentId !== row.id);
      }
      next[row.id] = { base: draft?.base ?? row, values: {}, delete: true };
      this.drafts = next;
    }
  }

  reset(row: EditorRow, field?: Field) {
    if (this.locked) return;
    if (this.error?.rowId === row.id) this.error = null;
    if (row.revision === 0) {
      if (field) this.stage(row, field, "");
      else {
        this.creates = this.creates.filter(
          (item) => item.draftId !== row.id && item.parentId !== row.id,
        );
        this.expanded = this.expanded.filter((item) => item !== row.id);
      }
      return;
    }
    const draft = this.drafts[row.id];
    if (!draft) return;
    const next = { ...this.drafts };
    if (field) {
      const values = { ...draft.values };
      delete values[field];
      next[row.id] = { ...draft, values };
      if (Object.keys(values).length === 0 && !draft.delete) delete next[row.id];
    } else delete next[row.id];
    this.drafts = next;
    if (!next[row.id] && this.serverConflict === row.id) this.serverConflict = "";
  }

  /** Sets one field to the same value on several rows, as one set of drafts. */
  stageMany(rows: EditorRow[], field: Field, value: string) {
    for (const row of rows) this.stage(row, field, value);
  }

  /** The pending changes, for the review list: changed fields with before and after. */
  pendingChanges() {
    const out: {
      row: EditorRow;
      created: boolean;
      deleted: boolean;
      fields: { field: Field; before: string; after: string }[];
    }[] = [];
    for (const [id, draft] of Object.entries(this.drafts)) {
      const row = this.rows.find((item) => item.id === id) ?? {
        // A draft whose row is no longer visible still blocks saving; the review shows it.
        id,
        kind: "device" as const,
        parentId: "",
        revision: draft.base.revision,
        values: draft.base.values ?? {},
        unavailable: true,
      };
      out.push({
        row,
        created: false,
        deleted: draft.delete,
        fields: (Object.keys(draft.values) as Field[]).map((field) => ({
          field,
          before: row.values[field] ?? "",
          after: draft.values[field] ?? "",
        })),
      });
    }
    for (const item of this.creates) {
      const row = this.displayed.find((entry) => entry.id === item.draftId);
      if (!row) continue;
      out.push({
        row,
        created: true,
        deleted: false,
        fields: (Object.keys(item.values) as Field[])
          .filter((field) => item.values[field])
          .map((field) => ({ field, before: "", after: item.values[field] ?? "" })),
      });
    }
    return out;
  }

  /** Settles one conflicting field: keep the server value or keep my draft. */
  resolveField(row: EditorRow, field: Field, keep: "server" | "local") {
    const draft = this.drafts[row.id];
    const latest = this.rows.find((item) => item.id === row.id);
    if (!draft || !latest || !draft.base.values || this.locked) return;
    if (keep === "server") {
      this.reset(row, field);
      const rest = this.drafts[row.id];
      // With no conflicting field left, the remaining draft builds on the latest revision.
      if (
        rest?.base.values &&
        !Object.keys(rest.values).some(
          (key) =>
            latest.values[key as Field] !== rest.base.values?.[key as Field] &&
            latest.values[key as Field] !== rest.values[key as Field],
        )
      )
        this.rebase(row);
      return;
    }
    const base = { ...draft.base, values: { ...draft.base.values, [field]: latest.values[field] } };
    const next = { ...draft, base };
    this.drafts = { ...this.drafts, [row.id]: next };
    // Once no field conflicts any more, the draft builds on the latest revision.
    const stillConflicting = Object.keys(next.values).some(
      (key) =>
        latest.values[key as Field] !== base.values[key as Field] &&
        latest.values[key as Field] !== next.values[key as Field],
    );
    if (!stillConflicting) this.rebase(row);
  }

  /** Another device of the same system, part and apparat already uses this number (saved or drafted). */
  numberClash(row: EditorRow) {
    if (row.kind !== "device") return "";
    const number = Number(this.value(row, "number"));
    const system = this.systemOf(row)?.id;
    const part = this.value(row, "systemPartId");
    const apparat = this.value(row, "apparatId");
    if (!number || !system || !part || !apparat) return "";
    const same = (other: EditorRow) =>
      other.id !== row.id &&
      other.kind === "device" &&
      Number(this.value(other, "number")) === number &&
      this.value(other, "systemPartId") === part &&
      this.value(other, "apparatId") === apparat &&
      this.systemOf(other)?.id === system;
    const clash = this.rows.find(same);
    if (clash) return this.designation(clash) || this.value(clash, "name") || "einem anderen Gerät";
    return this.draftNumbers(system, part, apparat, [row.id]).has(number) && row.revision > 0
      ? "einem neuen Gerät"
      : "";
  }

  /** True when this field of my draft differs from both its base and the server. */
  fieldConflict(row: EditorRow, field: Field) {
    const draft = this.drafts[row.id];
    const latest = this.rows.find((item) => item.id === row.id);
    if (!draft || !latest || !draft.base.values || !(field in draft.values)) return false;
    return (
      latest.revision !== draft.base.revision &&
      latest.values[field] !== draft.base.values[field] &&
      latest.values[field] !== draft.values[field]
    );
  }

  rebase(row: EditorRow) {
    const draft = this.drafts[row.id];
    const latest = this.rows.find((item) => item.id === row.id);
    if (!draft || !latest || !this.canWrite || this.locked) return;
    this.drafts = { ...this.drafts, [row.id]: { ...draft, base: latest } };
    if (this.serverConflict === row.id) this.serverConflict = "";
    this.message = "";
  }

  discard() {
    if (this.locked) return;
    this.drafts = {};
    this.creates = [];
    this.error = null;
    this.serverConflict = "";
    this.message = "";
  }

  async useTemplate(template: Template, designation: string) {
    const response = await fetch(
      this.path +
        "/editor-templates/" +
        encodeURIComponent(template.id) +
        "?version=" +
        template.version,
      {
        cache: "no-store",
        signal: this.life.signal,
      },
    );
    if (!response.ok) throw new Error("template_unavailable");
    return this.addTemplateDraft((await response.json()) as TemplateBody, designation, template);
  }

  async readProfileTemplate(profile: string, template: string, version: string) {
    const path = [profile, "templates", template, version].map(encodeURIComponent).join("/");
    const response = await fetch(this.path + "/profiles/" + path, {
      cache: "no-store",
      signal: this.life.signal,
    });
    if (!response.ok) throw new Error("template_unavailable");
    return response.json() as Promise<TemplateBody & { name: string; revision: number }>;
  }

  addTemplateDraft(body: TemplateBody, designation: string, template?: Template) {
    if (!this.canWrite || this.locked) return;
    const values = { ...body.device, designation };
    delete values.number;
    return this.addDeviceWithChildren(values, undefined, body, template);
  }

  /** Free device numbers on the server for one SPS system, part and apparat. */
  async freeNumbers(
    systemId: string,
    partId: string,
    apparatId: string,
    start: number,
    count: number,
  ) {
    const params = new URLSearchParams({
      systemId,
      systemPartId: partId,
      apparatId,
      start: String(start),
      count: String(count),
    });
    const response = await fetch(this.path + "/editor/free-numbers?" + params, {
      cache: "no-store",
      signal: this.life.signal,
    });
    if (!response.ok) throw new Error("free_numbers_unavailable");
    return ((await response.json()) as { numbers: number[] }).numbers;
  }

  /** Numbers held by unsaved drafts in the same placement, new rows and edited rows alike. */
  draftNumbers(systemId: string, partId: string, apparatId: string, except: string[] = []) {
    const numbers = this.creates
      .filter(
        (item) =>
          item.kind === "device" &&
          item.systemId === systemId &&
          item.values.systemPartId === partId &&
          item.values.apparatId === apparatId,
      )
      .map((item) => Number(item.values.number));
    for (const [id, draft] of Object.entries(this.drafts)) {
      const row = this.rows.find((item) => item.id === id);
      if (!row || row.kind !== "device" || except.includes(id) || draft.delete) continue;
      if (
        this.systemOf(row)?.id === systemId &&
        this.value(row, "systemPartId") === partId &&
        this.value(row, "apparatId") === apparatId
      )
        numbers.push(Number(this.value(row, "number")));
    }
    return new Set(numbers);
  }

  async templateBody(template: Template) {
    const response = await fetch(
      this.path +
        "/editor-templates/" +
        encodeURIComponent(template.id) +
        "?version=" +
        template.version,
      { cache: "no-store", signal: this.life.signal },
    );
    if (!response.ok) throw new Error("template_unavailable");
    return (await response.json()) as TemplateBody;
  }

  /** Stages several devices in one SPS system, optionally with the objects of a template. */
  addDevices(devices: Values[], systemId: string, body?: TemplateBody, template?: Template) {
    if (!this.canWrite || this.locked) return [];
    return devices.map((values) =>
      this.addDeviceWithChildren(
        body ? { ...body.device, ...values } : values,
        systemId,
        body,
        template,
      ),
    );
  }

  private addDeviceWithChildren(
    values: Values,
    systemId: string | undefined,
    body?: TemplateBody,
    template?: Template,
  ) {
    const parentId = this.add("device", "", values, systemId);
    if (!body) return parentId;
    const ids = body.children.map(() => "draft-" + crypto.randomUUID());
    const mapping = new Map(body.childIds?.map((id, index) => [id, ids[index]]));
    this.creates = [
      ...this.creates,
      ...body.children.map((entry, index): NewDraft => {
        const values = { ...entry };
        if (values.softwareReferenceId)
          values.softwareReferenceId =
            mapping.get(values.softwareReferenceId) ?? values.softwareReferenceId;
        return {
          draftId: ids[index],
          kind: "bacnet",
          parentId,
          values,
          templateSource:
            template && entry.alarm
              ? { id: template.id, version: template.version, index }
              : undefined,
        };
      }),
    ];
    return parentId;
  }

  private canPlace(item: NewDraft) {
    return (
      !item.parentId ||
      this.rows.some((row) => row.id === item.parentId) ||
      this.creates.some((parent) => parent.draftId === item.parentId && parent.kind === "device")
    );
  }

  private restoreLocalDraft(scope: string | undefined) {
    if (!scope || !/^[a-f0-9]{64}$/.test(scope) || scope === this.storageScope) return;
    this.storageReady = false;
    this.storageScope = scope;
    const saved = readEditorDraft(scope) as Partial<StoredEditorDraft> | null;
    this.drafts = {};
    this.creates = [];
    this.attempt = null;
    this.serverConflict = "";
    if (Array.isArray(saved?.rows)) {
      this.drafts = Object.fromEntries(
        saved.rows
          .filter(
            (row) =>
              row &&
              typeof row.id === "string" &&
              Number.isSafeInteger(row.expectedRevision) &&
              row.values &&
              typeof row.values === "object" &&
              typeof row.delete === "boolean",
          )
          .map(({ id, expectedRevision, values, delete: remove }) => [
            id,
            {
              base: { revision: expectedRevision, values: null },
              values,
              delete: remove,
            },
          ]),
      );
    }
    if (Array.isArray(saved?.creates)) {
      this.creates = saved.creates.filter(
        (row) =>
          row &&
          typeof row.draftId === "string" &&
          typeof row.parentId === "string" &&
          (row.kind === "device" || row.kind === "bacnet") &&
          row.values &&
          typeof row.values === "object",
      );
    }
    const attempt = saved?.attempt;
    if (
      attempt &&
      typeof attempt.operationId === "string" &&
      Array.isArray(attempt.rows) &&
      Array.isArray(attempt.creates)
    )
      this.attempt = attempt;
  }

  persist() {
    if (!this.storageReady || this.storageGeneration !== editorDraftGeneration()) return;
    const rows = Object.entries(this.drafts).map(([id, draft]) => ({
      id,
      expectedRevision: draft.base.revision,
      values: draft.values,
      delete: draft.delete,
    }));
    const creates = this.creates;
    const attempt = this.attempt;
    this.storageFailed = !writeEditorDraft(
      this.storageScope,
      rows.length || creates.length || attempt ? { rows, creates, attempt } : null,
    );
  }

  discardUnavailable() {
    if (this.locked) return;
    this.drafts = Object.fromEntries(
      Object.entries(this.drafts).filter(([id]) => this.rows.some((row) => row.id === id)),
    );
    this.creates = this.creates.filter((item) => this.canPlace(item));
    this.message = "";
    this.serverConflict = "";
  }

  private payload(): Batch | null {
    if (this.unavailable) {
      this.message = "Entwürfe ohne aktuellen Zugriff können nicht gespeichert werden.";
      return null;
    }
    const rows: Batch["rows"] = [];
    for (const [id, draft] of Object.entries(this.drafts)) {
      const latest = this.rows.find((row) => row.id === id);
      if (!latest || this.conflicts(latest)) {
        this.message = "Prüfen Sie den Konflikt in der betroffenen Zeile.";
        return null;
      }
      const reconcile =
        !draft.delete && draft.base.values === null && latest.revision !== draft.base.revision;
      rows.push({
        id,
        expectedRevision: reconcile ? draft.base.revision : latest.revision,
        ...(reconcile && { reconcile: true }),
        values: draft.values,
        delete: draft.delete,
      });
    }
    const entries = [
      ...rows.map((row) => ({ id: row.id, values: row.values })),
      ...this.creates.map((row) => ({ id: row.draftId, values: row.values })),
    ];
    for (const { id, values } of entries) {
      for (const [key, value] of Object.entries(values)) {
        const field = key as Field;
        const message = validation(field, value);
        if (message) {
          this.error = { rowId: id, field, message };
          this.message = "Prüfen Sie das markierte Feld.";
          return null;
        }
      }
    }
    return { operationId: crypto.randomUUID(), rows, creates: this.creates };
  }

  async commit() {
    if (this.pending || !this.canWrite || this.status !== "live" || !this.count) return;
    this.error = null;
    this.attempt ??= this.payload();
    if (!this.attempt) return;
    this.persist();
    this.pending = true;
    this.message = "Wird gespeichert …";
    try {
      const response = await fetch(this.path + "/edits/batch", {
        method: "POST",
        mode: "same-origin",
        headers: { "Content-Type": "application/json" },
        body: JSON.stringify(this.attempt),
        signal: this.life.signal,
      });
      if (!response.ok) {
        if (response.status === 408 || response.status >= 500) throw new Error("save_unavailable");
        const body = await response.json().catch(() => ({}));
        this.attempt = null;
        if (response.status === 409 && body.row) {
          this.apply(body.row);
          this.serverConflict = body.row.id;
          this.message = "Der Serverstand hat sich geändert. Prüfen Sie den Konflikt.";
        } else if (response.status === 422) {
          const message = invalidMessage(
            body.reason,
            "Dieser Wert ist für das Feld unzulässig, veraltet oder bereits vergeben.",
          );
          this.error = {
            rowId: body.rowId ?? "",
            field: body.field ?? "",
            alarmFieldId: body.alarmFieldId,
            message,
          };
          this.message = message;
          if (body.field === "alarm") await this.refreshOptions();
        } else if ([401, 403, 404].includes(response.status)) {
          await this.connect(true);
          this.message = "Die Schreibberechtigung oder der Projektzugriff hat sich geändert.";
        } else {
          this.message = "Der Entwurf konnte nicht gespeichert werden.";
        }
        return;
      }
      const data: { changes: Change[]; createdIds?: Record<string, string> } =
        await response.json();
      for (const change of data.changes) this.apply(change.row);
      this.attempt = null;
      this.expanded = this.expanded
        .map((id) => (id.startsWith("draft-") ? (data.createdIds?.[id] ?? "") : id))
        .filter(Boolean);
      this.drafts = {};
      this.creates = [];
      this.serverConflict = "";
      this.message = "Gespeichert.";
      await this.connect(true);
    } catch {
      this.message = "Speicherung unbestätigt. Speichern wiederholt denselben Vorgang.";
    } finally {
      this.pending = false;
    }
  }
}
