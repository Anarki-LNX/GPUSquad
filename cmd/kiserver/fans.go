package main

import (
	"context"
	"errors"
	"flag"
	"log"
	"path/filepath"

	"kiserver/internal/brand"
	"kiserver/internal/fans"
	"kiserver/internal/host"
)

const (
	fanFile = "luefter.json"
	fanUnit = brand.Name + "-luefter.service"
)

// fanService holds the fans at the chosen speed and the processor awake. With
// -auto it only gives both back.
func fanService(ctx context.Context, args []string) error {
	f := flag.NewFlagSet("fan-service", flag.ContinueOnError)
	auto := f.Bool("auto", false, "nur auf Automatik zurückstellen")
	if err := f.Parse(args); err != nil {
		return err
	}
	path := filepath.Join(stateDir, fanFile)
	if *auto {
		return errors.Join(fans.Release("/", path), fans.Awake("/", false))
	}
	if err := fans.Awake("/", true); err != nil {
		log.Printf("processor: %v", err) // the fans matter more
	}
	fans.Keep(ctx, "/", path, host.FanService)
	return fans.Awake("/", false)
}
