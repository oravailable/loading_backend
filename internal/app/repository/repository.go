package repository

import (
	"context"
	"errors"
	"fmt"
	"math"
	"strings"
	"time"

	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

const (
	StatusDraft     = "draft"
	StatusPublished = "published"
	StatusDeleted   = "deleted"
)

var (
	ErrDraftExists = errors.New("у пользователя уже есть черновик")
	ErrNotFound    = errors.New("запись не найдена")
)

type User struct {
	ID           int64   `gorm:"primaryKey;autoIncrement"`
	Name         string  `json:"name" gorm:"size:100;not null"`
	Login        *string `json:"login,omitempty" gorm:"size:50;uniqueIndex"`
	PasswordHash string  `json:"-" gorm:"size:100"`
}

func (User) TableName() string {
	return "users"
}

type Containership struct {
	ID               int64      `json:"id" gorm:"primaryKey;autoIncrement"`
	Name             string     `json:"name" gorm:"size:150;not null"`
	ShipType         string     `json:"ship_type" gorm:"size:80"`
	ShortDescription string     `json:"short_description" gorm:"size:500"`
	Status           string     `json:"status" gorm:"size:20;not null;default:draft;index"`
	ImageURL         string     `json:"image_url" gorm:"type:text;not null"`
	VideoURL         string     `json:"video_url" gorm:"type:text;not null"`
	Capacity         int64      `json:"capacity"`
	Draft            float64    `json:"draft"`
	CreatorID        uint       `json:"creator_id" gorm:"not null;index"`
	Creator          User       `json:"-" gorm:"foreignKey:CreatorID;constraint:OnDelete:RESTRICT"`
	FormedAt         *time.Time `json:"formed_at"`
	LikeCount        int64      `json:"like_count" gorm:"->;-:migration"`
}

func (c Containership) TypeLabel() string {
	if c.ShipType == "" {
		return "Тип не указан"
	}
	return c.ShipType
}

func (Containership) TableName() string {
	return "containerships"
}

type Like struct {
	ID              int64         `gorm:"primaryKey;autoIncrement"`
	UserID          int64         `gorm:"column:user_id;not null;uniqueIndex:idx_containership_like"`
	ContainershipID int64         `gorm:"column:containership_id;not null;uniqueIndex:idx_containership_like"`
	User            User          `gorm:"foreignKey:UserID;constraint:OnDelete:RESTRICT"`
	Containership   Containership `gorm:"foreignKey:ContainershipID;constraint:OnDelete:RESTRICT"`
}

func (Like) TableName() string {
	return "containership_likes"
}

type Repository struct {
	DB *gorm.DB
}

func NewRepository(db *gorm.DB) (*Repository, error) {
	if db == nil {
		return nil, errors.New("подключение к PostgreSQL не задано")
	}

	if err := db.AutoMigrate(&User{}, &Containership{}, &Like{}); err != nil {
		return nil, fmt.Errorf("миграция базы данных: %w", err)
	}

	if err := db.Exec("CREATE UNIQUE INDEX IF NOT EXISTS idx_one_draft_per_creator ON containerships(creator_id) WHERE status = 'draft'").Error; err != nil {
		return nil, fmt.Errorf("индекс черновиков: %w", err)
	}
	demoUser := User{
		ID:   1,
		Name: "Demo user",
	}

	if err := db.Clauses(clause.OnConflict{DoNothing: true}).
		Create(&demoUser).Error; err != nil {
		return nil, fmt.Errorf("создание пользователя: %w", err)
	}

	if err := db.Exec(`
		SELECT setval(
			pg_get_serial_sequence('users', 'id'),
			GREATEST(COALESCE((SELECT MAX(id) FROM users), 1), 1),
			EXISTS (SELECT 1 FROM users)
		)
	`).Error; err != nil {
		return nil, fmt.Errorf("синхронизация последовательности users: %w", err)
	}

	repo := &Repository{DB: db}
	var count int64
	if err := db.Model(&Containership{}).Count(&count).Error; err != nil {
		return nil, err
	}
	if count == 0 {
		if err := repo.SeedContainerships(); err != nil {
			return nil, err
		}
	}
	return repo, nil
}

func (r *Repository) capacityQuery(
	ctx context.Context,
	minCapacity int64,
	maxCapacity int64,
) *gorm.DB {
	query := r.DB.WithContext(ctx).
		Model(&Containership{}).
		Where("status = ?", StatusPublished)

	if minCapacity > 0 {
		query = query.Where("capacity >= ?", minCapacity)
	}
	if maxCapacity >= 0 {
		query = query.Where("capacity <= ?", maxCapacity)
	}

	return query
}

func (r *Repository) GetPublishedContainerships(
	ctx context.Context,
	minCapacity int64,
	maxCapacity int64,
) ([]Containership, error) {
	var containerships []Containership

	err := r.capacityQuery(ctx, minCapacity, maxCapacity).
		Select("containerships.*, (SELECT COUNT(*) FROM containership_likes WHERE containership_id = containerships.id) AS like_count").
		Order("id ASC").
		Find(&containerships).Error
	if err != nil {
		return nil, fmt.Errorf("получение списка судов: %w", err)
	}

	return containerships, nil
}

func (r *Repository) GetFeedContainershipAfter(
	ctx context.Context,
	afterID int64,
	minCapacity int64,
	maxCapacity int64,
) (*Containership, error) {
	var containership Containership

	query := r.capacityQuery(ctx, minCapacity, maxCapacity)
	if afterID > 0 {
		query = query.Where("id > ?", afterID)
	}

	err := query.Order("id ASC").First(&containership).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		if afterID > 0 {
			return r.GetFeedContainershipAfter(ctx, 0, minCapacity, maxCapacity)
		}
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("получение карточки ленты: %w", err)
	}

	return &containership, nil
}

