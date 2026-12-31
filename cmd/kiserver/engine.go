package main

// The engine as a service of its own, under a user that may do almost nothing.

import (
	"context"
	"flag"
	"fmt"
	"os"
	"path/filepath"

	"kiserver/internal/brand"
	"kiserver/internal/motor"
)

const (
	motorDir  = "/run/" + brand.Name + "-motor"
	srvDir    = "/srv/" + brand.Name
	modelDir  = srvDir + "/modelle"
	engineBin = srvDir + "/motoren/aktuell/llama-server"
)

func engineService(ctx context.Context, args []string) error {
	f := flag.NewFlagSet("engine-service", flag.ContinueOnError)
	bin := f.String("engine", engineBin, "Pfad zu llama-server")
	dir := f.String("dir", motorDir, "gemeinsamer Ordner mit dem Server")
	if err := f.Parse(args); err != nil {
		return err
	}
	real, err := filepath.EvalSymlinks(*bin)
	if err != nil {
		return fmt.Errorf("kein Motor eingerichtet, mit \"%s engine-add ORDNER\" hinzufügen: %w", brand.Name, err)
	}
	// The server belongs to the group: it reads the key and writes the model list.
	cmd, _, err := motor.Prepare(ctx, real, *dir, 0o660)
	if err != nil {
		return err
	}
	if err := notePart(*dir, motorPart); err != nil {
		return err
	}
	cmd.Stdout, cmd.Stderr = os.Stdout, os.Stderr
	if err := cmd.Start(); err != nil {
		return err
	}
	go motor.OpenToGroup(ctx, *dir)
	go motor.ServeCards(ctx, *dir, 0o660)
	go motor.WatchNvidia(ctx, *dir, 0o640)
	err = cmd.Wait()
	if ctx.Err() != nil {
		return nil
	}
	return err
}
