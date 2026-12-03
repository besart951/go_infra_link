import type { Facility } from "$lib/planning/session.svelte";
export type JobKind = "export" | "import" | "copy" | "handoff";
export const kindNames: Record<JobKind, string> = {
  export: "Excel-Export",
  import: "Excel-Import",
  copy: "Schaltschrank kopieren",
  handoff: "Übergabebericht",
};
export type Job = {
  id: string;
  kind: JobKind;
  status: string;
  detail?: { row?: number; field?: string; code?: string };
  createdAt: string;
};
export type Notification = { jobId: string; kind: string; at: string };
export type JobState = { jobs: Job[]; notifications: Notification[] };
export type JobInput = {
  kind: JobKind;
  operationId: string;
  workbook?: string;
  targetProjectId?: string;
  nodeId?: string;
  parentId?: string;
  nodeIds?: string[];
};
export type CellChange = {
  row: number;
  id: string;
  kind: string;
  designation: string;
  field: string;
  before: string;
  after: string;
};
export type ImportPreview = {
  changes: CellChange[];
  total: number;
  error?: { row?: number; field?: string; code?: string };
};

export class JobError extends Error {
  constructor(
    readonly status: number,
    readonly code: string,
  ) {
    super("job_request_failed");
  }
}

async function request<T>(
  project: string,
  resource: string,
  signal: AbortSignal,
  input?: object,
): Promise<T> {
  const res = await fetch("/api/projects/" + encodeURIComponent(project) + "/" + resource, {
    method: input ? "POST" : "GET",
    mode: "same-origin",
    cache: "no-store",
    signal,
    headers: input ? { "Content-Type": "application/json" } : undefined,
    body: input ? JSON.stringify(input) : undefined,
  });
  if (!res.ok) {
    const result = await res.json().catch(() => ({}));
    throw new JobError(res.status, result.code);
  }
  return res.json();
}
export const jobs = (project: string, signal: AbortSignal) =>
  request<JobState>(project, "jobs", signal);
export const structure = (project: string, signal: AbortSignal) =>
  request<{ nodes: Facility[] }>(project, "planning", signal);
export const createJob = (project: string, input: JobInput, signal: AbortSignal) =>
  request<{ id: string }>(project, "jobs", signal, input);
export const previewImport = (project: string, workbook: string, signal: AbortSignal) =>
  request<ImportPreview>(project, "imports/preview", signal, { workbook });
export const downloadUrl = (project: string, id: string) =>
  "/api/projects/" + encodeURIComponent(project) + "/jobs/" + encodeURIComponent(id) + "/download";

export async function readWorkbook(file: File): Promise<string> {
  return new Promise((resolve, reject) => {
    const reader = new FileReader();
    reader.onload = () => {
      if (typeof reader.result !== "string") return reject(new Error("invalid_workbook"));
      resolve(reader.result.slice(reader.result.indexOf(",") + 1));
    };
    reader.onerror = () => reject(new Error("file_unreadable"));
    reader.readAsDataURL(file);
  });
}
