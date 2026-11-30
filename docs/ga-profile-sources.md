# Quellen der GA-Planungsprüfung

Die Projektprüfung vergleicht den in InfraLink erfassten Datenstand mit ausgewählten, dokumentierten Prüfregeln. Auftraggebende legen die für ihr Projekt gültigen Vorgaben fest. Die Projektprüfung ist ein Arbeitsschritt für GA- und Elektroplanung. Fachliche Freigaben, Messungen sowie Funktions- und Abnahmeprüfungen erfolgen im jeweiligen Projekt.

| Prüfprofil | Herausgeber und Ausgabe | In InfraLink nachvollziehbare Prüfschritte |
| --- | --- | --- |
| ETH Zürich · GA-Planungsabgleich, v1 | ETH Zürich, Richtlinie Gebäudeautomation, Leistungsbeschreibung V2023-01 | Vorhandene IP-Adresse und Subnetzmaske pro Automationsstation, Projektzuordnung der Feldgeräte und anlagenweise Datenpunktliste. Geplante Hardwaresignale mit Kanalzahl und erfasste Anschlussdaten dienen der Vorbereitung für die Abstimmung mit dem Elektroplan. |
| KBOB · BACnet-Planungsabgleich, v1 | KBOB, Leitfaden zur KBOB-Empfehlung BACnet Anwendung v2.0, Juli 2021 | Dokumentierter Standort der Automationsstation und Verknüpfung zu Zustandstexten bei BI, BV, MI und MV. Device-Instanz, Objektname und Ereignistexte bleiben fachliche Prüfschritte. |

## ETH Zürich

Die Leistungsbeschreibung V2023-01 behandelt die AS-Adressierung mit IP-Adresse und Subnetzmaske auf S. 16, in § 3.2 auf S. 18 die Abstimmung der Geräteanschlussbedingungen und Pflege der GA-Datenpunktliste, in § 5 auf S. 19–20 Lieferung von SGK und Automationsebene und in § 7 auf S. 21 die anlagenweise Datenpunktliste und Dokumentation. Die InfraLink-Regeln für I/O und Anschlussdaten sind Plausibilitätsprüfungen, die aus diesen Anforderungen abgeleitet sind. [ETH Zürich, Leistungsbeschreibung V2023-01, S. 16](https://ethz.ch/content/dam/ethz/main/campus/campus-entwickeln/bauprojekte/richtlinien/gebaeudeautomation/2023_01_RL_Gebaeudeautomation_Leistungsbeschreibung.pdf#page=16), [§ 3.2, S. 18](https://ethz.ch/content/dam/ethz/main/campus/campus-entwickeln/bauprojekte/richtlinien/gebaeudeautomation/2023_01_RL_Gebaeudeautomation_Leistungsbeschreibung.pdf#page=18), [§ 7, S. 21](https://ethz.ch/content/dam/ethz/main/campus/campus-entwickeln/bauprojekte/richtlinien/gebaeudeautomation/2023_01_RL_Gebaeudeautomation_Leistungsbeschreibung.pdf#page=21)

Recherche am 30. November 2026 über die öffentliche ETH-BTV-Seite und den Webapplikationspfad **Technik → Gebäudeautomation**. Die Sammlung führt unter anderem `2026_01_ETHZ_BTV_GA_Datenpunktkonzept.pdf`, `2026_01_ETHZ_BTV_GA_Datenpunktkonzept_BACnet.pdf`, `2026_01_ETHZ_BTV_GA_BACnet-Engineering.pdf`, `2026_01_ETHZ_BTV_GA_Kennzeichnung_Automationsstationen.pdf` und `2026_01_ETHZ_BTV_GA_Leistungsbeschreibung.pdf`. Der Browser hat den Inhaltsabruf des verlinkten 2026-PDF-Tabs blockiert. Die angezeigten Dokumenttitel sind bestätigt. Das Profil verwendet für die ausführbaren Regeln die geprüfte Ausgabe V2023-01. [ETH Zürich, Baulich-technische Vorgaben](https://ethz.ch/staffnet/de/organisation/abteilungen/engineering-und-systeme/btv.html)

## KBOB

§ 3.2 des Leitfadens beschreibt die Wahl des Device-Kennzeichnungsschemas durch den Bauherrn, die strukturierten Objektnamen, Zustandstexte, Ereignistexte und den physischen Standort. Die Referenz auf einen Zustandstext im Katalog dient als Indikator für die erfasste Planung. Die Fachprüfung umfasst die vollständigen Zustände und die Abstimmung der Texte auf das geplante Gerät. [KBOB, Leitfaden BACnet Anwendung, § 3.2](https://www.kbob.admin.ch/dam/de/sd-web/LSX6RISeLkok/20211201_KBOB-Leitfaden_BACnet_2021_V2.0_Publikation_DE.pdf#page=12)

Die KBOB-Publikation unterscheidet projektbezogene Vorgaben, ihre eigene Empfehlung und den BACnet-Standard. Das InfraLink-Profil übernimmt zwei Nachweise aus dem Leitfaden und macht weitere Punkte als manuelle Fachprüfung sichtbar. [KBOB, Empfehlung BACnet Anwendung, § 1.3](https://www.kbob.admin.ch/dam/de/sd-web/znxVmQA1JG7b/20211130_KBOB-Empfehlung_BACnet_2021_V2.0_Publikation_DE.pdf#page=11)

## Vorlagen und Export

Raumtemperaturfühler und Ventilator mit Betriebsrückmeldung sind eigene InfraLink-Beispiele. Eine Vorlagenversion liefert das Feldgerät und die angezeigten BACnet-Objekte als lokalen Arbeitsentwurf. Kennzeichen, Schnittstellen sowie die tatsächlichen Anschluss- und Bemessungsdaten werden projektspezifisch eingegeben. Das vorhandene Speichern des Editors erzeugt die Zeilen im Projekt. Der CSV-Export enthält Profilversion, Anlagenbezug, Gerätekennzeichen, BACnet- und geplante I/O-Angaben der sichtbaren Datenpunkte.
