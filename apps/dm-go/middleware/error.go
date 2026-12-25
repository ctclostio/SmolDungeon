package middleware

import (
	"errors"
	"log"

	"github.com/gofiber/fiber/v2"
)

// ErrorHandler returns a custom error handler for Fiber
func ErrorHandler(c *fiber.Ctx, err error) error {
	// Fiber reports unknown routes, oversized bodies and the like as *fiber.Error
	var fiberErr *fiber.Error
	if errors.As(err, &fiberErr) && fiberErr.Code < 500 {
		return c.Status(fiberErr.Code).JSON(fiber.Map{
			"error": fiberErr.Message,
		})
	}

	log.Printf("Error: %v", err)
	return c.Status(500).JSON(fiber.Map{
		"error": "Internal server error",
	})
}
