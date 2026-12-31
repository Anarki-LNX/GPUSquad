# Modelle und Verteilung einfach erklärt

[Zurück zur Übersicht](../../README.md) · [English](../en/models.md)

## Ein paar Wörter vorweg

| Wort | Bedeutung |
|---|---|
| **Modell** | Eine große Datei mit Zahlen, aus denen das Programm Texte berechnet |
| **Token** | Ein Wortstück. Modelle lesen und schreiben Token für Token |
| **Schicht** | Ein Modell besteht aus vielen Rechenstufen hintereinander, oft 30 bis 60 |
| **Fassung** | Dasselbe Modell, verschieden stark verkleinert, zum Beispiel `Q4_K_M` |
| **Motor** | llama.cpp, das Programm, das die Modelle ausführt |
| **Gesprächslänge** | Wie viele Token das Modell auf einmal im Blick hat, Fragen und Antworten zusammen |

## Welches Modell passt?

Dateien müssen das Format **GGUF** haben. In den Namen steht das Wichtigste, zum Beispiel `35B-A3B` und `Q4_K_M`:

- **35B** heißt 35 Milliarden Zahlen (Parameter). Mehr kann mehr, braucht aber mehr Platz.
- **A3B** heißt: Für jedes Token rechnen davon nur 3 Milliarden mit. Solche Modelle sind auf alten Karten viel schneller als gleich große ohne diesen Zusatz.
- **Q4** heißt: Jede Zahl ist auf etwa 4 Bit verkleinert. Kleinere Werte sparen Platz und kosten Qualität. `Q4_K_M` ist ein guter Anfang.

GPUSquad rechnet vor dem Laden aus, ob es passt. Es zählt dabei Modell, Gespräch, freien Arbeitsspeicher und alles, was schon auf den Karten liegt.

| Anzeige | Bedeutung |
|---|---|
| **Passt** | genug Platz |
| **Knapp** | geht, aber es bleibt wenig Luft |
| **Passt nicht** | der Grund steht daneben |
| **Unbekannt** | eine Karte meldet ihren Speicher nicht |
| **Tausch nötig** | ein geladenes Modell müsste weichen, du wirst vorher gefragt |

Herunterladen und löschen dürfen nur Admins, laden darf jeder. Du kannst eine GGUF-Datei auch von Hand nach `/srv/kiserver/modelle` kopieren. Sie erscheint nach kurzer Zeit von selbst.

Lade Modelle nur aus Quellen, denen du vertraust. Eine präparierte Datei könnte eine Lücke im Motor ausnutzen.

## Wie ein Modell auf mehrere Karten kommt

Stell dir eine Staffel vor. Karte 1 rechnet die ersten Schichten und gibt ein kleines Zwischenergebnis an Karte 2 weiter, die rechnet die nächsten Schichten und so fort. Für jedes einzelne Token läuft der Stab einmal durch alle Karten.

Daraus folgt:

- **Mehr Karten heißt mehr Platz, nicht mehr Tempo.** Während eine rechnet, warten die anderen.
- Jede Übergabe kostet etwas Zeit. Deshalb nimmt GPUSquad so wenige Karten wie möglich. Passt ein Modell auf eine Karte, bekommt es nur eine.
- Eine schnelle Karte sollte viele Schichten bekommen.

Ziehst du ein Modell auf eine bestimmte Karte, fängt die Verteilung dort an. Das Kabel in der Übersicht zeigt schon beim Ziehen, wo die Schichten landen.

## Der letzte Schritt

Nach der letzten Schicht bewertet das Modell jedes Wort seines Wortschatzes. Dieser **letzte Schritt** liefert viele Daten, rund ein Megabyte je Token. Liefe er auf einer Karte im Heimnetz, müsste das jedes Mal durch das Netzwerkkabel.

Liegen alle Schichten auf Karten im Netz, legt GPUSquad deshalb nur diesen einen Schritt auf eine Karte im Server. Das und ein Prozessor, der nicht in den Sparbetrieb fällt, brachten bei uns mit Qwen4 einen Sprung von etwa 32 auf 41 bis 45 Token pro Sekunde. In diesen Läufen waren auch die Gesprächslängen verschieden, ein reiner Vergleich ist es also nicht.

