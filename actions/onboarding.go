package actions

import (
	"app/models"
)

// OnboardingState is where the user is in onboarding, with what they've told us so far.
type OnboardingState struct {
	Step          string           `json:"step"`
	Completed     []string         `json:"completed"`
	Profile       *models.Resume   `json:"profile"`
	Market        *models.Market   `json:"market"`
	SearchProfile *models.Search   `json:"searchProfile"`
	Autonomy      *models.Autonomy `json:"autonomy"`
}

func OnboardingStateOf(w *models.Workspace) OnboardingState {
	state := OnboardingState{Step: w.OnboardingStep, Completed: w.OnboardingDone.V}
	if state.Completed == nil {
		state.Completed = []string{}
	}
	if w.Resume != nil {
		state.Profile = &w.Resume.V
	}
	if w.Market != nil {
		state.Market = &w.Market.V
	}
	if w.Search != nil {
		state.SearchProfile = &w.Search.V
	}
	if w.Settings != nil && w.HasDone("autonomy") {
		state.Autonomy = &w.Settings.V.Autonomy
	}

	return state
}
