import { kindNames, type JobKind } from "$lib/jobs/api";
import { projectHref, type ProjectSection } from "$lib/workspace/navigation";

export type NoticeKind = "job.completed" | "job.failed" | "invitation.accepted" | "project.added";
export type Notice = {
  id: string;
  kind: NoticeKind;
  subject: string;
  /** Empty when the person no longer has access to the project. */
  projectId?: string;
  projectName?: string;
  createdAt: string;
  readAt: string | null;
};
export type Inbox = { unread: number; notices: Notice[] };

export class NoticeError extends Error {
  constructor(readonly status: number) {
    super("notice_request_failed");
  }
}

async function call<T>(path: string, signal?: AbortSignal, body?: object): Promise<T | undefined> {
  const response = await fetch(path, {
    method: body ? "POST" : "GET",
    mode: "same-origin",
    cache: "no-store",
    signal,
    headers: body ? { "Content-Type": "application/json" } : undefined,
    body: body ? JSON.stringify(body) : undefined,
  });
  if (!response.ok) throw new NoticeError(response.status);
  return response.status === 204 ? undefined : response.json();
}

export const readInbox = async (signal?: AbortSignal) =>
  (await call<Inbox>("/api/notifications", signal)) as Inbox;
export const markRead = (ids: string[], signal?: AbortSignal) =>
  call("/api/notifications/read", signal, ids.length ? { ids } : { all: true });

/** The sentence a notice shows. */
export function describe(notice: Notice) {
  const job = kindNames[notice.subject as JobKind] ?? "Auftrag";
  switch (notice.kind) {
    case "job.completed":
      return job + " abgeschlossen";
    case "job.failed":
      return job + " fehlgeschlagen";
    case "invitation.accepted":
      return notice.subject + " hat die Einladung angenommen";
    case "project.added":
      return "Sie wurden zum Projekt hinzugefügt";
  }
}

const sections: Record<NoticeKind, ProjectSection> = {
  "job.completed": "excel",
  "job.failed": "excel",
  "invitation.accepted": "participants",
  "project.added": "devices",
};
/** Where a notice leads; nothing once project access is gone. */
export const noticeHref = (notice: Notice) =>
  notice.projectId ? projectHref(notice.projectId, sections[notice.kind]) : "";

/** Notifies the shell's bell after the inbox changed elsewhere on the page. */
export const inboxChanged = () => dispatchEvent(new Event("infralink:inbox"));
