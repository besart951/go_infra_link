import { readWorkspace, WorkspaceError, type Workspace, type Role } from "$lib/workspace/api";

export type TeamRole = "owner" | "manager" | "member";
export type PhaseRight = "read" | "write";
export type Team = {
  id: string;
  name: string;
  description: string;
  version: number;
  myRole: TeamRole | "";
  members: { personId: string; role: TeamRole }[];
};
export type CompanyRole = {
  id: string;
  name: string;
  version: number;
  archived: boolean;
  rights: Record<string, PhaseRight>;
};
export type Phase = { id: string; name: string; version: number };
export type ProjectAccess = {
  id: string;
  phaseId: string;
  phaseName?: string;
  canManage: boolean;
  members: { personId: string; role: Role; roleIds: string[] | null }[];
};
export type Directory = {
  canAdmin: boolean;
  teams: Team[];
  roles: CompanyRole[];
  phases: Phase[];
  people: { id: string; email: string }[];
  project?: ProjectAccess;
};
export type Assignment = {
  personId?: string;
  teamId?: string;
  roleIds: string[] | null;
  accessRole: "editor" | "reader";
};
export type SeatPreview = { additionalSeats: number; availableSeats: number | null };
export const teamRoles: Record<TeamRole, string> = {
  owner: "Teamleitung",
  manager: "Teamverwaltung",
  member: "Mitglied",
};
export const phaseRights: Record<PhaseRight, string> = { read: "Lesen", write: "Bearbeiten" };
const errors: Record<string, string> = {
  seat_limit:
    "Für diese Zuordnung fehlen freie Bearbeitungssitze. Wählen Sie Lesezugriff oder passen Sie das Abo an.",
  revision_conflict:
    "Der Eintrag wurde gleichzeitig geändert. Schliessen Sie das Formular und öffnen Sie die aktuelle Version.",
  last_owner: "Das Team braucht mindestens eine Person mit Teamleitung.",
  invalid_value: "Prüfen Sie den Wert in diesem Feld.",
  name_in_use: "Dieser Name wird bereits verwendet.",
  in_use: "Dieser Eintrag wird noch verwendet. Ändern Sie zuerst die Zuordnung.",
  invalid_input:
    "Die Angaben konnten nicht gespeichert werden. Prüfen Sie den Namen und Ihre Auswahl.",
  access_denied: "Ihre Berechtigung reicht für diese Änderung nicht aus.",
};

export function validateName(input: HTMLInputElement, limit: number) {
  const name = input.value.trim();
  const error = !name
    ? "Geben Sie einen Namen ein."
    : [...name].length > limit
      ? "Der Name darf höchstens " + limit + " Zeichen enthalten."
      : /\p{Cc}/u.test(name)
        ? "Verwenden Sie einen Namen ohne Steuerzeichen."
        : "";
  input.setCustomValidity(error);
}

export class Organization {
  workspace = $state.raw<Workspace>();
  data = $state.raw<Directory>();
  state = $state<"loading" | "ready" | "denied" | "signed-out" | "choose" | "error">("loading");
  busy = $state(false);
  error = $state("");
  field = $state("");
  message = $state("");
  constructor(readonly projectId: string) {}
  private get url() {
    const query = new URLSearchParams({ tenant: this.workspace!.tenantId });
    if (this.projectId) query.set("project", this.projectId);
    return "/api/organization?" + query;
  }
  private async refresh() {
    const response = await fetch(this.url, { cache: "no-store", mode: "same-origin" });
    if (!response.ok) throw new WorkspaceError(response.status);
    this.data = await response.json();
  }
  async load() {
    this.state = "loading";
    try {
      this.workspace = await readWorkspace();
      if (!this.workspace.tenantId) {
        this.state = "choose";
        return;
      }
      await this.refresh();
      this.state = "ready";
    } catch (error) {
      this.data = undefined;
      this.state =
        error instanceof WorkspaceError && error.status === 401
          ? "signed-out"
          : error instanceof WorkspaceError && [403, 404].includes(error.status)
            ? "denied"
            : "error";
    }
  }
  person(id: string) {
    return this.data?.people.find((person) => person.id === id)?.email ?? id;
  }
  get selfId() {
    return this.data?.people.find((person) => person.email === this.workspace?.email)?.id;
  }
  clear() {
    this.error = "";
    this.field = "";
    this.message = "";
  }
  async submit<T extends { action: string }>(
    payload: T,
    message: string,
  ): Promise<true | SeatPreview | false> {
    if (this.busy || !this.data) return false;
    this.clear();
    this.busy = true;
    try {
      const response = await fetch(this.url, {
        method: "POST",
        mode: "same-origin",
        headers: { "Content-Type": "application/json" },
        body: JSON.stringify(payload),
      });
      if (!response.ok) {
        const detail = await response.json().catch(() => ({}));
        this.error =
          errors[detail.code] ?? "Die Änderung ist fehlgeschlagen. Prüfen Sie den aktuellen Stand.";
        this.field = typeof detail.field === "string" ? detail.field : "";
        if (response.status === 401) {
          this.data = undefined;
          this.state = "signed-out";
        } else if (response.status === 403 || response.status === 409) {
          try {
            await this.refresh();
          } catch {
            await this.load();
          }
        }
        return false;
      }
      if (payload.action === "project.preview") return (await response.json()) as SeatPreview;
      try {
        await this.refresh();
      } catch {
        this.data = undefined;
        this.state = "error";
        return false;
      }
      this.message = message;
      return true;
    } catch {
      this.error =
        "Der Server ist nicht erreichbar. Laden Sie den aktuellen Stand, bevor Sie erneut speichern.";
      return false;
    } finally {
      this.busy = false;
    }
  }
}