Zu sehen ist das in der Übersicht: Eine Karte im Server hat dann nur ein ganz kleines Stück des Modells.

## Gesprächslänge

Jedes Token, das sich das Modell merkt, braucht Platz auf den Karten. GPUSquad probiert beim Laden **65.536, 32.768 und 16.384 Token** und nimmt das Längste, das ohne weitere Karten passt. Geht nichts davon, bleiben 8.192. Einstellen lässt sich das bisher nicht.

Ist das Gespräch voll, sagt es die Oberfläche. Dann fängst du ein neues an oder teilst die Aufgabe. Das betrifft vor allem Modelle, die vor der Antwort lange überlegen, denn auch das Überlegen zählt.

## Vorausraten

Manche Modelle haben eine Zusatzschicht, die das nächste Token rät, bevor es berechnet ist. Die Karten prüfen dann beides zusammen. Stimmt der Tipp, ist ein Token gespart. Stimmt er nicht, war es umsonst. In der Fachsprache heißt das MTP.

Bei passenden Modellen kann ein Admin **Vorausraten** auf aus, 1 oder 2 stellen. Es gilt nach dem nächsten Laden.

- Fang mit 1 an und miss danach mit **Tempo messen**. Es kann schneller oder langsamer werden.
- Es geht nur mit den Karten im Server. Über das Netz waren es bei uns nur 2,1 Token pro Sekunde, deshalb ist es dort gesperrt.

## Alle Karten oder nur dieser Rechner?

Hast du Karten aus dem Heimnetz verbunden, steht bei jedem Modell die Wahl **Karten: alle** oder **nur dieser Rechner**. Mit „nur dieser Rechner“ bleibt die Karte am PC frei, und Vorausraten wird möglich.

## Schnellerer Motor für alte Karten

