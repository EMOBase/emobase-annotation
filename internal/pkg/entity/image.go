package entity

type ImageStatus string

const (
	ImagePending  ImageStatus = "PENDING"
	ImageApproved ImageStatus = "APPROVED"
)

const (
	ImageSourceIBeetle   = "ibeetle"
	ImageSourceCommunity = "community"
)

// ImageMetadata is the public view of an image.
type ImageMetadata struct {
	ID     string      `json:"id"`
	Status ImageStatus `json:"status"`
}

// ImageDoc is the stored record, with the private fields.
type ImageDoc struct {
	ID        string      `json:"id"`
	Status    ImageStatus `json:"status"`
	Source    string      `json:"source"`
	Filepath  string      `json:"filepath,omitempty"`
	Watermark string      `json:"watermark,omitempty"`
}

func (d ImageDoc) Public() ImageMetadata { return ImageMetadata{ID: d.ID, Status: d.Status} }
