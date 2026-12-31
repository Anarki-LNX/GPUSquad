# speech

Das Programm hinter dem Modul Sprache. `service.go` läuft als eigener Dienst mit wenig Rechten und passt auf zwei fremde Programme auf: sherpa-onnx hört zu, llama-server spricht. `remote.go` ist die Seite des Servers, `cutter.go` macht aus einer Antwort Stücke, die man vorlesen kann. Ton liegt nur im Arbeitsspeicher und steht nie im Protokoll.
