package routers

import (
	"net/http"

	global "golang-template-v3.2/pkg/global/json_response"
	loggerV1 "golang-template-v3.2/pkg/middleware/logger/v1"
	crlDataEncryptionV1 "golang-template-v3.2/pkg/services/data_encryption/controller/v1"
	posmms "golang-template-v3.2/internal/app"

	"github.com/gofiber/fiber/v3"
)

func AppRoutes(app *fiber.App) {

	app.Get("/", func(c fiber.Ctx) error {
		loggerV1.SystemLogger("API Health Check", "HealthCheck", "api_health", "HealthCheck", "Success", nil, "API is running...")
		return global.JSONResponseV1(c, "200", "API is running...", http.StatusOK)
	})

	apiV1 := app.Group("/api/v1")
	apiV1.Get("/", func(c fiber.Ctx) error {
		loggerV1.SystemLogger("API V1 Health Check", "system", "api_v1_health", "HealthCheck", "Success", nil, "API version 1 is running...")
		return global.JSONResponseV1(c, "200", "API version 1 is running...", http.StatusOK)
	})

	// UTILITY
	utility := apiV1.Group("/utility")
	utility.Post("/encrypt-data", crlDataEncryptionV1.EncrypDecryptV1)
	utility.Post("/decrypt-data", crlDataEncryptionV1.DecryptDataV1)

	// POS/MMS modules (internal/modules/*), mounted under /api/v1
	posmms.MustMount(apiV1)
}
