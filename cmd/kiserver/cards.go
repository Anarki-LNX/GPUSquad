package main

// Which parts of the installation go on while the server is updated. Models on
// the cards take minutes to load, so an update only restarts what has changed.

import (
	"context"
	"errors"
	"net"
	"os"
	"path/filepath"
	"strconv"
	"strings"

	"kiserver/internal/brand"
	"kiserver/internal/netcards"
)

const (
	cardDir    = "/run/" + brand.Name + "-karten"
	cardSocket = cardDir + "/karten.sock"
	cardUnit   = brand.Name + "-karten.service"

	// Raise these numbers when an update has to restart the part, because its own
	// code has changed: internal/motor, and internal/netcards.
	motorPart = 1
	cardPart  = 2
	partName  = "teil" // file in the folder of the running part
)

// cardService holds the connections to cards of other computers.
func cardService(ctx context.Context, _ []string) error {
	if err := notePart(cardDir, cardPart); err != nil {
		return err
	}
	os.Remove(cardSocket) // left over, missing is fine
	l, err := net.Listen("unix", cardSocket)
	if err != nil {
		return err
	}
	if err := os.Chmod(cardSocket, 0o600); err != nil {
		return err
	}
	return netcards.ServeHub(ctx, l, netcards.NewHub(ctx, motorDir))
}

func notePart(dir string, number int) error {
	path := filepath.Join(dir, partName)
	return errors.Join(os.WriteFile(path, []byte(strconv.Itoa(number)), 0o644), os.Chmod(path, 0o644))
}

// stale says whether a running part is older than this program.
func stale(dir string, number int) bool {
	b, err := os.ReadFile(filepath.Join(dir, partName))
	return err != nil || strings.TrimSpace(string(b)) != strconv.Itoa(number)
}
