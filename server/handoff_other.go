//go:build !unix

package internal

import (
	"errors"

	"github.com/gofiber/fiber/v3"
)

func performUpgradeHandoff(string) error {
	return errors.New("upgrade handoff is only supported on Unix")
}

func startUpgradeHandoffReceiver(*fiber.App, string) error {
	return errors.New("upgrade handoff is only supported on Unix")
}
