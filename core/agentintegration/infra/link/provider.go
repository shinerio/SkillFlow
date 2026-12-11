package link

// Links implements the app-layer link port using the package helpers.
type Links struct{}

func (Links) Create(target, linkPath string) error { return Create(target, linkPath) }
func (Links) IsLink(path string) bool              { return IsLink(path) }
func (Links) Resolve(linkPath string) (string, error) {
	return Resolve(linkPath)
}
func (Links) PointsTo(linkPath, target string) bool { return PointsTo(linkPath, target) }
func (Links) Remove(linkPath string) error          { return Remove(linkPath) }