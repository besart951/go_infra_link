/** German texts for the reasons the server gives with an invalid value. */
const reasons: Record<string, string> = {
  duplicate: "Dieser Wert ist bereits vergeben.",
  range: "Der Wert liegt ausserhalb des erlaubten Bereichs.",
  overlap: "Der Nummernbereich überschneidet sich mit einem anderen Anlagentyp.",
  in_use: "Der Bereich schliesst bereits verwendete Nummern aus.",
  reference: "Die Auswahl passt nicht zum übergeordneten Eintrag.",
};

/** The message for an invalid value; falls back to a general hint. */
export const invalidMessage = (reason: string | undefined, fallback: string) =>
  (reason && reasons[reason]) || fallback;

/** BACnet fixed texts go into the building management system without umlauts. */
export const plainText = (text: string) =>
  text
    .replaceAll("ä", "ae")
    .replaceAll("ö", "oe")
    .replaceAll("ü", "ue")
    .replaceAll("Ä", "Ae")
    .replaceAll("Ö", "Oe")
    .replaceAll("Ü", "Ue");
