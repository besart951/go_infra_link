import { projectSections, type ProjectSection } from "./navigation";

/** Someone currently in a project, with where they work. */
export type PresencePerson = { id: string; email: string; location: string; device?: string };

/** Where a person works, as shown next to their avatar. */
export function placeOf(person: PresencePerson) {
  if (person.location.startsWith("tab:"))
    return projectSections[person.location.slice(4) as ProjectSection] ?? "Projekt";
  if (person.location.startsWith("device:")) return "Feldgeräte · " + (person.device || "Gerät");
  return "Feldgeräte";
}

/** Name of the window event that announces changes made elsewhere in the project. */
export const projectChanged = "infralink:project-changed";

/** Marks this tab as present for 20 seconds and returns who is in the project and the stream cursor. */
export async function beat(projectId: string, section: ProjectSection, signal: AbortSignal) {
  const response = await fetch(
    "/api/projects/" + encodeURIComponent(projectId) + "/presence/beat",
    {
      method: "POST",
      mode: "same-origin",
      signal,
      headers: { "Content-Type": "application/json" },
      body: JSON.stringify({ section }),
    },
  );
  if (!response.ok) throw new Error("presence_unavailable");
  return (await response.json()) as { people: PresencePerson[]; cursor: number };
}
