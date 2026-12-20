package repository

import (
	"fmt"
	"gorm.io/gorm/clause"
	"time"
)

// Initialize only a completely empty table; never replace existing records.
func (r *Repository) SeedContainerships() error {
	names := []string{"MSC Aurora", "One Spirit", "One Triumph", "Atlantic Carrier", "Northern Star", "Blue Horizon", "Ocean Pioneer"}
	capacities := []int64{12000, 15000, 18000, 8000, 15000, 10000, 12000}
	shipTypes := []string{"New Panamax", "New Panamax", "ULCV", "Post-Panamax", "New Panamax", "Post-Panamax", "New Panamax"}
	drafts := []float64{12.5, 13.2, 14, 11.8, 15.1, 12.8, 13.7}
	now := time.Now()
	for i, name := range names {
		media := fmt.Sprintf("/resources/photos/containership-%d.jpg", i+1)
		ship := Containership{Name: name, ShipType: shipTypes[i], Status: StatusPublished, Capacity: capacities[i], Draft: drafts[i], CreatorID: 1, FormedAt: &now, ShortDescription: "Контейнеровоз для морских контейнерных перевозок. Вместимость указана в TEU, осадка — в метрах.", ImageURL: media, VideoURL: "/resources/media/containerships-default.mp4"}
		if err := r.DB.Create(&ship).Error; err != nil {
			return err
		}
	}
	if err := r.DB.Create(&Containership{Name: "Удалённый контейнеровоз", Status: StatusDeleted, CreatorID: 1}).Error; err != nil {
		return err
	}
	second := User{Name: "Второй пользователь"}
	if err := r.DB.Create(&second).Error; err != nil {
		return err
	}
	if err := r.DB.Create(&Containership{Name: "Черновик второго пользователя", Status: StatusDraft, CreatorID: uint(second.ID), ImageURL: "/resources/missing.jpg", VideoURL: "/resources/missing.mp4"}).Error; err != nil {
		return err
	}
	return r.DB.Clauses(clause.OnConflict{DoNothing: true}).Create(&Like{UserID: second.ID, ContainershipID: 1}).Error
}
