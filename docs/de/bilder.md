# Bilder

[Zurück zur Übersicht](../../README.md) · [English](../en/pictures.md)

GPUSquad malt Bilder mit **Z-Image Turbo**. Das Programm dahinter ist [stable-diffusion.cpp](https://github.com/leejet/stable-diffusion.cpp). Gemalt wird nur auf Karten im Server, nicht auf Karten aus dem Heimnetz.

## Platz und Zeit

Zum Malen braucht es entweder zwei Karten mit rund 6 GB und 4,2 GB freiem Speicher oder eine mit rund 7,4 GB. Eine RX 570 mit 8 GB reicht also, wenn sie sonst leer ist.

Auf zwei RX 570 dauerte ein Bild mit 1024 × 1024 Punkten 226 Sekunden, eines mit 1280 × 720 Punkten 194 Sekunden. Dabei wurden die Karten bis zu 79 °C warm. Achte auf gute Kühlung, wenn du viele Bilder bestellst.

## Einrichten

1. Bau das Programm. Bei uns läuft Quellstand `400a530`.

   ```bash
   git clone --recursive https://github.com/leejet/stable-diffusion.cpp
   cd stable-diffusion.cpp
   git checkout 400a530
   git submodule update --init --recursive
   cmake -B build -DCMAKE_BUILD_TYPE=Release -DSD_VULKAN=ON
   cmake --build build
   ```

2. Stell einen Ordner mit genau diesen Dateien zusammen:

   ```text
   malen/
     sd-cli
     modelle/
       z_image_turbo-Q6_K.gguf
       Qwen3-4B-Q4_K_M.gguf
       ae.safetensors
   ```

   | Datei | Woher |
   |---|---|
   | `sd-cli` | aus `build/bin` von stable-diffusion.cpp |
   | `z_image_turbo-Q6_K.gguf` | [leejet/Z-Image-Turbo-GGUF](https://huggingface.co/leejet/Z-Image-Turbo-GGUF), rund 5,3 GB |
   | `Qwen3-4B-Q4_K_M.gguf` | [unsloth/Qwen3-4B-GGUF](https://huggingface.co/unsloth/Qwen3-4B-GGUF), rund 2,5 GB. Es liest deine Beschreibung |
   | `ae.safetensors` | rund 0,3 GB. Es macht aus dem Ergebnis ein sichtbares Bild. Die [Anleitung von stable-diffusion.cpp](https://github.com/leejet/stable-diffusion.cpp/blob/master/docs/models/z_image.md) nennt die Quelle |

   Lies die Lizenzen auf den jeweiligen Seiten.

3. Richte alles ein. Die Dateien werden kopiert, du brauchst dafür rund 8 GB Platz.

   ```bash
   sudo kiserver image-add PFAD_ZU/malen
   ```

Der Bilddienst hat kein Netz und sieht weder Datenbank noch Projekte.

## Ein Bild bestellen

1. Beschreib unter **Bilder**, was zu sehen sein soll. Der Maler nimmt jedes Wort wörtlich. Schreib nicht, wofür das Bild gedacht ist.
2. Wähl ein Format: Quer (1280 × 720), Quadrat (1024 × 1024), Hoch (720 × 1280) oder Breit (1536 × 640).
3. Auf Wunsch arbeitet ein Sprachmodell deine Beschreibung aus. Mit einem externen Modell geht dein Wunsch an diesen Anbieter. Gemalt wird immer bei dir.
4. Bestell ein bis vier Bilder. Die Seite kannst du verlassen.

Bilder entstehen nacheinander. Jeder sieht nur seine eigenen. Höchstens 20 Bilder je Person können gleichzeitig offen sein.

Der Schalter **Arbeitsschutz zeigen** ergänzt Schutzkleidung und Absturzsicherung nach deutschen Regeln. Er ist gedacht für Bilder von Baustellen und Handwerk und verlässt sich ganz auf das Bildmodell. Prüf das Ergebnis selbst.

## Eine feste Karte für Bilder

Große Sprachmodelle belegen oft alle Karten. Dann fragt die Bilderseite, ob ein Modell weichen soll oder das Bild wartet.

Malst du oft, kann ein Admin unter **Einstellungen, Karte für Bilder** eine Karte freihalten. Sprachmodelle haben dann entsprechend weniger Platz.

## Bilder ausschalten

Ein Admin kann Bilder unter **Einstellungen, Module** ausschalten. Dann verschwindet der Menüpunkt bei allen, das Bildprogramm endet und eine feste Karte wird für Sprachmodelle frei. Wird gerade gemalt, fragt die Seite vorher. Das angefangene Bild und wartende Bestellungen beginnen von vorn, sobald du Bilder wieder einschaltest. Fertige Bilder, Bildmodelle und die Wahl der Karte bleiben.

Die Bilder liegen in `/var/lib/kiserver` und sind Teil der Sicherung.