func (r *Repository) HasFeedContainershipAfter(
	ctx context.Context,
	afterID int64,
	minCapacity int64,
	maxCapacity int64,
) (bool, error) {
	var count int64

	err := r.capacityQuery(ctx, minCapacity, maxCapacity).
		Where("id > ?", afterID).
		Count(&count).Error
	if err != nil {
		return false, fmt.Errorf("проверка следующей карточки: %w", err)
	}

	return count > 0, nil
}

func (r *Repository) GetPublishedContainership(
	ctx context.Context,
	id int64,
) (*Containership, error) {
	var containership Containership

	err := r.DB.WithContext(ctx).
		Where("id = ? AND status = ?", id, StatusPublished).
		First(&containership).Error

	if errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("получение судна: %w", err)
	}

	return &containership, nil
}

func (r *Repository) GetDraft(
	ctx context.Context,
	userID uint,
) (*Containership, error) {
	var containership Containership

	err := r.DB.WithContext(ctx).
		Where("creator_id = ? AND status = ?", userID, StatusDraft).
		Order("id DESC").
		First(&containership).Error

	if errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("получение черновика: %w", err)
	}

	return &containership, nil
}

func (r *Repository) CreateDraft(
	ctx context.Context,
	containership *Containership,
) error {
	if containership == nil {
		return errors.New("данные черновика не заданы")
	}

	containership.Name = strings.TrimSpace(containership.Name)
	containership.ShipType = strings.TrimSpace(containership.ShipType)
	if len([]rune(containership.ShipType)) > 80 {
		return errors.New("Тип контейнеровоза: не более 80 символов")
	}
	if containership.Name == "" {
		return errors.New("название судна обязательно")
	}

	if containership.Capacity < 0 || containership.Capacity > 100000 || containership.Draft < 0 || containership.Draft > 30 || math.IsNaN(containership.Draft) || math.IsInf(containership.Draft, 0) {
		return errors.New("Некорректные вместимость или осадка черновика")
	}
	if containership.CreatorID == 0 {
		containership.CreatorID = 1
	}
	containership.Status = StatusDraft

	return r.DB.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		var count int64

		err := tx.Model(&Containership{}).
			Where(
				"creator_id = ? AND status = ?",
				containership.CreatorID,
				StatusDraft,
			).
			Count(&count).Error
		if err != nil {
			return fmt.Errorf("проверка черновика: %w", err)
		}

		if count > 0 {
			return ErrDraftExists
		}

		fields := []string{"Name", "Status", "ImageURL", "VideoURL", "CreatorID"}
		if containership.ShipType != "" {
			fields = append(fields, "ShipType")
		}
		if containership.ShortDescription != "" {
			fields = append(fields, "ShortDescription")
		}
		if containership.Capacity != 0 {
			fields = append(fields, "Capacity")
		}
		if containership.Draft != 0 {
			fields = append(fields, "Draft")
		}
		if err := tx.Select(fields).Create(containership).Error; err != nil {
			return fmt.Errorf("создание черновика: %w", err)
		}

		return nil
	})
}

