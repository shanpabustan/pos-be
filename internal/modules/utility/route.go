package utility

import "golang-template-v3.2/internal/modules"

// encrypt-data / decrypt-data are served by the template
// (routers/app_route.go -> pkg/services/data_encryption); only the extra
// dev helper lives here.
func (m *Module) RegisterRoutes(r modules.Routers) {
	r.Public.Group("/utility").Post("/hash-password", m.ctl.HashPassword)
}
