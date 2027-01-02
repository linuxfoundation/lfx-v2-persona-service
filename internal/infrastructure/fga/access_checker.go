// Copyright The Linux Foundation and each contributor to LFX.
// SPDX-License-Identifier: MIT

// Package fga checks project access against OpenFGA through fga-sync.
package fga

import (
	"context"
	"errors"
	"fmt"
	"strings"

	"github.com/linuxfoundation/lfx-v2-persona-service/pkg/constants"
)

// anonymousUser is the FGA user that only matches public (user:*) grants.
const anonymousUser = "_anonymous"

// Requester sends a NATS request and waits for its reply.
type Requester interface {
	Request(ctx context.Context, subject string, data []byte) ([]byte, error)
}

// AccessChecker implements port.ProjectAccessChecker over the fga-sync
// access check subject.
type AccessChecker struct {
	requester Requester
}

// NewAccessChecker returns an AccessChecker that sends checks through requester.
func NewAccessChecker(requester Requester) *AccessChecker {
	return &AccessChecker{requester: requester}
}

// ViewableProjects sends one batched check, one "object#relation@user" line per
// project, and reads back "{line}\t{true|false}" replies in any order.
func (a *AccessChecker) ViewableProjects(ctx context.Context, username string, projectUIDs []string) (map[string]bool, error) {
	if len(projectUIDs) == 0 {
		return map[string]bool{}, nil
	}
	if username == "" {
		username = anonymousUser
	}

	lines := make([]string, 0, len(projectUIDs))
	uidByLine := make(map[string]string, len(projectUIDs))
	for _, uid := range projectUIDs {
		// A UID carrying a separator would change what is being checked.
		if uid == "" || strings.ContainsAny(uid, "#@: \t\r\n\f") {
			continue
		}
		line := fmt.Sprintf("project:%s#viewer@user:%s", uid, username)
		lines = append(lines, line)
		uidByLine[line] = uid
	}
	if len(lines) == 0 {
		return map[string]bool{}, nil
	}

	reply, err := a.requester.Request(ctx, constants.AccessCheckSubject, []byte(strings.Join(lines, "\n")))
	if err != nil {
		return nil, fmt.Errorf("access check request: %w", err)
	}

	viewable := make(map[string]bool, len(lines))
	for _, result := range strings.Split(strings.TrimSpace(string(reply)), "\n") {
		line, allowed, found := strings.Cut(result, "\t")
		if !found {
			// fga-sync reports failures as a plain-text reply.
			return nil, errors.New("access check returned an error reply")
		}
		if uid, ok := uidByLine[line]; ok && allowed == "true" {
			viewable[uid] = true
		}
	}
	return viewable, nil
}
