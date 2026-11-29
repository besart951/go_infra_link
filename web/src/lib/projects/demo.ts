export type Project = {
  id: string;
  name: string;
};

export async function loadDemoProject(signal: AbortSignal): Promise<Project | null> {
  const response = await fetch("/api/demo/project", { signal, cache: "no-store" });
  if (response.status === 404 || response.status === 204) return null;
  if (!response.ok) throw new Error("project_unavailable");

  const project: unknown = await response.json();
  if (
    typeof project !== "object" ||
    project === null ||
    !("id" in project) ||
    typeof project.id !== "string" ||
    !project.id.trim() ||
    !("name" in project) ||
    typeof project.name !== "string" ||
    !project.name.trim()
  ) {
    throw new Error("project_invalid");
  }
  return { id: project.id, name: project.name };
}
