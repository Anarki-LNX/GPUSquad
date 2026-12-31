# release

Baut die Dateien einer Veröffentlichung nach `bin/release`: `go run ./tools/release -tag v0.1.0`. Vorher muss `go run ./tools/check` die Oberfläche gebaut haben. Veröffentlicht wird hier nichts.

`install_test.go` prüft [install.sh](../../install.sh) mit nachgestelltem System. Kein echtes Programm wird dabei gestartet, kein echtes sudo benutzt.
