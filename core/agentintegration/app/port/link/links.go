package link

// Links is the platform link capability used by install operations.
type Links interface {
	Create(target, linkPath string) error
	IsLink(path string) bool
	Resolve(linkPath string) (string, error)
	PointsTo(linkPath, target string) bool
	Remove(linkPath string) error
}