package main

// The service behind the module for speaking.

import (
	"context"
	"errors"

	"kiserver/internal/module"
	"kiserver/internal/speech"
)

const speechSocket = moduleRun + "/sprache.sock"

func speechService(ctx context.Context, args []string) error {
	if len(args) != 1 {
		return errors.New("bitte den Ordner des Moduls angeben")
	}
	l, err := module.Listen()
	if err != nil {
		return err
	}
	if l == nil {
		return errors.New("diesen Dienst startet systemd, sobald jemand spricht")
	}
	return speech.Serve(ctx, l, speech.NewDirect(args[0]))
}
