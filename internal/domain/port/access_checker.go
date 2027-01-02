// Copyright The Linux Foundation and each contributor to LFX.
// SPDX-License-Identifier: MIT

package port

import "context"

// ProjectAccessChecker reports which projects a user can read.
type ProjectAccessChecker interface {
	// ViewableProjects returns the UIDs among projectUIDs on which username
	// holds the viewer relation. An empty username is checked as the anonymous
	// user, which matches public projects only.
	ViewableProjects(ctx context.Context, username string, projectUIDs []string) (map[string]bool, error)
}
