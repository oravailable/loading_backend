package repository

import (
	"context"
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
		media := []string{"msc-aurora", "one-spirit", "one-triumph"}[i%3]
		ship := Containership{Name: name, ShipType: shipTypes[i], Status: StatusPublished, Capacity: capacities[i], Draft: drafts[i], CreatorID: 1, FormedAt: &now, ShortDescription: "Контейнеровоз для морских контейнерных перевозок. Вместимость указана в TEU, осадка — в метрах.", ImageURL: "http://localhost:9000/ships/" + media + ".jpg", VideoURL: "http://localhost:9000/ships/" + media + ".mp4"}
		if err := r.DB.Create(&ship).Error; err != nil {
			return err
		}
		if err := r.SyncContainershipAttributes(context.Background(), ship.ID); err != nil {
			return err
		}
		if err := r.SaveContainershipAttributes(context.Background(), ship.ID, []ContainershipAttributeView{{Name: "Тип контейнеровоза", Value: shipTypes[i]}}); err != nil {
			return err
		}
	}
	return r.DB.Create(&Containership{Name: "Удалённый контейнеровоз", ShipType: "Post-Panamax", Status: StatusDeleted, CreatorID: 1}).Error
}
