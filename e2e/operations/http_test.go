package operations_test

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/0uiYu/api-project/controller"
	"github.com/0uiYu/api-project/router"
	"github.com/gin-gonic/gin"
)

func TestOperationsAdminRoutes(t *testing.T) {
	gin.SetMode(gin.TestMode)
	app := gin.New()
	router.SetApiRouter(app)
	for _, path := range []string{"operations", "user-growth", "funding", "realtime"} {
		w := httptest.NewRecorder()
		app.ServeHTTP(w, httptest.NewRequest(http.MethodGet, "/api/admin/analytics/"+path, nil))
		if w.Code != http.StatusUnauthorized {
			t.Errorf("%s: anonymous request returned HTTP %d", path, w.Code)
		}
	}
}

func TestOperationsInvalidDates(t *testing.T) {
	gin.SetMode(gin.TestMode)
	app := gin.New()
	app.GET("/", controller.OperationsSnapshot)
	for _, q := range []string{"", "from=2025-01-02&to=2025-01-01", "from=2025-01-01&to=2025-04-01", "from=2099-01-01&to=2099-01-01", "from=2025-02-30&to=2025-03-01"} {
		w := httptest.NewRecorder()
		app.ServeHTTP(w, httptest.NewRequest(http.MethodGet, "/?"+q, nil))
		var result struct{ Success *bool }
		if err := json.Unmarshal(w.Body.Bytes(), &result); err != nil || result.Success == nil || *result.Success {
			t.Errorf("expected %q to be rejected, got %s", q, w.Body)
		}
	}
}