[Rosetta-Valight](https://github.com/yuyoi/Rosetta-Valight) von yuyoi (MIT-Lizenz) enthält eigene Rechenprogramme für alte Radeon-Karten der Reihe Polaris und einen Umbau von llama.cpp b13494. Das ist **fremde Arbeit und nicht Teil von GPUSquad**. Auf unseren vier RX 570 stieg das Tempo von Qwen4 damit deutlich, siehe [Messwerte](../../README.md#messwerte).

Unser fertiger Motor-Ordner liegt nicht in diesem Repo. Er enthält zusätzlich eine kleine eigene Änderung. Sie lässt die Karte auch dann das nächste Token wählen, wenn das Modell Werkzeuge wie die Suche benutzen darf. Ohne sie ist der Chat etwas langsamer, bei uns etwa 32 bis 34 statt 38 bis 47 Token pro Sekunde.

So baust du dir selbst einen. **Diese Reihenfolge ist aus der Anleitung von Valight und unserem Code zusammengestellt, aber nicht in einem Rutsch nachgeprüft.** Maßgeblich ist die [Anleitung im Projekt](https://github.com/yuyoi/Rosetta-Valight/blob/main/llama_b13494/README.md).

```bash
git clone https://github.com/yuyoi/Rosetta-Valight
cd Rosetta-Valight/llama_b13494
git clone --depth 1 --branch b13494 https://github.com/ggml-org/llama.cpp
cd llama.cpp
patch -p1 < ../valight_b13494.patch
cmake -B build -DCMAKE_BUILD_TYPE=Release -DGGML_VULKAN=ON
cmake --build build -j --target llama-server
cd ../../kernels
./build.sh
```

Danach gehört alles in einen Ordner:

```bash
cd ..
mkdir motor
cp -a llama_b13494/llama.cpp/build/bin/. motor/
cp -a kernels motor/kernels
```

Die Schalter liest GPUSquad aus einer Datei `schalter.txt`, die neben `llama-server` liegt. `FOLDER` steht dabei für den Ordner selbst. Ein Beispiel mit Schaltern aus der Anleitung von Valight:

```text
# Beispiel, bitte mit der Anleitung von Valight vergleichen
GGML_VK_VALIGHT=FOLDER/kernels
GGML_VK_LIGHT_BARRIER=1
GGML_VK_XDEV_ASYNC=1
GGML_VK_XDEV_GSYNC=1
GGML_VK_GS_FLIP=1
GGML_VK_QIN=1
```

Erlaubt sind nur Namen, die mit `GGML_VK_` oder `LLAMA_MTP_` beginnen, dazu `LLAMA_SCHED2`, `LLAMA_TOOLS_FREE` und `RADV_PERFTEST`. Mit einem anderen Namen startet der Motor nicht. `LLAMA_TOOLS_FREE` wirkt nur mit unserer eigenen Änderung.

```bash
sudo kiserver engine-add PFAD_ZU/Rosetta-Valight/motor
```

**Worauf du achten musst:**

- **Mit Karten aus dem Heimnetz den Schalter `LLAMA_SCHED2` weglassen.** Damit stürzte Qwen4 bei uns beim ersten Token ab. Ohne ihn lief ein langer Lauf mit einer Netzkarte sauber. Mehr ist nicht erprobt.
- Der Umbau ist groß. Getestet hat ihn der Entwickler nur mit einem Modell auf RX 470. Wir haben ihn nur mit Qwen4 auf vier RX 570 gemessen.
- Nach zwei Abstürzen einer Karte kann der ganze Rechner hängen, bis du ihn vom Strom trennst. Probier es, wenn du daneben stehst.
- Zurück geht es, indem du den alten Motor wieder mit `engine-add` einrichtest. Die früheren Fassungen liegen unter `/srv/kiserver/motoren`.

Bei uns waren die Antworten mit und ohne Beschleunigung in vier Testfragen Zeichen für Zeichen gleich. Der Entwickler selbst verspricht das nicht für jeden Fall.

## Chat, Suche und Rechnen

Jedes geladene Modell, das Werkzeuge versteht, kann im Chat genau rechnen und die Uhrzeit nennen. Steht der Schalter auf **Internet an** und ist die [Suche eingerichtet](installation.md#suche-im-internet-für-den-chat-freiwillig), kann es auch suchen und Seiten lesen. Du siehst jeden Schritt und die Quellen.

Die Suchwörter gehen dann an Suchmaschinen. Eine Seite öffnet das Modell nur, wenn du ihre Adresse genannt hast oder sie in einem Treffer oder auf einer schon gelesenen Seite stand.

Stellen mehrere Personen gleichzeitig Fragen an dasselbe Modell, gibt es eine Warteschlange. Eine Antwort läuft weiter, auch wenn du die Seite verlässt.

Im **Team** antworten zwei bis sechs Modelle unabhängig, eines fasst zusammen. Suchen und rechnen können sie dabei nicht.

> Modelle irren sich und erfinden auch Dinge. Prüf alles nach, was wichtig ist.

## Externe Modelle

Unter **Modelle, Extern** trägt ein Admin Zugänge zu OpenAI, Anthropic oder anderen Anbietern mit OpenAI-Schnittstelle ein. Was du schreibst, geht dann an diesen Anbieter. Der Chat zeigt das an und wählt ein externes Modell nie von selbst.

Mit einem eigenen ChatGPT-Abo kann sich jede Person selbst anmelden. Niemand sonst kann es benutzen. Dieser Weg ist kaum erprobt. Es gelten die Bedingungen von OpenAI.

## Zugang für andere Programme

Unter **Schlüssel** legst du für jedes Programm einen eigenen Schlüssel an, zum Beispiel für einen Editor oder die Hausautomation. Er wird nur einmal gezeigt. Die Adresse ist `https://192.168.1.50:8443/v1`, mit der Adresse deines Servers. Das Programm muss dem Zertifikat deines Servers vertrauen.

```bash
curl --cacert kiserver.crt https://192.168.1.50:8443/v1/models \
  -H "Authorization: Bearer DEIN_SCHLÜSSEL"
```

Es gibt `/v1/models` und `/v1/chat/completions`, beides für geladene Modelle.
