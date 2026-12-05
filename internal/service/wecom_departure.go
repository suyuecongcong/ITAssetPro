package service

import (
	"strings"

	"ITAssetPro/internal/model"
)

// syncWeComDepartures compares a successful company-wide member list with local bindings.
// Partial or interrupted syncs reconcile only the employment states actually observed.
func syncWeComDepartures(active, departed map[string]bool, completeCompanyRead bool, previousBindings []model.WxUser) (int, int, error) {
	current := make(map[string]bool, len(active))
	confirmedDeparted := make(map[string]bool, len(departed))
	for id, present := range active {
		if present {
			current[strings.ToLower(strings.TrimSpace(id))] = true
		}
	}
	for id, confirmed := range departed {
		if confirmed {
			id = strings.ToLower(strings.TrimSpace(id))
			confirmedDeparted[id] = true
			delete(current, id)
		}
	}
	previous := make(map[int64]string, len(previousBindings))
	for _, binding := range previousBindings {
		previous[binding.UserID] = strings.ToLower(strings.TrimSpace(binding.WxUserID))
	}

	var bindings []model.WxUser
	if err := model.DB.Find(&bindings).Error; err != nil {
		return 0, 0, err
	}
	eligible := make([]model.WxUser, 0, len(bindings))
	for _, binding := range bindings {
		id := strings.ToLower(strings.TrimSpace(binding.WxUserID))
		if id == "" {
			continue
		}
		priorID, existed := previous[binding.UserID]
		if current[id] || confirmedDeparted[id] || (completeCompanyRead && existed && priorID == id) {
			eligible = append(eligible, binding)
		}
	}
	deleted, inactivated := reconcileWeComEmployment(eligible, current)
	return deleted, inactivated, nil
}
