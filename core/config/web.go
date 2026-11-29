package config

// WebAccessTokenHash returns the persisted web access token hash, or an empty
// string when no token has been set in config_local.json.
func (s *Service) WebAccessTokenHash() string {
	local := s.loadLocal()
	if local.Web == nil {
		return ""
	}
	return local.Web.AccessTokenHash
}

// SetWebAccessTokenHash replaces the persisted web access token hash. An
// empty hash removes the namespace value. Callers must pass a hash produced
// by websettings.HashToken, never a raw token.
func (s *Service) SetWebAccessTokenHash(hash string) error {
	local := s.loadLocal()
	if hash == "" {
		local.Web = nil
	} else {
		local.Web = &WebLocalSettings{AccessTokenHash: hash}
	}
	return s.saveLocal(local)
}
