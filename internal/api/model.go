package api

const (
	StatusDraft     = "draft"
	StatusPublished = "published"
	StatusDeleted   = "deleted"
)

type Containership struct {
	ID, Capacity, LikeCount                                      int64
	CreatorID                                                    uint
	Draft                                                        float64
	Name, ShipType, Status, ShortDescription, ImageKey, VideoKey string
}

func (c Containership) TypeLabel() string { return c.ShipType }

type ContainershipsPageData struct {
	DraftToken                          string
	Containership                       *Containership
	Containerships                      []Containership
	MinCapacity, MaxCapacity, LikeCount int64
	CurrentUserID                       uint
	ReadOnly, HasNext                   bool
	Error                               string
}
