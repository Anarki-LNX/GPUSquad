package main

import (
	"context"
	"fmt"
	"os/exec"
	"time"

	"kiserver/internal/brand"
	"kiserver/internal/core"
)

// power asks systemd to restart or switch off this computer. The rule in
// kiserver-strom.rules allows it, without the rule it is refused.
func power(ctx context.Context, what string) error {
	ctx, cancel := context.WithTimeout(context.WithoutCancel(ctx), 15*time.Second)
	defer cancel()
	if out, err := exec.CommandContext(ctx, "systemctl", what, "--no-ask-password").CombinedOutput(); err != nil {
		return fmt.Errorf("%w: %v: %s", core.ErrPower, err, out)
	}
	return nil
}

// giveAccount lets systemd make a Linux account for a person, see personID.
func giveAccount(ctx context.Context, id int64) error {
	ctx, cancel := context.WithTimeout(context.WithoutCancel(ctx), 30*time.Second)
	defer cancel()
	unit := fmt.Sprintf("%s-konto@%d.service", brand.Name, id)
	if out, err := exec.CommandContext(ctx, "systemctl", "start", "--no-ask-password", unit).CombinedOutput(); err != nil {
		return fmt.Errorf("%w: %v: %s", core.ErrAccount, err, out)
	}
	return nil
}
