// Copyright The Linux Foundation and each contributor to LFX.
// SPDX-License-Identifier: MIT

package service

import (
	"context"
	"log/slog"
	"time"

	"github.com/linuxfoundation/lfx-v2-persona-service/internal/domain/model"
)

// accessCheckTimeout bounds the slug access check. It runs outside the handler
// deadline so a partial (timed out) response is still checked; the two together
// stay under the caller's 5s NATS timeout at the 4s default.
const accessCheckTimeout = 800 * time.Millisecond

// redactUnreadableSlugs blanks the slug of every project username cannot view.
// It fails closed: with no checker or a failed check, every slug is blanked.
// The project UID and detections are always kept.
func (h *personaHandler) redactUnreadableSlugs(ctx context.Context, username string, projects []model.Project) {
	uids := make([]string, 0, len(projects))
	for _, p := range projects {
		if p.ProjectSlug != "" {
			uids = append(uids, p.ProjectUID)
		}
	}
	if len(uids) == 0 {
		return
	}

	var viewable map[string]bool
	if h.accessChecker == nil {
		slog.ErrorContext(ctx, "no project access checker configured, omitting project slugs")
	} else {
		checkCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), accessCheckTimeout)
		defer cancel()

		var err error
		viewable, err = h.accessChecker.ViewableProjects(checkCtx, username, uids)
		if err != nil {
			slog.ErrorContext(ctx, "project access check failed, omitting project slugs",
				"error", err,
				"projects", len(uids),
			)
			viewable = nil
		}
	}

	for i := range projects {
		if !viewable[projects[i].ProjectUID] {
			projects[i].ProjectSlug = ""
		}
	}
}
