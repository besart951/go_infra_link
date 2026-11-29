export type Kind = "device" | "bacnet";
export type Field = "designation" | "name" | "fixedText" | "softwareType" | "softwareNumber";
export type EditorRow = {
  id: string;
  kind: Kind;
  parentId: string;
  revision: number;
  values: Partial<Record<Field, string>>;
};
export type Edit = {
  rowId: string;
  field: Field;
  value: string;
  expectedRevision: number;
  operationId: string;
};
type Snapshot = { cursor: number; rows: EditorRow[]; canWrite: boolean };
type Change = { cursor: number; row: EditorRow };
export const columns: Record<Kind, { field: Field; label: string }[]> = {
  device: [
    { field: "designation", label: "Kennzeichen" },
    { field: "name", label: "Name" },
  ],
  bacnet: [
    { field: "fixedText", label: "Fixtext" },
    { field: "softwareType", label: "Objekttyp" },
    { field: "softwareNumber", label: "Objektnummer" },
  ],
};
export const objectTypes = [
  "AI",
  "AO",
  "AV",
  "BI",
  "BO",
  "BV",
  "MI",
  "MO",
  "MV",
  "CA",
  "EE",
  "LP",
  "NC",
  "SC",
  "TL",
];

export function validation(field: Field, value: string) {
  if (field === "softwareNumber" && (!/^(?:0|[1-9]\d*)$/.test(value) || Number(value) > 65535))
    return "Geben Sie eine ganze Zahl von 0 bis 65535 ein.";
  const limit = field === "fixedText" ? 250 : 160;
  if (!value || value !== value.trim() || [...value].length > limit || /\p{Cc}/u.test(value))
    return `Geben Sie 1 bis ${limit} Zeichen ohne Steuerzeichen oder äussere Leerzeichen ein.`;
  return "";
}
export class ProjectSession {
  rows = $state.raw<EditorRow[]>([]);
  canWrite = $state(false);
  presence = $state(0);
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
    private readonly onAccessChange: () => Promise<void>,
  ) {
    this.path = "/api/projects/" + encodeURIComponent(projectId);
  }

  close() {
    this.life.abort();
    this.generation++;
    this.stream?.close();
    clearTimeout(this.retry);
  }

  async connect(snapshot = this.cursor === null) {
    if (this.life.signal.aborted) return;
    const generation = ++this.generation;
    this.stream?.close();
    clearTimeout(this.retry);
    try {
      if (snapshot) {
        const response = await fetch(this.path + "/snapshot", {
          cache: "no-store",
          signal: this.life.signal,
        });
        if (generation !== this.generation) return;
        if ([401, 403, 404].includes(response.status)) return this.deny();
        if (!response.ok) throw new Error("snapshot_unavailable");
        const data: Snapshot = await response.json();
        if (generation !== this.generation) return;
        this.rows = data.rows;
        this.canWrite = data.canWrite;
        this.cursor = data.cursor;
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
        this.apply(change.row);
        this.cursor = change.cursor;
      });
      source.addEventListener("presence", (event) => {
        if (generation !== this.generation) return;
        const data = JSON.parse(event.data);
        this.presence = data.count;
        const changed = this.canWrite !== data.canWrite;
        this.canWrite = data.canWrite;
        if (changed) void this.onAccessChange();
        this.status = "live";
        this.backoff = 500;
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
    if (this.cursor !== null) void this.onAccessChange();
    this.rows = [];
    this.canWrite = false;
    this.presence = 0;
    this.status = "denied";
    this.cursor = null;
  }

  private apply(row: EditorRow) {
    const current = this.rows.find((item) => item.id === row.id);
    if (!current) this.rows = [...this.rows, row];
    else if (row.revision > current.revision)
      this.rows = this.rows.map((item) => (item.id === row.id ? row : item));
  }

  async create(
    row: Pick<EditorRow, "kind" | "parentId" | "values"> & { operationId: string },
  ): Promise<{ row: EditorRow } | { field: string }> {
    const response = await fetch(this.path + "/rows", {
      method: "POST",
      headers: { "Content-Type": "application/json" },
      body: JSON.stringify(row),
      mode: "same-origin",
      signal: this.life.signal,
    });
    if (response.status === 422) {
      const body = await response.json();
      return { field: body.field };
    }
    if (response.status === 403 || response.status === 401) await this.connect(true);
    if (!response.ok) throw new Error("create_unavailable");
    const change: Change = await response.json();
    this.apply(change.row);
    return { row: change.row };
  }
  async save(edit: Edit): Promise<"saved" | "conflict" | "invalid" | "denied"> {
    const response = await fetch(this.path + "/edits", {
      method: "POST",
      headers: { "Content-Type": "application/json" },
      body: JSON.stringify(edit),
      mode: "same-origin",
      signal: this.life.signal,
    });
    if (response.status === 409) {
      const body = await response.json();
      if (body.row) {
        this.apply(body.row);
        return "conflict";
      }
    }
    if (response.status === 422) return "invalid";
    if ([403, 401].includes(response.status)) {
      await this.connect(true);
      return "denied";
    }
    if (!response.ok) throw new Error("edit_unavailable");
    const change: Change = await response.json();
    // Only ordered stream events advance the delivery cursor. An HTTP reply can overtake another row's event.
    this.apply(change.row);
    return "saved";
  }
}
