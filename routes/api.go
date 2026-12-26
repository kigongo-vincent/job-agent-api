package routes

import (
	"app/handlers/agentactivity"
	"app/handlers/answerhelp"
	"app/handlers/jobwebsearches"
	"app/handlers/lookups"
	laravel "go.laravel.com"
	"go.laravel.com/auth"
	"go.laravel.com/config"
	"go.laravel.com/routing"
	"go.laravel.com/web"

	"app/handlers/account"
	"app/handlers/activationresends"
	"app/handlers/activations"
	adminai "app/handlers/admin/ai"
	adminaimodels "app/handlers/admin/aimodels"
	adminaitests "app/handlers/admin/aitests"
	adminaiusers "app/handlers/admin/aiusers"
	adminapplications "app/handlers/admin/applications"
	admincompanies "app/handlers/admin/companies"
	admincrawler "app/handlers/admin/crawler"
	admincrawlerruns "app/handlers/admin/crawlerruns"
	adminfeedback "app/handlers/admin/feedback"
	adminjobs "app/handlers/admin/jobs"
	adminoverview "app/handlers/admin/overview"
	adminsecrets "app/handlers/admin/secrets"
	adminsystem "app/handlers/admin/system"
	adminuseremails "app/handlers/admin/useremails"
	adminusers "app/handlers/admin/users"
	"app/handlers/aiusage"
	"app/handlers/applicationforms"
	"app/handlers/applications"
	"app/handlers/applicationsendnows"
	"app/handlers/applicationsends"
	"app/handlers/autoanswers"
	"app/handlers/checklistitems"
	"app/handlers/commonanswers"
	"app/handlers/coverletterfiles"
	"app/handlers/coverletters"
	"app/handlers/cvreadings"
	"app/handlers/documentdrivecopies"
	"app/handlers/documentfiles"
	"app/handlers/documentrestores"
	"app/handlers/documents"
	"app/handlers/drafts"
	"app/handlers/drivedocuments"
	"app/handlers/drivepicker"
	"app/handlers/drivepickertokens"
	"app/handlers/feedback"
	"app/handlers/formanswers"
	"app/handlers/formoutcomes"
	"app/handlers/formpages"
	"app/handlers/googleaccess"
	"app/handlers/googlelogin"
	"app/handlers/googletestemails"
	"app/handlers/googletestevents"
	"app/handlers/home"
	"app/handlers/insights"
	"app/handlers/interviews"
	"app/handlers/jobapplications"
	"app/handlers/jobs"
	"app/handlers/marketdetections"
	"app/handlers/markets"
	"app/handlers/onboarding"
	"app/handlers/onboardingcompletions"
	"app/handlers/passwordresetlinks"
	"app/handlers/passwordresets"
	"app/handlers/preferences"
	"app/handlers/prep"
	"app/handlers/profile"
	"app/handlers/registrations"
	"app/handlers/rolesuggestions"
	"app/handlers/sentanswers"
	"app/handlers/sessions"
	"app/handlers/settings"
	"app/handlers/stories"
	"app/handlers/topics"
	"app/handlers/writingimprovements"
	"app/support/guards"
)

