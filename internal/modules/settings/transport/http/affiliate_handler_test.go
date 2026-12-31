package settingshttp

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	settingsapp "github.com/dujiao-next/internal/modules/settings/application"
	"github.com/dujiao-next/internal/shared/jsonmap"
	"github.com/gin-gonic/gin"
)

type affiliateSettingsStore struct{ value jsonmap.JSON }

func (s *affiliateSettingsStore) GetByKey(string) (jsonmap.JSON, bool, error) {
	return s.value, s.value != nil, nil
}

func (s *affiliateSettingsStore) Upsert(_ string, value jsonmap.JSON) (jsonmap.JSON, error) {
	s.value = value
	return value, nil
}

func TestAffiliateWalletTransferSettingsHTTP(t *testing.T) {
	gin.SetMode(gin.TestMode)
	store := &affiliateSettingsStore{}
	handler := NewAffiliateHandler(settingsapp.NewService(store))
	save := func(body string, wantCode int) {
		t.Helper()
		recorder := httptest.NewRecorder()
		context, _ := gin.CreateTestContext(recorder)
		context.Request = httptest.NewRequest(http.MethodPut, "/api/v1/admin/settings/affiliate", strings.NewReader(body))
		handler.UpdateAffiliate(context)
		var result struct {
			StatusCode int `json:"status_code"`
		}
		if err := json.Unmarshal(recorder.Body.Bytes(), &result); err != nil || result.StatusCode != wantCode {
			t.Fatalf("save %s: got %s, expected code %d: %v", body, recorder.Body.String(), wantCode, err)
		}
	}
	save(`{"enabled":true,"wallet_transfer_enabled":false,"min_wallet_transfer_amount":2.01,"wallet_transfer_bonus_percent":5.15}`, 0)
	save(`{"enabled":true,"commission_rate":10}`, 0)
	save(`{"wallet_transfer_enabled":false,"min_wallet_transfer_amount":0,"wallet_transfer_bonus_percent":0}`, 400)
	save(`{"wallet_transfer_bonus_percent":5.001}`, 400)
	if store.value["commission_rate"] != 10.0 || store.value["wallet_transfer_enabled"] != false ||
		store.value["min_wallet_transfer_amount"] != 2.01 || store.value["wallet_transfer_bonus_percent"] != 5.15 {
		t.Fatalf("unexpected stored affiliate config: %+v", store.value)
	}
}
