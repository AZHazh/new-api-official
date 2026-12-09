package model

import (
	"testing"

	"github.com/QuantumNous/new-api/common"
	"github.com/QuantumNous/new-api/setting/video_setting"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestVideoPricingVersionConflictRollsBackAllPricingOptions(t *testing.T) {
	db := useFrontendOptionMigrationDB(t)
	previousOptions := common.OptionMap
	common.OptionMap = map[string]string{}
	t.Cleanup(func() { common.OptionMap = previousOptions })
	previous := video_setting.Snapshot()
	t.Cleanup(func() {
		previous.Version = video_setting.Snapshot().Version + 1
		data, err := common.Marshal(previous)
		require.NoError(t, err)
		require.NoError(t, video_setting.Load(string(data)))
	})
	initial := video_setting.Catalog{Version: previous.Version, Models: map[string]video_setting.Model{}}
	raw, err := common.Marshal(initial)
	require.NoError(t, err)
	require.NoError(t, db.Create(&Option{Key: video_setting.OptionKey, Value: string(raw)}).Error)
	require.NoError(t, UpdateOptionsBulk(map[string]string{video_setting.OptionKey: string(raw)}))
	stored, err := GetVideoModelCatalog()
	require.NoError(t, err)
	assert.Equal(t, initial.Version+1, stored.Version)
	err = UpdateOptionsBulk(map[string]string{video_setting.OptionKey: string(raw), "ModelPrice": `{"should-not-save":1}`})
	require.ErrorIs(t, err, ErrVideoConfigConflict)
	requireOptionMissing(t, db, "ModelPrice")
	current, err := GetVideoModelCatalog()
	require.NoError(t, err)
	assert.Equal(t, stored.Version, current.Version)
}
