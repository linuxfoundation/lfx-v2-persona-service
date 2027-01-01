// Copyright The Linux Foundation and each contributor to LFX.
// SPDX-License-Identifier: MIT

package fga

import (
	"context"
	"errors"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

type fakeRequester struct {
	reply   string
	err     error
	subject string
	sent    string
}

func (f *fakeRequester) Request(_ context.Context, subject string, data []byte) ([]byte, error) {
	f.subject, f.sent = subject, string(data)
	return []byte(f.reply), f.err
}

func TestViewableProjects(t *testing.T) {
	requester := &fakeRequester{
		// Replies arrive in any order.
		reply: "project:p2#viewer@user:alice\tfalse\nproject:p1#viewer@user:alice\ttrue",
	}

	got, err := NewAccessChecker(requester).ViewableProjects(context.Background(), "alice", []string{"p1", "p2", "bad#uid"})

	require.NoError(t, err)
	assert.Equal(t, map[string]bool{"p1": true}, got)
	assert.Equal(t, "lfx.access_check.request", requester.subject)
	assert.Equal(t, "project:p1#viewer@user:alice\nproject:p2#viewer@user:alice", requester.sent)
}

func TestViewableProjects_emptyUsernameIsAnonymous(t *testing.T) {
	requester := &fakeRequester{reply: "project:p1#viewer@user:_anonymous\ttrue"}

	got, err := NewAccessChecker(requester).ViewableProjects(context.Background(), "", []string{"p1"})

	require.NoError(t, err)
	assert.Equal(t, map[string]bool{"p1": true}, got)
}

func TestViewableProjects_noProjectsSendsNothing(t *testing.T) {
	requester := &fakeRequester{}

	got, err := NewAccessChecker(requester).ViewableProjects(context.Background(), "alice", nil)

	require.NoError(t, err)
	assert.Empty(t, got)
	assert.Empty(t, requester.subject)
}

func TestViewableProjects_failures(t *testing.T) {
	for name, requester := range map[string]*fakeRequester{
		"request error": {err: errors.New("no responders")},
		"error reply":   {reply: "failed to check relationship"},
		"empty reply":   {reply: ""},
	} {
		t.Run(name, func(t *testing.T) {
			_, err := NewAccessChecker(requester).ViewableProjects(context.Background(), "alice", []string{"p1"})
			assert.Error(t, err)
		})
	}
}
