export type Kind = "device" | "bacnet";

const base = {
  device: { designation: "Kennzeichen", name: "Name" },
  bacnet: { fixedText: "Fixtext", softwareType: "Objekttyp", softwareNumber: "Objektnummer" },
};
const details = {
  device: {
    bmk: "BMK",
    number: "Nummer",
    description: "Beschreibung",
    individualText: "Individualtext",
    systemPartId: "Anlagenteil",
    apparatId: "Apparat",
  },
  bacnet: {
    description: "Beschreibung",
    individualText: "Individualtext",
    hardwareType: "Hardwaretyp",
    hardwareQuantity: "Hardwaremenge",
    gmsVisible: "Im GMS sichtbar",
    optional: "Optional",
    softwareReferenceId: "Softwarereferenz",
    stateTextId: "Zustandstext",
    notificationClassId: "Meldeklasse",
    alarm: "Alarm",
  },
};
const specs = {
  supplier: "Lieferant",
  brand: "Fabrikat",
  model: "Modell",
  motorValve: "Motor / Ventil",
  installationLocation: "Einbauort",
  acdc: "AC / DC",
  size: "Grösse",
  phases: "Phasen",
  amperage: "Stromstärke",
  power: "Leistung",
  rotation: "Drehzahl",
};
export type Field =
  | keyof typeof base.device
  | keyof typeof base.bacnet
  | keyof typeof details.device
  | keyof typeof details.bacnet
  | keyof typeof specs;
export type Values = Partial<Record<Field | "@deleted", string>>;
export type EditorRow = {
  id: string;
  kind: Kind;
  parentId: string;
  revision: number;
  values: Values;
  /** Set on review entries whose row the project no longer shows. */
  unavailable?: boolean;
};

function labels(values: Partial<Record<Field, string>>) {
  return Object.entries(values).map(([field, label]) => ({ field: field as Field, label }));
}

export const columns = { device: labels(base.device), bacnet: labels(base.bacnet) };
export const detailColumns = { device: labels(details.device), bacnet: labels(details.bacnet) };
export const specifications = labels(specs);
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
export const hardwareTypes = ["DO", "AO", "DI", "AI"];
export const catalogueFields: Partial<Record<Field, string>> = {
  systemPartId: "system_part",
  apparatId: "device_type",
  stateTextId: "state_text",
  notificationClassId: "notification_class",
};

const integers: Partial<Record<Field, [number, number]>> = {
  softwareNumber: [0, 65535],
  hardwareQuantity: [0, 255],
  number: [1, 99],
  size: [0, 2147483647],
  phases: [1, 3],
  rotation: [0, 2147483647],
};
export function inputMode(field: Field) {
  if (field === "amperage" || field === "power") return "decimal";
  return field in integers ? "numeric" : "text";
}

export function validation(field: Field, value: string) {
  const required =
    field === "designation" ||
    field === "name" ||
    field === "fixedText" ||
    field === "softwareType" ||
    field === "softwareNumber";
  if (!value) return required ? "Füllen Sie dieses Feld aus." : "";
  const bounds = integers[field];
  if (bounds) {
    const [min, max] = bounds;
    return /^(0|[1-9]\d*)$/.test(value) && Number(value) >= min && Number(value) <= max
      ? ""
      : `Geben Sie eine ganze Zahl von ${min} bis ${max} ein.`;
  }
  if (field === "amperage" || field === "power") {
    return /^(?:\d+(?:\.\d*)?|\.\d+)$/.test(value) && Number.isFinite(Number(value))
      ? ""
      : "Geben Sie eine positive Zahl mit Dezimalpunkt ein.";
  }
  if (field === "alarm") return "";
  const limit = field === "bmk" ? 10 : field === "designation" || field === "name" ? 160 : 250;
  if (value !== value.trim() || [...value].length > limit || /\p{Cc}/u.test(value))
    return `Geben Sie höchstens ${limit} Zeichen ohne Steuerzeichen oder äussere Leerzeichen ein.`;
  return "";
}
