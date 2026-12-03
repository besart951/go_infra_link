import { clearEditorDraftStorage } from "$lib/editor/draft-storage";

export type Tenant = { id: string; name: string };
export type Role = "owner" | "editor" | "reader";
export type Project = { id: string; name: string; role: Role; canWrite: boolean; phase?: string };
export type Workspace = {
  tenants: Tenant[];
  tenantId: string;
  projectId: string;
  projects: Project[];
  email: string;
};

export const roleNames: Record<Role, string> = {
  owner: "Projektverantwortung",
  editor: "Bearbeiten",
  reader: "Lesen",
};

export class WorkspaceError extends Error {
  constructor(readonly status: number) {
    super("workspace_request_failed");
  }
}

async function request(path: string, payload?: object) {
  const response = await fetch(path, {
    method: payload === undefined ? "GET" : "POST",
    headers: payload === undefined ? undefined : { "Content-Type": "application/json" },
    body: payload === undefined ? undefined : JSON.stringify(payload),
    mode: "same-origin",
    cache: "no-store",
  });
  if (!response.ok) throw new WorkspaceError(response.status);
  return response;
}

export async function readWorkspace(): Promise<Workspace> {
  const response = await request("/api/workspace");
  const data: Workspace = await response.json();
  if (
    !Array.isArray(data.tenants) ||
    !Array.isArray(data.projects) ||
    typeof data.email !== "string"
  )
    throw new Error("workspace_invalid");
  return data;
}

export async function selectTenant(tenantId: string) {
  await request("/api/workspace/select", { tenantId });
}

export async function logout() {
  try {
    await request("/api/auth/logout", {});
  } catch (error) {
    if (!(error instanceof WorkspaceError) || error.status !== 401) throw error;
  }
  clearEditorDraftStorage();
  // Other tabs of this browser drop their drafts and return to sign-in too.
  try {
    new BroadcastChannel(sessionChannel).postMessage({ type: "logout", tab: tabId });
  } catch {
    // Without BroadcastChannel the other tabs notice at their next request.
  }
}

export const sessionChannel = "infralink.session";
/** Identifies this tab, so it ignores its own sign-out broadcast. */
export const tabId =
  typeof crypto !== "undefined" && "randomUUID" in crypto
    ? crypto.randomUUID()
    : String(Math.random());

export async function createInvitation(
  projectId: string,
  email: string,
  role: Exclude<Role, "owner">,
) {
  const response = await request(`/api/projects/${encodeURIComponent(projectId)}/invitations`, {
    email,
    role,
  });
  const data = await response.json();
  if (typeof data?.url !== "string" || !data.url.trim()) throw new Error("invitation_invalid");
  const url = new URL(data.url, window.location.origin);
  if (url.origin !== window.location.origin || !["http:", "https:"].includes(url.protocol))
    throw new Error("invitation_invalid");
  return url.href;
}

export async function startInvitationLogin(invite: string) {
  const response = await request("/api/auth/invite-login", { invite });
  const data = await response.json();
  if (typeof data?.url !== "string") throw new Error("login_url_invalid");
  const url = new URL(data.url);
  const local = ["localhost", "127.0.0.1", "[::1]"].includes(url.hostname);
  if (url.protocol !== "https:" && !(url.protocol === "http:" && local))
    throw new Error("login_url_invalid");
  return url.href;
}
