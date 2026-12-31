# Wo ändere ich was?

| Ich möchte … | Datei | Stelle |
|---|---|---|
| den Namen ändern | [brand.go](../internal/brand/brand.go) | `Name` |
| Logo und Browser-Symbol ändern | [brand.tsx](../web/src/lib/brand.tsx), [icons](../web/public/icons/manifest.webmanifest) | `Brand`, Herkunft in [LOGO](LOGO.md) |
| Texte ändern | [de.json](../web/src/locales/de.json), [en.json](../web/src/locales/en.json) | gleicher Schlüssel in beiden |
| Farben ändern | [dark-glass](../themes/dark-glass/theme.json) | `vars` |
| die Ansicht am Handy ändern | [mobile](../web/src/mobile/README.md), [mobile.css](../web/src/styles/mobile.css) | `PhoneOverview`, `PhoneFrame`, `lanesOf` |
| Abstände und Formen ändern | [base.css](../web/src/styles/base.css), [stage.css](../web/src/styles/stage.css) | |
| das Kabel zwischen Modell und Karten ändern | [cable.ts](../web/src/machine/cable.ts), beim Ziehen [DragCable.tsx](../web/src/models/DragCable.tsx) | `comb`, `hanging` |
| eine Seite ändern | [web/src/pages](../web/src/pages/README.md) | je Seite eine Datei, Aussehen in [pages.css](../web/src/styles/pages.css) |
| das Verhalten der Terminals im Browser ändern | [RealTerminal.tsx](../web/src/terminal/RealTerminal.tsx), [screen.ts](../web/src/terminal/screen.ts) | |
| eine Anfrage an den Server ändern | [api.ts](../web/src/lib/api.ts), [server.ts](../web/src/lib/server.ts) | `api`, `useResource` |
| eine neue Funktion einplanen | zuerst [Modul oder Kern?](MODUL-ODER-KERN.md), dann [Modul bauen](PLUGIN-BAUEN.md) | |
| ändern, was beim Ein- und Ausschalten eines Moduls geschieht | [modules.go](../internal/api/modules.go), Seite: [ModulesPage.tsx](../web/src/pages/ModulesPage.tsx) | `turnModule`, `within` |
| ändern, wie kurz und worüber die Stimme antwortet | [speech.go](../internal/api/speech.go) | `spokenRules` |
| ändern, was vorgelesen wird und wo Sätze enden | [cutter.go](../internal/speech/cutter.go) | `Clean`, `Cutter` |
| ändern, wann eine Aufnahme endet | [silence.ts](../web/src/voice/silence.ts) | `Ear` |
| ein Symbol ergänzen | [icons.tsx](../web/src/lib/icons.tsx) | `paths` |
| einen Menüpunkt ergänzen | [Navigation.tsx](../web/src/nav/Navigation.tsx) | `usePages`, dazu `pages` in [settings.ts](../web/src/lib/settings.ts), am Handy `firstOf` in [bar.ts](../web/src/mobile/bar.ts) |
| ein Modell in der Simulation ergänzen | [simulation.go](../internal/simulation/simulation.go) | `Models`, `speed` |
| einen simulierten Rechner ergänzen | [simulation.go](../internal/simulation/simulation.go) | `Scenarios`, `SetScenario` |
| die Regeln der Ampel ändern | [plan.go](../internal/engines/plan.go) | `MakePlan`, `ReserveMiB` |
| das Bild der Karten ändern | [GraphicsCard.tsx](../web/src/machine/GraphicsCard.tsx), [stage.css](../web/src/styles/stage.css) | `Shell`, `Fan` |
| Anordnung der Übersicht ändern | [MachinePanel.tsx](../web/src/machine/MachinePanel.tsx) | `MachinePanel` |
| fertige Arbeitsplätze ändern | [layout.ts](../web/src/workspace/layout.ts) | `applyPreset` |
| einen Befehl in der Suche ergänzen | [CommandPalette.tsx](../web/src/command/CommandPalette.tsx) | |
| eine Adresse der Schnittstelle ergänzen | [server.go](../internal/api/server.go) und Nachbardateien, zuerst [SCHNITTSTELLE](SCHNITTSTELLE.md) | `handle` |
| Messwerte einer Karte ergänzen | [linux.go](../internal/hardware/linux.go), [nvidia.go](../internal/hardware/nvidia.go) | `card` |
| Karten im Heimnetz ändern | [netcards](../internal/netcards/README.md), [cards.go](../internal/motor/cards.go) | `List`, `Helper` |
| ändern, was Modelle im Chat nachschlagen dürfen | [skills.go](../internal/api/skills.go), [lookup](../internal/lookup/README.md) | `inTheWeb`, `guideWeb` |
| die Startoptionen von llama.cpp ändern | [motor.go](../internal/motor/motor.go) | `WritePresets` |
| Regeln und Werkzeuge der Rollen ändern | [roles.go](../internal/agent/roles.go), [tools.go](../internal/projects/tools.go) | `managerRules`, `workerRules`, `reviewerRules`, `boxed` |
| Ablauf eines Auftrags ändern | [orders.go](../internal/agent/orders.go) | `order`, `review`, `setModel` |
| am Motor oder an den Kartenverbindungen etwas ändern | danach [cards.go](../cmd/kiserver/cards.go) | `motorPart`, `cardPart` erhöhen |
| etwas an der Installation ändern | [install.go](../cmd/kiserver/install.go), [Dienste](../installation/README.md) | `install` |
| die Installation mit einer Zeile oder die Fassung des Motors ändern | [install.sh](../install.sh), [INSTALLER](INSTALLER.md) | `ENGINE_VERSION` und die drei Zeilen darunter |
| die Dateien einer Veröffentlichung ändern | [release](../tools/release/README.md) | `release` |
| die Datenbank erweitern | [store.go](../internal/store/store.go) | `migrations`, nur anhängen |
| eine Lizenz freigeben | [main.go](../tools/check/main.go) | `allowed` |
