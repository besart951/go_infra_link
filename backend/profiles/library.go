package profiles

type Source struct {
	Title   string `json:"title"`
	Edition string `json:"edition"`
	URL     string `json:"url"`
}
type Rule struct {
	ID      string `json:"id"`
	Title   string `json:"title"`
	Source  int    `json:"source"`
	Section string `json:"section"`
	Method  string `json:"method"`
	Detail  string `json:"detail"`
}
type Profile struct {
	ID        string     `json:"id"`
	Name      string     `json:"name"`
	Revision  int        `json:"revision"`
	Scope     string     `json:"scope"`
	Sources   []Source   `json:"sources"`
	Rules     []Rule     `json:"rules"`
	Templates []Template `json:"templates"`
}
type Template struct {
	ID          string              `json:"id"`
	Revision    int                 `json:"revision"`
	Name        string              `json:"name"`
	Description string              `json:"description"`
	Device      map[string]string   `json:"device"`
	Children    []map[string]string `json:"children"`
}

const ETH = "eth-planungsabgleich-2023-v1"
const KBOB = "kbob-bacnet-2021-v1"

var examples = []Template{
	{ID: "raumtemperatur", Revision: 1, Name: "Raumtemperaturfühler", Description: "Beispiel für einen analogen Messwert. Einheit, Sensortyp und Anschlussdaten im Projekt ergänzen.",
		Device:   map[string]string{"name": "Raumtemperaturfühler", "description": "Temperaturmessung Raum"},
		Children: []map[string]string{{"fixedText": "Raumtemperatur", "softwareType": "AI", "softwareNumber": "1", "hardwareType": "AI", "hardwareQuantity": "1", "gmsVisible": "true"}}},
	{ID: "ventilator", Revision: 1, Name: "Ventilator mit Betriebsrückmeldung", Description: "Beispiel für Freigabe und Betriebsrückmeldung. Klemmen, Stromart, Bemessungsdaten und Zustandstexte nachführen.",
		Device: map[string]string{"name": "Ventilator", "description": "Freigabe und Betriebsrückmeldung"},
		Children: []map[string]string{
			{"fixedText": "Ventilator Freigabe", "softwareType": "BO", "softwareNumber": "1", "hardwareType": "DO", "hardwareQuantity": "1", "gmsVisible": "true"},
			{"fixedText": "Ventilator Betrieb", "softwareType": "BI", "softwareNumber": "1", "hardwareType": "DI", "hardwareQuantity": "1", "gmsVisible": "true"},
		}},
}

var library = []Profile{
	{ID: ETH, Name: "ETH Zürich · GA-Planungsabgleich", Revision: 1,
		Scope: "Historische Planungsreferenz V2023-01. Für ETH-Aufträge die projektspezifisch vereinbarten aktuellen BTV, Datenpunktkonzepte und Elektro-Vorgaben abgleichen.",
		Sources: []Source{
			{"Richtlinie Gebäudeautomation – Leistungsbeschreibung", "ETH Zürich V2023-01", "https://ethz.ch/content/dam/ethz/main/campus/campus-entwickeln/bauprojekte/richtlinien/gebaeudeautomation/2023_01_RL_Gebaeudeautomation_Leistungsbeschreibung.pdf"},
			{"Baulich-technische Vorgaben", "ETH Zürich · Dokumentensammlung", "https://ethz.ch/staffnet/de/organisation/abteilungen/engineering-und-systeme/btv.html"},
		},
		Rules: []Rule{
			{"as-address", "AS-IP-Adresse und Subnetzmaske", 0, "AS-Adressierung, S. 16", "daten", "Prüft, ob im sichtbaren Controllerdatensatz eine IPv4-Adresse und eine zusammenhängende Subnetzmaske stehen."},
			{"device-system", "Anlagenzuordnung", 0, "§ 7, S. 21", "daten", "Kennzeichnet Geräte ohne Anlagenzuordnung für die anlagenweise Dokumentation."},
			{"device-points", "Datenpunkte je Feldgerät", 0, "§ 3.2, S. 18", "hinweis", "Kennzeichnet eingeplante Feldgeräte ohne erfassten BACnet-Datenpunkt zur fachlichen Kontrolle."},
			{"io-documentation", "Erfasste Hardware-I/O", 0, "§ 3.2 und § 5, S. 18–20", "hinweis", "Prüft die Plausibilität der erfassten Hardwareart und der Kanalanzahl."},
			{"electric-documentation", "Anschlussdaten der angesteuerten Geräte", 0, "§ 3.2 und § 5.1, S. 18–19", "hinweis", "Fragt bei erfassten physischen Ausgängen Stromart und mindestens einen Bemessungswert ab. DC mit erfasster AC-Phasenzahl wird zur Kontrolle markiert."},
			{"project-release", "Freigaben, Elektroschema und Abnahme", 0, "§§ 3.2, 5, 7", "manuell", "Freigabe der Adressierung, UTP-Liste, Schaltbedingungen, Stromlaufschema und unterzeichnete Prüfbelege im Projekt kontrollieren."},
		}, Templates: examples},
	{ID: KBOB, Name: "KBOB · BACnet-Planungsabgleich", Revision: 1,
		Scope: "Leitfaden zur Erarbeitung projektspezifischer BACnet-Vorgaben. Die angezeigten Regeln prüfen die dokumentierten Projektdaten und ausgewählte Eigenschaften.",
		Sources: []Source{
			{"Leitfaden zur KBOB-Empfehlung BACnet Anwendung", "Version 2.0 · Juli 2021", "https://www.kbob.admin.ch/dam/de/sd-web/LSX6RISeLkok/20211201_KBOB-Leitfaden_BACnet_2021_V2.0_Publikation_DE.pdf"},
			{"KBOB-Empfehlung BACnet Anwendung", "Version 2.0 · Juli 2021", "https://www.kbob.admin.ch/dam/de/sd-web/znxVmQA1JG7b/20211130_KBOB-Empfehlung_BACnet_2021_V2.0_Publikation_DE.pdf"},
		},
		Rules: []Rule{
			{"device-location", "Standort der Automationsstation", 0, "§ 3.2.5, S. 16", "daten", "Prüft, ob für den sichtbaren Controller ein Standort erfasst ist."},
			{"state-text", "Zustandstext für BI, BV, MI und MV", 0, "§ 3.2.3, S. 15", "daten", "Prüft die Verknüpfung zum Zustandstext-Katalog. Inhalt und vollständiger Satz der Zustände werden fachlich abgeglichen."},
			{"device-identity", "BACnet Device-Instanz und Objektname", 0, "§§ 3.2.1–3.2.2, S. 12–14", "manuell", "Bauherrenschema und netzweite Eindeutigkeit der Device-Instanz in der projektspezifischen Dokumentation prüfen."},
			{"event-text", "Ereignismeldungstexte", 0, "§§ 3.2.4 und 3.2.6, S. 15–16", "manuell", "Darstellung, Textvarianten und Weiterleitung für die vorgesehenen Ereignisse fachlich abgleichen."},
		}, Templates: examples},
}

func lookup(id string) (Profile, bool) {
	for _, profile := range library {
		if profile.ID == id {
			return profile, true
		}
	}
	return Profile{}, false
}
