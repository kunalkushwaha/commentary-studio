package runner

import (
	"context"
	"fmt"

	"github.com/kunalkushwaha/commentary-studio/spine/internal/config"
)

// Deliver is implemented in P0-SPINE-7 (SSE delivery).
func Deliver(_ context.Context, _ config.Config, _ []string) error {
	return fmt.Errorf("deliver: not implemented yet — see TASKS.md P0-SPINE-7")
}
