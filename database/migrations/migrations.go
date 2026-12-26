package migrations

import "go.laravel.com/db"

var All = []db.Migration{
	{Name: "0001_01_01_000000_create_users_table", Run: createUsersTable},
	{Name: "0001_01_01_000001_create_sessions_table", Run: createSessionsTable},
	{Name: "0001_01_01_000002_create_cache_table", Run: createCacheTable},
	{Name: "0001_01_01_000003_create_jobs_table", Run: createJobsTable},
	{Name: "2026_12_17_000000_add_njia_fields_to_users_table", Run: addNjiaFieldsToUsersTable},
	{Name: "2026_12_17_000001_create_account_tokens_table", Run: createAccountTokensTable},
	{Name: "2026_12_17_000002_create_workspaces_table", Run: createWorkspacesTable},
	{Name: "2026_12_17_000003_create_companies_table", Run: createCompaniesTable},
	{Name: "2026_12_17_000004_create_job_postings_table", Run: createJobPostingsTable},
	{Name: "2026_12_17_000005_create_job_matches_table", Run: createJobMatchesTable},
	{Name: "2026_12_17_000006_create_applications_table", Run: createApplicationsTable},
	{Name: "2026_12_17_000007_create_documents_table", Run: createDocumentsTable},
	{Name: "2026_12_17_000008_create_prep_tables", Run: createPrepTables},
	{Name: "2026_12_17_000009_create_feedback_table", Run: createFeedbackTable},
	{Name: "2026_12_17_000010_add_admin_fields_to_users_table", Run: addAdminFieldsToUsersTable},
	{Name: "2026_12_18_000011_add_gmail_fields_to_applications_table", Run: addGmailFieldsToApplicationsTable},
	{Name: "2026_12_18_000012_add_external_id_to_job_postings_table", Run: addExternalIDToJobPostingsTable},
	{Name: "2026_12_18_000013_create_crawler_tables", Run: createCrawlerTables},
	{Name: "2026_12_18_000014_create_ai_tables", Run: createAITables},
	{Name: "2026_12_18_000015_add_drive_fields", Run: addDriveFields},
	{Name: "2026_12_18_000016_add_ai_provider_and_secrets", Run: addAIProviderAndSecrets},
	{Name: "2026_12_18_000017_add_send_at_to_applications_table", Run: addSendAtToApplicationsTable},
	{Name: "2026_12_18_000018_create_agent_activities_table", Run: createAgentActivitiesTable},
	{Name: "2026_12_19_000019_add_google_off_to_users_table", Run: addGoogleOffToUsersTable},
	{Name: "2026_12_19_000020_store_whole_postings", Run: storeWholePostings},
	{Name: "2026_12_19_000021_explain_matches", Run: explainMatches},
	{Name: "2026_12_19_000022_store_how_to_apply", Run: storeHowToApply},
	{Name: "2026_12_26_000023_store_common_answers", Run: storeCommonAnswers},
}
