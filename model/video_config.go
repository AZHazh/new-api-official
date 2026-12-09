package model

import (
	"errors"

	"github.com/QuantumNous/new-api/common"
	"github.com/QuantumNous/new-api/setting/video_setting"
	"gorm.io/gorm"
)

var ErrVideoConfigConflict = errors.New("video configuration changed; reload before saving")

func GetVideoModelCatalog() (video_setting.Catalog, error) {
	catalog := video_setting.Catalog{Models: map[string]video_setting.Model{}}
	var option Option
	err := DB.Where(&Option{Key: video_setting.OptionKey}).First(&option).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return catalog, nil
	}
	if err != nil {
		return catalog, err
	}
	if err = common.UnmarshalJsonStr(option.Value, &catalog); err != nil {
		return catalog, err
	}
	return catalog, nil
}