func (r *Repository) PublishContainership(
	ctx context.Context,
	id int64,
	userID uint,
	description string,
	capacity int64,
	draft float64,
	shipType string,
) error {
	shipType = strings.TrimSpace(shipType)
	if len([]rune(shipType)) > 80 {
		return errors.New("Тип контейнеровоза: не более 80 символов")
	}
	description = strings.TrimSpace(description)

	if description == "" || len([]rune(description)) > 500 {
		return errors.New("информация о судне обязательна")
	}
	if capacity <= 0 || capacity > 100000 {
		return errors.New("вместимость должна быть больше нуля")
	}
	if draft <= 0 || draft > 30 || math.IsNaN(draft) || math.IsInf(draft, 0) {
		return errors.New("осадка должна быть больше нуля и не больше 30 м")
	}

	result := r.DB.WithContext(ctx).
		Model(&Containership{}).
		Where(
			"id = ? AND creator_id = ? AND status = ?",
			id,
			userID,
			StatusDraft,
		).
		Updates(map[string]interface{}{
			"short_description": description,
			"ship_type":         shipType,
			"draft":             draft,
			"capacity":          capacity,
			"formed_at":         time.Now(),
			"status":            StatusPublished,
		})

	if result.Error != nil {
		return fmt.Errorf("публикация судна: %w", result.Error)
	}
	if result.RowsAffected == 0 {
		return ErrNotFound
	}

	return nil
}

func (r *Repository) DeleteContainershipSQL(
	ctx context.Context,
	id int64,
	creatorID uint,
) error {
	result := r.DB.WithContext(ctx).Exec(
		`UPDATE containerships
		 SET status = $1
		 WHERE id = $2 AND status = $3 AND creator_id = $4`,
		StatusDeleted,
		id,
		StatusPublished,
		creatorID,
	)

	if result.Error != nil {
		return fmt.Errorf("логическое удаление судна: %w", result.Error)
	}
	if result.RowsAffected == 0 {
		return ErrNotFound
	}

	return nil
}

func (r *Repository) GetLikeCount(
	ctx context.Context,
	containershipID int64,
) (int64, error) {
	var count int64

	err := r.DB.WithContext(ctx).
		Model(&Like{}).
		Where("containership_id = ?", containershipID).
		Count(&count).Error
	if err != nil {
		return 0, fmt.Errorf("подсчёт лайков: %w", err)
	}

	return count, nil
}

func (r *Repository) IsLiked(
	ctx context.Context,
	userID uint,
	containershipID int64,
) (bool, error) {
	var count int64

	err := r.DB.WithContext(ctx).
		Model(&Like{}).
		Where(
			"user_id = ? AND containership_id = ?",
			userID,
			containershipID,
		).
		Count(&count).Error
	if err != nil {
		return false, fmt.Errorf("проверка лайка: %w", err)
	}

	return count > 0, nil
}
