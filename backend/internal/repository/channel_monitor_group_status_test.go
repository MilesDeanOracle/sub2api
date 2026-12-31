package repository

import (
	"context"
	"testing"

	"github.com/Wei-Shaw/sub2api/internal/service"
	"github.com/stretchr/testify/require"
)

func TestChannelMonitorGroupStatus(t *testing.T) {
	ctx := context.Background()
	_, client := newAPIKeyRepoSQLite(t)
	repo := NewChannelMonitorRepository(client, nil)
	for _, entry := range []struct {
		name    string
		enabled bool
	}{{"A", true}, {"A", false}, {"B", false}, {"", true}, {"  ", true}, {" C ", true}} {
		err := repo.Create(ctx, &service.ChannelMonitor{
			Name: "different monitor name", Provider: "openai", GroupName: entry.name, Enabled: entry.enabled,
			APIKey: "test-value", PrimaryModel: "test-model", IntervalSeconds: 60, CreatedBy: 1,
		})
		require.NoError(t, err)
	}
	status, err := repo.GroupStatus(ctx)
	require.NoError(t, err)
	require.Len(t, status, 3)
	require.Len(t, status["A"], 2)
	first, second := status["A"][0], status["A"][1]
	require.Positive(t, first.ID)
	require.Greater(t, second.ID, first.ID)
	require.True(t, first.Enabled)
	require.False(t, second.Enabled)
	require.Equal(t, "different monitor name", first.Name)
	require.Equal(t, "test-model", first.PrimaryModel)
	require.False(t, status["B"][0].Enabled)
	require.True(t, status["C"][0].Enabled)

	require.NoError(t, repo.Delete(ctx, first.ID))
	status, err = repo.GroupStatus(ctx)
	require.NoError(t, err)
	require.Equal(t, []service.GroupMonitorSummary{second}, status["A"])
	require.NoError(t, repo.Delete(ctx, second.ID))
	status, err = repo.GroupStatus(ctx)
	require.NoError(t, err)
	require.NotContains(t, status, "A")
}
