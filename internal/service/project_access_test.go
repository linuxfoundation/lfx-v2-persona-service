// Copyright The Linux Foundation and each contributor to LFX.
// SPDX-License-Identifier: MIT

package service

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/linuxfoundation/lfx-v2-persona-service/internal/domain/model"
	"github.com/linuxfoundation/lfx-v2-persona-service/internal/domain/port"
	"github.com/linuxfoundation/lfx-v2-persona-service/internal/infrastructure/query"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

const (
	confidentialUID = "proj-confidential" // stage "Formation - Confidential", not public
	publicUID       = "proj-public"
)

// fakeAccessChecker grants each user the listed projects; everyone, including
// a user with no grant, can view publicUID.
type fakeAccessChecker struct {
	grants map[string][]string
	err    error
}

func (f fakeAccessChecker) ViewableProjects(_ context.Context, username string, uids []string) (map[string]bool, error) {
	if f.err != nil {
		return nil, f.err
	}
	viewable := map[string]bool{}
	for _, uid := range uids {
		if uid == publicUID {
			viewable[uid] = true
		}
		for _, granted := range f.grants[username] {
			if uid == granted {
				viewable[uid] = true
			}
		}
	}
	return viewable, nil
}

// membershipServer serves one committee membership on each of the two projects.
// With block set, every other query hangs until the handler deadline.
func membershipServer(t *testing.T, block bool) *query.Client {
	t.Helper()

	var resources []query.Resource
	for uid, slug := range map[string]string{confidentialUID: "secret-slug", publicUID: "public-slug"} {
		data, err := json.Marshal(query.CommitteeMemberData{
			Username:     "alice",
			ProjectUID:   uid,
			ProjectSlug:  slug,
			CommitteeUID: "committee-" + uid,
		})
		require.NoError(t, err)
		resources = append(resources, query.Resource{ID: "member-" + uid, Type: "committee_member", Data: data})
	}

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		found := query.ResourceResponse{}
		if strings.Contains(r.URL.RawQuery, "committee_member") {
			found.Resources = resources
		} else if block {
			<-r.Context().Done()
			return
		}
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(found)
	}))
	t.Cleanup(srv.Close)

	return query.NewClient(query.ClientConfig{BaseURL: srv.URL})
}

func TestGetPersona_projectSlugAccess(t *testing.T) {
	grantsAlice := fakeAccessChecker{grants: map[string][]string{"alice": {confidentialUID}}}

	tests := []struct {
		name    string
		checker port.ProjectAccessChecker
		want    map[string]string
	}{
		{
			name:    "no grant on the confidential project",
			checker: fakeAccessChecker{},
			want:    map[string]string{confidentialUID: "", publicUID: "public-slug"},
		},
		{
			name:    "grant on the confidential project",
			checker: grantsAlice,
			want:    map[string]string{confidentialUID: "secret-slug", publicUID: "public-slug"},
		},
		{
			name:    "failed check omits every slug",
			checker: fakeAccessChecker{err: errors.New("no responders")},
			want:    map[string]string{confidentialUID: "", publicUID: ""},
		},
		{
			name: "no checker omits every slug",
			want: map[string]string{confidentialUID: "", publicUID: ""},
		},
	}

	for _, tt := range tests {
		for _, timedOut := range []bool{false, true} {
			name := tt.name
			if timedOut {
				name += " (timed out)"
			}
			t.Run(name, func(t *testing.T) {
				opts := []PersonaHandlerOption{WithQueryService(membershipServer(t, timedOut), nil)}
				if tt.checker != nil {
					opts = append(opts, WithProjectAccessChecker(tt.checker))
				}
				if timedOut {
					opts = append(opts, WithHandlerTimeout(200*time.Millisecond))
				}

				body, err := NewPersonaHandler(opts...).GetPersona(context.Background(), &staticMessenger{
					data: []byte(`{"username":"alice","email":"alice@example.com"}`),
				})
				require.NoError(t, err)

				var resp model.PersonaResponse
				require.NoError(t, json.Unmarshal(body, &resp))
				if timedOut {
					require.NotNil(t, resp.Error)
				} else {
					require.Nil(t, resp.Error)
				}

				got := map[string]string{}
				for _, p := range resp.Projects {
					got[p.ProjectUID] = p.ProjectSlug
					assert.NotEmpty(t, p.Detections)
				}
				assert.Equal(t, tt.want, got)
			})
		}
	}
}
