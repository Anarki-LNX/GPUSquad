// The program itself. Without a command it starts the server; the other
// commands help somebody who sits at the machine or has SSH access.
package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"log"
	"maps"
	"os"
	"os/signal"
	"slices"
	"syscall"

	"kiserver/internal/brand"
)

func main() {
	log.SetFlags(0) // systemd adds the time
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	name, args := "serve", os.Args[1:]
	if len(args) > 0 && args[0] != "" && args[0][0] != '-' {
		name, args = args[0], args[1:]
	}
	command, ok := commands[name]
	if !ok {
		usage()
		os.Exit(2)
	}
	if err := command.run(ctx, args); err != nil && !errors.Is(err, flag.ErrHelp) {
		log.Fatalf("%s: %v", brand.Name, err)
	}
}

type command struct {
	help string
	run  func(context.Context, []string) error
}

var commands map[string]command

func init() { // not a plain variable, because serve and usage refer to each other
	commands = map[string]command{
		"serve":            {"Server starten (Standard)", serve},
		"version":          {"Version anzeigen", func(context.Context, []string) error { fmt.Println(brand.Title, brand.Version); return nil }},
		"reset-password":   {"NAME: neues Passwort für eine Person erzeugen", resetPassword},
		"terminal":         {"NAME: Terminal öffnen oder fortsetzen, auch über SSH. Strg+] trennt", joinTerminal},
		"terminal-service": {"Dienst, der Terminals offen hält (startet von selbst)", terminalService},
		"install":          {"Auf diesem Rechner einrichten oder aktualisieren (sudo)", install},
		"rollback":         {"Zurück zur Version vor dem letzten Update (sudo)", rollback},
		"uninstall":        {"Entfernen, Daten bleiben. Mit -alles auch die Daten (sudo)", uninstall},
		"backup":           {"Benutzer, Chats, Zertifikat und Projekte sichern (sudo)", backup},
		"restore":          {"DATEI: Sicherung zurückspielen (sudo)", restore},
		"person":           {"NAME [KONTO]: Linux-Konto für Terminals und Projekte zuordnen (sudo)", person},
		"engine-add":       {"ORDNER: neue Version von llama.cpp benutzen (sudo)", engineAdd},
		"engine-service":   {"Dienst für den Motor (startet systemd)", engineService},
		"card-service":     {"Dienst für Karten im Heimnetz (startet systemd)", cardService},
		"fan-service":      {"Dienst für die Lüfter (startet systemd)", fanService},
		"image-add":        {"ORDNER: Programm und Modelle zum Malen einrichten (sudo)", imageAdd},
		"image-service":    {"Dienst zum Malen (startet systemd)", imageService},
		"modul":            {"einrichten NAME ORDNER oder entfernen NAME: Programm eines Moduls (sudo). sammeln NAME ORDNER holt vorher die Dateien", moduleCommand},
		"speech-service":   {"Dienst zum Sprechen (startet systemd)", speechService},
		"state-get":        {"intern, für die Sicherung", stateGet},
		"state-aside":      {"intern, für den Rückweg", stateAside},
		"state-put":        {"intern, für die Rücksicherung", statePut},
		"person-system":    {"NAME KONTO: einem Admin Terminals mit seinem echten Konto erlauben, KONTO - beendet das (sudo)", personSystem},
		"system-set":       {"intern, für person-system", systemSet},
		"person-id":        {"intern, startet systemd für den Haken in der Benutzerliste", personID},
		"account-name":     {"intern, für person-id", nameFor},
		"backup-daily":     {"Nächtliche Sicherung mit Probe (startet systemd)", backupDaily},
		"account-set":      {"intern, für person", accountSet},
		"help":             {"Diese Übersicht", func(context.Context, []string) error { usage(); return nil }},
		"check-log":        {"Prüfen, ob das Protokoll nachträglich verändert wurde", checkLog},
	}
}

func usage() {
	fmt.Printf("%s %s\n\nBefehle:\n", brand.Title, brand.Version)
	for _, name := range slices.Sorted(maps.Keys(commands)) {
		fmt.Printf("  %-16s %s\n", name, commands[name].help)
	}
}
