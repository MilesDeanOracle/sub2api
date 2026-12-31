package service

import (
	"context"
	"testing"
	"time"

	"github.com/Wei-Shaw/sub2api/internal/config"
	infraerrors "github.com/Wei-Shaw/sub2api/internal/pkg/errors"
	"github.com/stretchr/testify/require"
)

type monitorKeyTestUsers struct{ UserRepository }

func (monitorKeyTestUsers) GetByID(_ context.Context, id int64) (*User, error) {
	return &User{ID: id}, nil
}

type monitorKeyTestGroups struct{ GroupRepository }

func (monitorKeyTestGroups) GetByID(_ context.Context, id int64) (*Group, error) {
	return &Group{ID: id, Name: "GPT主池", IsExclusive: id == 9}, nil
}

type monitorKeyTestRepo struct {
	APIKeyRepository
	matches []APIKey
	deleted []int64
}

func (r *monitorKeyTestRepo) WithMonitorKeyLock(ctx context.Context, userID int64, name string, save func(context.Context, []APIKey) error) error {
	return save(ctx, r.matches)
}

func (r *monitorKeyTestRepo) Create(_ context.Context, key *APIKey) error {
	key.ID = 42
	r.matches = []APIKey{*key}
	return nil
}

func (r *monitorKeyTestRepo) DeleteWithAudit(_ context.Context, id int64) error {
	r.deleted = append(r.deleted, id)
	return nil
}

func TestCreateMonitorKey(t *testing.T) {
	ctx := context.Background()
	repo := &monitorKeyTestRepo{}
	s := &APIKeyService{apiKeyRepo: repo, userRepo: monitorKeyTestUsers{}, groupRepo: monitorKeyTestGroups{}, cfg: &config.Config{}}
	_, err := s.CreateMonitorKey(ctx, 1, 9, 0)
	require.ErrorIs(t, err, ErrGroupNotAllowed)
	key, err := s.CreateMonitorKey(ctx, 1, 7, 0)
	require.NoError(t, err)
	require.Equal(t, "监控-GPT主池", key.Name)
	require.EqualValues(t, 7, *key.GroupID)
	require.EqualValues(t, 1, key.UserID)
	require.Equal(t, StatusActive, key.Status)
	require.NotEmpty(t, key.Key)

	_, err = s.CreateMonitorKey(ctx, 1, 7, 0)
	_, status := infraerrors.ToHTTP(err)
	require.Equal(t, "MONITOR_KEY_EXISTS", status.Reason)
	repo.matches[0].Status = "inactive"
	_, err = s.CreateMonitorKey(ctx, 1, 7, 0)
	_, status = infraerrors.ToHTTP(err)
	require.Equal(t, "MONITOR_KEY_REPLACE_REQUIRED", status.Reason)
	require.Equal(t, "42", status.Metadata["replace_id"])
	require.Empty(t, repo.deleted)
	newKey, err := s.CreateMonitorKey(ctx, 1, 7, key.ID)
	require.NoError(t, err)
	require.NotEqual(t, key.Key, newKey.Key)
	require.Equal(t, []int64{key.ID}, repo.deleted)
}

func TestMonitorKeyReplacementRechecksTarget(t *testing.T) {
	groupID := int64(7)
	expired := time.Now().Add(-time.Hour)
	key := APIKey{ID: 5, GroupID: &groupID, Status: StatusActive, ExpiresAt: &expired}
	old, err := monitorKeyReplacement([]APIKey{key}, groupID, 5)
	require.NoError(t, err)
	require.Equal(t, key.ID, old.ID)
	for _, status := range []string{"inactive", StatusDisabled, StatusExpired} {
		key.Status, key.ExpiresAt = status, nil
		_, err := monitorKeyReplacement([]APIKey{key}, groupID, 5)
		require.NoError(t, err)
	}
	for _, tc := range []struct {
		keys           []APIKey
		group, replace int64
	}{
		{nil, 7, 5},
		{[]APIKey{key}, 8, 5},
		{[]APIKey{key}, 7, 6},
		{[]APIKey{key, key}, 7, 5},
		{[]APIKey{{ID: 5, GroupID: &groupID, Status: StatusActive}}, 7, 5},
		{[]APIKey{{ID: 5, GroupID: &groupID, Status: "quota_exhausted"}}, 7, 5},
	} {
		old, err := monitorKeyReplacement(tc.keys, tc.group, tc.replace)
		require.Error(t, err)
		require.Nil(t, old)
	}
}
