//go:build !windows && !darwin

package patch

import (
	"context"
	"errors"
	"time"

	"github.com/brambroza/helpdesk-agent/client/internal/model"
)

type Native struct{ Timeout time.Duration }

func (Native) Check(context.Context) (model.PatchStatus, error) {
	return model.PatchStatus{}, errors.New("patch check: unsupported OS")
}
