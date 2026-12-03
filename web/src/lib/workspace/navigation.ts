/** Project areas in the order of the project tab bar, as in the original InfraLink. */
export const projectSections = {
  structure: "Struktur",
  devices: "Feldgeräte",
  assignments: "Gerätezuordnungen",
  templates: "Objektvorlagen",
  participants: "Beteiligte",
  excel: "Excel",
  history: "Historie",
} as const;

export type ProjectSection = keyof typeof projectSections;

/** Workspace URL of a project area. Query URLs keep invitation and notification links valid. */
export function projectHref(projectId: string, section: ProjectSection): string {
  const project = "project=" + encodeURIComponent(projectId);
  switch (section) {
    case "structure":
      return "/planung?" + project;
    case "devices":
      return "/workspace?" + project;
    case "assignments":
      return "/planung?" + project + "&bereich=devices";
    case "templates":
      return "/planung?" + project + "&bereich=templates";
    case "participants":
      return "/workspace?" + project + "&bereich=beteiligte";
    case "excel":
      return "/auftraege?" + project;
    case "history":
      return "/planung?" + project + "&bereich=history";
  }
}

/** The planning page hosts several project areas and the company catalogue. */
export const planningAreas = {
  structure: "structure",
  devices: "assignments",
  templates: "templates",
  history: "history",
} as const satisfies Record<string, ProjectSection>;

export type PlanningArea = keyof typeof planningAreas | "catalog";

export function planningArea(value: string | null): PlanningArea {
  return value === "catalog" || (value !== null && Object.hasOwn(planningAreas, value))
    ? (value as PlanningArea)
    : "structure";
}
