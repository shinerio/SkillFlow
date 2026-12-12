package link

// Links implements the app-layer link port using the package helpers.
type Links struct{}

func (Links) Create(target, linkPath string) error  { return Create(target, linkPath) }
func (Links) IsLink(path string) bool               { return IsLink(path) }
func (Links) PointsTo(linkPath, target string) bool { return PointsTo(linkPath, target) }