package main

// Painting pictures: the service that does it without any network, and the
// command that puts program and models in their place.

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"net"
	"os"
	"path/filepath"
	"time"

	"kiserver/internal/brand"
	"kiserver/internal/images"
	"kiserver/internal/module"
)

const (
	imageDir    = srvDir + "/bilder"
	imageSocket = "/run/" + brand.Name + "-bilder/bilder.sock"
	imageUnit   = brand.Name + "-bilder.service"
	imageGate   = brand.Name + "-bilder.socket"

	// The server asks every minute while the module is switched on. If its word
	// to end gets lost, the service ends after this time.
	imageIdle = 5 * time.Minute
)

// imageEntry is what makes painting possible: the socket, or in versions before
// it the service itself.
func imageEntry(units string) string {
	if exists(filepath.Join(units, imageGate)) {
		return imageGate
	}
	return imageUnit
}

// startImages makes painting possible with the present program. A service that
// still runs would keep the old one and stand in the way of the socket.
func startImages() error {
	entry := imageEntry(unitDir)
	if entry == imageUnit {
		return begin("restart", imageUnit)
	}
	if err := run("systemctl", "stop", imageGate, imageUnit); err != nil {
		return err
	}
	// Before the socket, this folder belonged to the account of the service.
	return errors.Join(os.RemoveAll(filepath.Dir(imageSocket)), begin("start", imageGate))
}

func imageService(ctx context.Context, args []string) error {
	f := flag.NewFlagSet("image-service", flag.ContinueOnError)
	dir := f.String("dir", imageDir, "Ordner mit Programm und Modellen")
	socket := f.String("socket", imageSocket, "Socket für den Server")
	if err := f.Parse(args); err != nil {
		return err
	}
	l, err := module.Listen()
	if err != nil {
		return err
	}
	if l != nil {
		return images.Serve(ctx, l, images.Direct{Dir: *dir}, imageIdle)
	}
	os.Remove(*socket) // left over, missing is fine
	if l, err = net.Listen("unix", *socket); err != nil {
		return err
	}
	if err := os.Chmod(*socket, 0o660); err != nil {
		return err
	}
	return images.Serve(ctx, l, images.Direct{Dir: *dir}, 0)
}

// imageAdd copies the program and its three models from a folder.
func imageAdd(ctx context.Context, args []string) error {
	if err := needRoot(); err != nil {
		return err
	}
	if len(args) != 1 {
		return fmt.Errorf("bitte den Ordner angeben, in dem %s und der Unterordner modelle liegen", images.Program)
	}
	if err := images.Complete(args[0]); err != nil {
		return err
	}
	fresh := imageDir + ".neu"
	if err := errors.Join(os.RemoveAll(fresh), os.MkdirAll(fresh+"/modelle", 0o755)); err != nil {
		return err
	}
	defer os.RemoveAll(fresh) // is gone after the rename
	fmt.Println("Kopiere Programm und Modelle, zusammen rund 8 GB.")
	for _, name := range images.Files() {
		mode := os.FileMode(0o644)
		if name == images.Program {
			mode = 0o755
		}
		if err := copyFile(filepath.Join(args[0], name), filepath.Join(fresh, name), mode); err != nil {
			return err
		}
	}
	old := imageDir + ".alt"
	if err := os.RemoveAll(old); err != nil {
		return err
	}
	if exists(imageDir) {
		if err := os.Rename(imageDir, old); err != nil {
			return err
		}
	}
	if err := os.Rename(fresh, imageDir); err != nil {
		return err
	}
	if err := errors.Join(startImages(), os.RemoveAll(old)); err != nil {
		return err
	}
	fmt.Println("Fertig. Bilder lassen sich jetzt im Reiter Bilder bestellen.")
	return nil
}
