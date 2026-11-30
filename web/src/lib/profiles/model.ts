export type Choice = {
  id: string;
  name: string;
  revision: number;
};
export type Source = { title: string; edition: string; url: string };
export type Rule = {
  id: string;
  title: string;
  source: number;
  section: string;
  method: "daten" | "hinweis" | "manuell";
  detail: string;
};
export type Template = Choice & {
  description: string;
  device: Record<string, string>;
  children: Record<string, string>[];
};
export type Point = {
  id: string;
  designation: string;
  device: string;
  text: string;
  softwareType: string;
  softwareNumber: string;
  hardwareType: string;
  hardwareQuantity: string;
  gmsVisible: string;
};
export type Group = { id: string; name: string; points: Point[] };
export type Finding = {
  rule: string;
  target: string;
  detail: string;
  nodeId?: string;
  systemId?: string;
  deviceId?: string;
  pointId?: string;
};
export type Report = {
  choices: Choice[];
  profile: Choice & {
    scope: string;
    sources: Source[];
    rules: Rule[];
    templates: Template[];
  };
  canWrite: boolean;
  findings: Finding[];
  groups: Group[];
  devices: number;
  points: number;
};

export function findingLink(project: string, finding: Finding) {
  const params = new URLSearchParams({ project });
  if (finding.nodeId) {
    params.set("anlage", finding.nodeId);
    return "/planung?" + params;
  }
  if (finding.systemId) params.set("system", finding.systemId);
  if (finding.deviceId) params.set("geraet", finding.deviceId);
  if (finding.pointId) params.set("objekt", finding.pointId);
  const fields: Record<string, string> = {
    "io-documentation": "hardwareQuantity",
    "state-text": "stateTextId",
    "electric-documentation": "acdc",
  };
  const field = fields[finding.rule];
  if (field) params.set("feld", field);
  return "/workspace?" + params + "#projekteditor";
}

export function templateLink(project: string, profile: string, template: Choice) {
  return (
    "/workspace?" +
    new URLSearchParams({
      project,
      gaProfil: profile,
      gaVorlage: template.id,
      gaVersion: String(template.revision),
    }) +
    "#projekteditor"
  );
}