// API serves the web app under /api/v1. It signs in with a session cookie, so
// these routes run the session, CSRF, and auth middleware (see bootstrap/app.go).
func API(route *routing.Router, cfg *config.Config) {
	route.Get("/version", version)

	route.Get("/auth/session", sessions.Show)
	route.Post("/auth/login", sessions.Store)
	route.Post("/auth/logout", sessions.Destroy)
	route.Post("/auth/register", registrations.Store)
	route.Post("/auth/activate", activations.Store)
	route.Post("/auth/resend-activation", activationresends.Store)
	route.Post("/auth/forgot-password", passwordresetlinks.Store)
	route.Post("/auth/reset-password", passwordresets.Store)
	route.Get("/auth/google/start", googlelogin.Redirect)
	route.Get("/auth/google/callback", googlelogin.Callback)
	route.Get("/integrations/google/connect", googlelogin.Connect)
	route.Post("/feedback", feedback.Store)

	route.Middleware(auth.Authenticate{}, guards.Active{}).Group(func(route *routing.Router) {
		route.Get("/onboarding", onboarding.Show)
		route.Patch("/onboarding", onboarding.Update)
		route.Post("/onboarding/cv", onboarding.StoreCV)
		route.Post("/onboarding/cv/drive", onboarding.StoreDriveCV)
		route.Post("/onboarding/manual-profile", onboarding.StoreManual)
		route.Put("/onboarding/profile", onboarding.UpdateProfile)
		route.Put("/onboarding/market", onboarding.UpdateMarket)
		route.Put("/onboarding/search-profile", onboarding.UpdateSearch)
		route.Put("/onboarding/autonomy", onboarding.UpdateAutonomy)
		route.Post("/onboarding/complete", onboardingcompletions.Store)

		route.Get("/markets", markets.Index)
		route.Get("/markets/detect", marketdetections.Show)
		route.Get("/roles/suggest", rolesuggestions.Index)

		route.Post("/integrations/google/authorize", googleaccess.Store)
		route.Post("/integrations/google/revoke", googleaccess.Destroy)
		route.Post("/integrations/google/test-email", googletestemails.Store)
		route.Get("/agent/activities", agentactivity.Index)
		route.Get("/agent/stream", agentactivity.Stream)
		route.Post("/jobs/web-search", jobwebsearches.Store)
		route.Get("/ai/usage", aiusage.Show)
		route.Get("/integrations/google/picker", drivepicker.Show)
		route.Post("/integrations/google/picker/token", drivepickertokens.Store)
		route.Post("/documents/drive", drivedocuments.Store)
		route.Post("/documents/{document}/drive", documentdrivecopies.Store)
		route.Post("/integrations/google/test-event", googletestevents.Store)

		route.Get("/home/summary", home.Show)

		route.Get("/profile", profile.Show)
		route.Put("/profile", profile.Update)
		route.Post("/profile/cv-reading", cvreadings.Store)
		route.Post("/writing-improvements", writingimprovements.Store)
		route.Get("/preferences", preferences.Show)
		route.Put("/preferences", preferences.Update)
		route.Get("/common-answers", commonanswers.Show)
		route.Put("/common-answers", commonanswers.Update)

		route.Get("/documents", documents.Index)
		route.Post("/documents", documents.Store)
		route.Patch("/documents/{document}", documents.Update)
		route.Delete("/documents/{document}", documents.Destroy)
		route.Post("/documents/{document}/restore", documentrestores.Store)
		route.Get("/documents/{document}/file", documentfiles.Show)

		route.Get("/jobs", jobs.Index)
		route.Get("/jobs/{job}", jobs.Show)
		route.Patch("/jobs/{job}", jobs.Update)
		route.Post("/jobs/{job}/apply", jobapplications.Store)
		route.Delete("/jobs/{job}/apply", jobapplications.Destroy)

		route.Get("/applications", applications.Index)
		route.Post("/applications", applications.Store)
		route.Delete("/applications", applications.DestroyMany)
		route.Get("/applications/{application}", applications.Show)
		route.Patch("/applications/{application}", applications.Update)
		route.Delete("/applications/{application}", applications.Destroy)
		route.Get("/applications/{application}/draft", drafts.Show)
		route.Put("/applications/{application}/draft", drafts.Update)
		route.Post("/applications/{application}/cover-letter", coverletters.Store)
		route.Put("/applications/{application}/cover-letter", coverletters.Update)
		route.Delete("/applications/{application}/cover-letter", coverletters.Destroy)
		route.Get("/applications/{application}/cover-letter/pdf", coverletterfiles.Show)
		route.Post("/applications/{application}/send", applicationsends.Store)
		route.Post("/applications/{application}/form", applicationforms.Store)
		route.Get("/applications/{application}/form/picture", applicationforms.Show)
		route.Get("/applications/{application}/form-page", formpages.Show)
		route.Post("/applications/{application}/auto-answers", autoanswers.Store)
		// Every option of every list counts as a field, and a list of countries has hundreds.
		route.Post("/applications/{application}/form-answers", formanswers.Store).Limits(web.Limits{Fields: 50_000})
		route.Post("/applications/{application}/answer-help", answerhelp.Store).Limits(web.Limits{Fields: 50_000})
		route.Post("/applications/{application}/lookups", lookups.Store)
		route.Post("/applications/{application}/sent-answers", sentanswers.Store)
		route.Post("/applications/{application}/form-outcomes", formoutcomes.Store)
		route.Post("/applications/{application}/send-now", applicationsendnows.Store)

		route.Get("/prep", prep.Show)
		route.Delete("/prep/interviews/{interview}", interviews.Destroy)
		route.Patch("/prep/interviews/{interview}/checklist/{item}", checklistitems.Update)
		route.Post("/prep/stories", stories.Store)
		route.Put("/prep/stories/{story}", stories.Update)
		route.Delete("/prep/stories/{story}", stories.Destroy)
		route.Post("/prep/topics", topics.Store)
		route.Patch("/prep/topics/{topic}", topics.Update)
		route.Delete("/prep/topics/{topic}", topics.Destroy)

		route.Get("/insights", insights.Show)

		route.Get("/settings", settings.Show)
		route.Put("/settings", settings.Update)

		route.Delete("/account", account.Destroy)

		route.Middleware(guards.Admin{}).Group(admin)
	})
}

