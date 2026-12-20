package repository

import (
	"context"
	"errors"
	"fmt"
	"math"
	"strconv"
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
	ID               int64                        `json:"id" gorm:"primaryKey;autoIncrement"`
	Name             string                       `json:"name" gorm:"size:150;not null"`
	ShipType         string                       `json:"-" gorm:"-"`
	ShortDescription string                       `json:"short_description" gorm:"size:500"`
	Status           string                       `json:"status" gorm:"size:20;not null;default:draft;index"`
	ImageURL         string                       `json:"image_url" gorm:"type:text;not null"`
	VideoURL         string                       `json:"video_url" gorm:"type:text;not null"`
	Capacity         int64                        `json:"capacity"`
	Draft            float64                      `json:"draft"`
	CreatorID        uint                         `json:"creator_id" gorm:"not null;index"`
	Creator          User                         `json:"-" gorm:"foreignKey:CreatorID;constraint:OnDelete:RESTRICT"`
	FormedAt         *time.Time                   `json:"formed_at"`
	LikeCount        int64                        `json:"like_count" gorm:"->;-:migration"`
	Attributes       []ContainershipAttributeView `json:"attributes" gorm:"-"`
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

// ContainershipAttribute describes a reusable property shown on the details page.
type ContainershipAttribute struct {
	ID   int64  `json:"id" gorm:"primaryKey;autoIncrement"`
	Name string `json:"name" gorm:"size:100;not null;uniqueIndex"`
	Unit string `json:"unit" gorm:"size:30;not null;default:''"`
}

func (ContainershipAttribute) TableName() string { return "containership_attributes" }

// ContainershipAttributeValue is the many-to-many link between a ship and an
// attribute, with the value stored in its own vertical row.
type ContainershipAttributeValue struct {
	ContainershipID int64                  `json:"containership_id" gorm:"primaryKey;not null;index"`
	AttributeID     int64                  `json:"attribute_id" gorm:"primaryKey;not null;index"`
	Value           string                 `json:"value" gorm:"type:text;not null"`
	Containership   Containership          `json:"-" gorm:"foreignKey:ContainershipID;constraint:OnDelete:CASCADE"`
	Attribute       ContainershipAttribute `json:"-" gorm:"foreignKey:AttributeID;constraint:OnDelete:CASCADE"`
}

func (ContainershipAttributeValue) TableName() string { return "containership_attribute_values" }

type ContainershipAttributeView struct {
	ID    int64  `json:"id"`
	Name  string `json:"name"`
	Value string `json:"value"`
	Unit  string `json:"unit"`
}

type Repository struct {
	DB *gorm.DB
}

func NewRepository(db *gorm.DB) (*Repository, error) {
	if db == nil {
		return nil, errors.New("подключение к PostgreSQL не задано")
	}

	if err := db.AutoMigrate(&User{}, &Containership{}, &Like{}, &ContainershipAttribute{}, &ContainershipAttributeValue{}); err != nil {
		return nil, fmt.Errorf("миграция базы данных: %w", err)
	}
	if err := migrateLegacyShipType(db); err != nil {
		return nil, fmt.Errorf("миграция типа судна: %w", err)
	}
	if err := seedContainershipAttributes(db); err != nil {
		return nil, fmt.Errorf("инициализация атрибутов контейнеровозов: %w", err)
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

	for i := range containerships {
		if err := r.attachAttributes(ctx, &containerships[i]); err != nil {
			return nil, err
		}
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

	if err := r.attachAttributes(ctx, &containership); err != nil {
		return nil, err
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

	if err := r.attachAttributes(ctx, &containership); err != nil {
		return nil, err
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

	if err := r.attachAttributes(ctx, &containership); err != nil {
		return nil, err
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

// GetContainershipAttributes returns the attribute names and values for the
// public details view.
func (r *Repository) GetContainershipAttributes(ctx context.Context, containershipID int64) ([]ContainershipAttributeView, error) {
	var items []ContainershipAttributeView
	err := r.DB.WithContext(ctx).
		Table("containership_attribute_values AS attribute_rows").
		Select("attributes.id, attributes.name, attribute_rows.value, attributes.unit").
		Joins("JOIN containership_attributes AS attributes ON attributes.id = attribute_rows.attribute_id").
		Where("attribute_rows.containership_id = ?", containershipID).
		Order("attributes.id ASC").
		Scan(&items).Error
	if err != nil {
		return nil, fmt.Errorf("получение атрибутов контейнеровоза: %w", err)
	}
	if items == nil {
		items = []ContainershipAttributeView{}
	}
	return items, nil
}

func (r *Repository) attachAttributes(ctx context.Context, ship *Containership) error {
	if ship == nil {
		return nil
	}
	attributes, err := r.GetContainershipAttributes(ctx, ship.ID)
	if err != nil {
		return err
	}
	ship.Attributes = attributes
	for _, attribute := range attributes {
		if attribute.Name == "Тип контейнеровоза" {
			ship.ShipType = attribute.Value
		}
	}
	return nil
}

// SyncContainershipAttributes stores the established ship fields as rows in
// the vertical attribute table. It is safe to call repeatedly.
func (r *Repository) SyncContainershipAttributes(ctx context.Context, containershipID int64) error {
	var ship Containership
	if err := r.DB.WithContext(ctx).First(&ship, containershipID).Error; err != nil {
		return fmt.Errorf("чтение контейнеровоза для атрибутов: %w", err)
	}
	return r.DB.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		values := []struct {
			name  string
			value string
		}{
			{"Вместимость", fmt.Sprintf("%d", ship.Capacity)},
			{"Осадка", strconv.FormatFloat(ship.Draft, 'f', -1, 64)},
		}
		for _, item := range values {
			if strings.TrimSpace(item.value) == "" {
				continue
			}
			var attribute ContainershipAttribute
			if err := tx.Where("name = ?", item.name).First(&attribute).Error; err != nil {
				return err
			}
			row := ContainershipAttributeValue{ContainershipID: ship.ID, AttributeID: attribute.ID, Value: item.value}
			if err := tx.Clauses(clause.OnConflict{Columns: []clause.Column{{Name: "containership_id"}, {Name: "attribute_id"}}, DoUpdates: clause.AssignmentColumns([]string{"value"})}).Create(&row).Error; err != nil {
				return err
			}
		}
		return nil
	})
}

// SaveContainershipAttributes stores additional named values without adding columns.
func (r *Repository) SaveContainershipAttributes(ctx context.Context, shipID int64, items []ContainershipAttributeView) error {
	if len(items) > 20 {
		return errors.New("Допускается не более 20 атрибутов")
	}
	return r.DB.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		for _, item := range items {
			name, value, unit := strings.TrimSpace(item.Name), strings.TrimSpace(item.Value), strings.TrimSpace(item.Unit)
			if name == "Вместимость" || name == "Осадка" {
				return errors.New("Вместимость и осадка задаются в основных полях")
			}
			if name == "" || value == "" || len([]rune(name)) > 100 || len([]rune(value)) > 500 || len([]rune(unit)) > 30 {
				return errors.New("Некорректное имя, значение или единица атрибута")
			}
			var attribute ContainershipAttribute
			if err := tx.Where(ContainershipAttribute{Name: name}).Attrs(ContainershipAttribute{Unit: unit}).FirstOrCreate(&attribute).Error; err != nil {
				return err
			}
			if attribute.Unit != unit {
				return fmt.Errorf("Единица атрибута %q должна совпадать со справочником", name)
			}
			row := ContainershipAttributeValue{ContainershipID: shipID, AttributeID: attribute.ID, Value: value}
			if err := tx.Clauses(clause.OnConflict{Columns: []clause.Column{{Name: "containership_id"}, {Name: "attribute_id"}}, DoUpdates: clause.AssignmentColumns([]string{"value"})}).Create(&row).Error; err != nil {
				return err
			}
		}
		return nil
	})
}

func seedContainershipAttributes(db *gorm.DB) error {
	attributes := []ContainershipAttribute{
		{Name: "Вместимость", Unit: "TEU"},
		{Name: "Осадка", Unit: "м"},
	}
	for _, attribute := range attributes {
		if err := db.Clauses(clause.OnConflict{Columns: []clause.Column{{Name: "name"}}, DoNothing: true}).Create(&attribute).Error; err != nil {
			return err
		}
	}
	var ships []Containership
	if err := db.Where("status = ?", StatusPublished).Find(&ships).Error; err != nil {
		return err
	}
	repo := &Repository{DB: db}
	for _, ship := range ships {
		if err := repo.SyncContainershipAttributes(context.Background(), ship.ID); err != nil {
			return err
		}
	}
	return nil
}

func migrateLegacyShipType(db *gorm.DB) error {
	if !db.Migrator().HasColumn("containerships", "ship_type") {
		return nil
	}
	return db.Transaction(func(tx *gorm.DB) error {
		if err := tx.Exec(`INSERT INTO containership_attributes (name, unit) VALUES ('Тип контейнеровоза', '') ON CONFLICT (name) DO NOTHING`).Error; err != nil {
			return err
		}
		if err := tx.Exec(`INSERT INTO containership_attribute_values (containership_id, attribute_id, value)
			SELECT c.id, a.id, c.ship_type FROM containerships c CROSS JOIN containership_attributes a
			WHERE a.name = 'Тип контейнеровоза' AND COALESCE(c.ship_type, '') <> ''
			ON CONFLICT (containership_id, attribute_id) DO NOTHING`).Error; err != nil {
			return err
		}
		return tx.Exec(`ALTER TABLE containerships DROP COLUMN ship_type`).Error
	})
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