func admin(route *routing.Router) {
	route.Get("/admin/overview", adminoverview.Show)
	route.Get("/admin/system", adminsystem.Show)

	route.Get("/admin/users", adminusers.Index)
	route.Get("/admin/users/{user}", adminusers.Show)
	route.Patch("/admin/users/{user}", adminusers.Update)
	route.Delete("/admin/users/{user}", adminusers.Destroy)
	route.Post("/admin/users/{user}/emails", adminuseremails.Store)

	route.Get("/admin/jobs", adminjobs.Index)
	route.Post("/admin/jobs", adminjobs.Store)
	route.Put("/admin/jobs/{job}", adminjobs.Update)
	route.Delete("/admin/jobs/{job}", adminjobs.Destroy)

	route.Get("/admin/companies", admincompanies.Index)
	route.Post("/admin/companies", admincompanies.Store)
	route.Put("/admin/companies/{company}", admincompanies.Update)
	route.Delete("/admin/companies/{company}", admincompanies.Destroy)

	route.Get("/admin/applications", adminapplications.Index)

	route.Get("/admin/ai", adminai.Show)
	route.Patch("/admin/ai", adminai.Update)
	route.Patch("/admin/ai/users/{user}", adminaiusers.Update)
	route.Post("/admin/ai/test", adminaitests.Store)
	route.Post("/admin/ai/models", adminaimodels.Store)
	route.Get("/admin/secrets", adminsecrets.Index)
	route.Put("/admin/secrets/{name}", adminsecrets.Update)
	route.Delete("/admin/secrets/{name}", adminsecrets.Destroy)

	route.Get("/admin/crawler", admincrawler.Show)
	route.Patch("/admin/crawler", admincrawler.Update)
	route.Post("/admin/crawler/runs", admincrawlerruns.Store)
	route.Get("/admin/crawler/runs/{run}", admincrawlerruns.Show)
	route.Delete("/admin/crawler/runs/{run}", admincrawlerruns.Destroy)

	route.Get("/admin/feedback", adminfeedback.Index)
	route.Delete("/admin/feedback/{feedback}", adminfeedback.Destroy)
}

func version(*web.Request) *web.Response {
	return web.JSON(map[string]string{"laravel": laravel.Version})
}
