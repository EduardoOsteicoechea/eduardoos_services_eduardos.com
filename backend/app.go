package main

import (
	"log/slog"
	"net/http"
	"os"
	"strings"
	"sync"
	"time"
)

type App struct {
	cfg                   config
	log                   *slog.Logger
	store                 DataStore
	scrib                 ScribStore
	scribStreak           ScribStreakStore
	pamphlet              PamphletStore
	mailer                Mailer
	chat                  map[string]ChatClient
	audit                 *auditStore
	dummyHash             string
	loginIPLimit          *limiter
	loginIDLimit          *limiter
	registerLimit         *limiter
	resendIPLimit         *limiter
	resendIDLimit         *limiter
	resetIPLimit          *limiter
	resetIDLimit          *limiter
	refreshLimit          *limiter
	profileLimit          *limiter
	emailAdminLimit       *limiter
	emailSiteLimit        *limiter
	aiAdminLimit          *limiter
	aiSiteLimit           *limiter
	chatIPLimit           *limiter
	chatUserLimit         *limiter
	voice                 *voiceManager
	voiceSTT              STTEngine
	voiceTTS              TTSEngine
	voiceIPLimit          *limiter
	voiceUserLimit        *limiter
	voiceSpeakLimit       *limiter
	voiceInterpret        *limiter
	inviteOTPLimit        *limiter
	inviteVerifyLim       *limiter
	apiKeyLimit           *limiter
	ordinatoLimit         *limiter
	publisherLimit        *limiter
	revisionOCRLimit      *limiter
	progressOCRLimit      *limiter
	materialExtractLimit  *limiter
	ereport               *ereportFS
	evoiceMeta            evoiceMetaStore
	evoiceFS              *evoiceFS
	evoiceJobs            *evoiceJobStore
	homescool             HomescoolStore
	progress              HomescoolProgressStore
	eoschoolCurriculum    EoschoolCurriculumProgressStore
	homeworkInk           EoschoolHomeworkInkStore
	homeworkLock          EoschoolHomeworkLockStore
	curriculumMaterials   EoschoolCurriculumMaterialsStore
	curriculumMaterialsFS *eoschoolCurriculumMaterialsFS
	eoschoolStudentsFS    *eoschoolCurriculumStudentsFS
	curriculumTutors      EoschoolCurriculumTutorStore
	progressFS            *homescoolProgressFS
	eoproject             eoprojectStore
	eoprojectFS           *eoprojectFS
	eeyes                 eeyesStore
	eeyesFS               *eeyesFS
	eeyesPairIPLimit      *limiter
	eeyesWake             *eeyesWaker
	eeyesCollapseMu       sync.Mutex
	failClosedEnt         bool
	sessionCache          *sessionCache
}

func newApp(cfg config) *App {
	return newAppWithStore(cfg, newMemoryStore())
}

func newAppWithStore(cfg config, store DataStore) *App {
	if cfg.JWTSecret == "" {
		cfg.JWTSecret = randomID(32)
	}
	if cfg.MediaRoot == "" {
		cfg.MediaRoot = ".data/media"
	}
	if cfg.EreportMediaRoot == "" {
		cfg.EreportMediaRoot = cfg.MediaRoot + "/ereport"
	}
	if cfg.EvoiceMediaRoot == "" {
		cfg.EvoiceMediaRoot = cfg.MediaRoot + "/evoice"
	}
	if cfg.EoprojectMediaRoot == "" {
		cfg.EoprojectMediaRoot = cfg.MediaRoot + "/eoproject"
	}
	if cfg.EeyesMediaRoot == "" {
		cfg.EeyesMediaRoot = cfg.MediaRoot + "/eeyes"
	}
	if cfg.EeyesReleasesRoot == "" {
		cfg.EeyesReleasesRoot = cfg.MediaRoot + "/../eeyes-releases"
	}
	if cfg.EreportMaxImageBytes <= 0 {
		cfg.EreportMaxImageBytes = defaultMaxImageBytes
	}
	if cfg.EreportMaxImageEdge <= 0 {
		cfg.EreportMaxImageEdge = defaultMaxImageEdge
	}
	if cfg.EreportMaxPayloadBytes <= 0 {
		cfg.EreportMaxPayloadBytes = defaultMaxPayloadBytes
	}
	if cfg.EreportMaxInstallerBytes <= 0 {
		cfg.EreportMaxInstallerBytes = defaultMaxInstallerBytes
	}
	if cfg.EoprojectMaxVideoBytes <= 0 {
		cfg.EoprojectMaxVideoBytes = defaultEoprojectMaxVideoBytes
	}
	if cfg.EoprojectMaxDocumentBytes <= 0 {
		cfg.EoprojectMaxDocumentBytes = defaultEoprojectMaxDocBytes
	}
	cfg.CalvinParagraphsRoot = resolveCalvinParagraphsRoot(cfg.CalvinParagraphsRoot)
	if strings.TrimSpace(cfg.EvoiceMediaRoot) == "" {
		cfg.EvoiceMediaRoot = cfg.MediaRoot + "/evoice"
	}
	if strings.TrimSpace(cfg.EoprojectMediaRoot) == "" {
		cfg.EoprojectMediaRoot = cfg.MediaRoot + "/eoproject"
	}
	if strings.TrimSpace(cfg.EeyesMediaRoot) == "" {
		cfg.EeyesMediaRoot = cfg.MediaRoot + "/eeyes"
	}
	_ = os.MkdirAll(cfg.MediaRoot, 0750)
	_ = os.MkdirAll(cfg.EreportMediaRoot, 0750)
	_ = os.MkdirAll(cfg.EvoiceMediaRoot, 0750)
	_ = os.MkdirAll(cfg.EoprojectMediaRoot, 0750)
	_ = os.MkdirAll(cfg.EeyesMediaRoot, 0750)
	dummy, _ := hashPassword(randomID(16))
	app := &App{
		cfg:                   cfg,
		log:                   newJSONLogger(),
		store:                 store,
		sessionCache:          newSessionCache(),
		scrib:                 openScribStore(store),
		scribStreak:           openScribStreakStore(store),
		pamphlet:              openPamphletStore(store, cfg.MediaRoot),
		homescool:             openHomescoolStore(store, cfg.MediaRoot),
		progress:              newHomescoolProgressStore(store),
		eoschoolCurriculum:    newEoschoolCurriculumProgressStore(store),
		homeworkInk:           newEoschoolHomeworkInkStore(store),
		homeworkLock:          newEoschoolHomeworkLockStore(store),
		curriculumMaterials:   newEoschoolCurriculumMaterialsStore(store),
		curriculumMaterialsFS: newEoschoolCurriculumMaterialsFS(cfg.MediaRoot),
		eoschoolStudentsFS:    newEoschoolCurriculumStudentsFS(cfg.MediaRoot),
		curriculumTutors:      newEoschoolCurriculumTutorStore(store),
		progressFS:            newHomescoolProgressFS(cfg.MediaRoot),
		eoproject:             newEoprojectStoreFromDataStore(store),
		eoprojectFS:           newEoprojectFS(cfg.EoprojectMediaRoot),
		eeyes:                 newEeyesStoreFromDataStore(store),
		eeyesFS:               newEeyesFS(cfg.EeyesMediaRoot),
		eeyesPairIPLimit:      newLimiter(15*time.Minute, 20),
		eeyesWake:             newEeyesWaker(),
		mailer:                smtpMailer{cfg: cfg},
		chat:                  map[string]ChatClient{},
		audit:                 newAuditStore(),
		dummyHash:             dummy,
		loginIPLimit:          newLimiter(15*time.Minute, 5),
		loginIDLimit:          newLimiter(15*time.Minute, 5),
		registerLimit:         newLimiter(time.Hour, 3),
		resendIPLimit:         newLimiter(time.Hour, 3),
		resendIDLimit:         newLimiter(time.Hour, 3),
		resetIPLimit:          newLimiter(time.Hour, 3),
		resetIDLimit:          newLimiter(time.Hour, 3),
		refreshLimit:          newLimiter(time.Minute, 30),
		profileLimit:          newLimiter(time.Hour, 20),
		emailAdminLimit:       newLimiter(emailAdminWindow, 1),
		emailSiteLimit:        newLimiter(emailSiteWindow, emailSiteMax),
		aiAdminLimit:          newLimiter(aiAdminWindow, aiAdminMax),
		aiSiteLimit:           newLimiter(aiSiteWindow, aiSiteMax),
		chatIPLimit:           newLimiter(publicChatWindow, publicChatIPMax),
		chatUserLimit:         newLimiter(publicChatWindow, publicChatUserMax),
		voiceIPLimit:          newLimiter(voiceRateSpace, voiceIPMax),
		voiceUserLimit:        newLimiter(voiceRateSpace, voiceUserMax),
		voiceSpeakLimit:       newLimiter(voiceRateSpace, voiceSpeakMax),
		voiceInterpret:        newLimiter(voiceRateSpace, voiceInterpretMax),
		inviteOTPLimit:        newLimiter(time.Hour, 8),
		inviteVerifyLim:       newLimiter(15*time.Minute, 10),
		apiKeyLimit:           newLimiter(time.Minute, apiKeyRatePerMin),
		ordinatoLimit:         newLimiter(ordinatoProxyWindow, ordinatoProxyMax),
		publisherLimit:        newLimiter(publisherProxyWindow, publisherProxyMax),
		revisionOCRLimit:      newLimiter(homescoolRevisionOCRWindow, homescoolRevisionOCRUserMax),
		progressOCRLimit:      newLimiter(homescoolProgressOCRWindow, homescoolProgressOCRUserMax),
		materialExtractLimit:  newLimiter(eoschoolMaterialExtractWindow, eoschoolMaterialExtractUserMax),
		ereport:               newEreportFS(cfg.EreportMediaRoot),
		evoiceMeta:            newEvoiceMetaFromStore(store),
		evoiceFS:              newEvoiceFS(cfg.EvoiceMediaRoot),
	}
	app.evoiceJobs = newEvoiceJobStore(resolveEvoiceRunner(cfg), app.evoiceMeta, app.evoiceFS, app.log, cfg.MustLog)
	app.voice, app.voiceSTT, app.voiceTTS = resolveVoice(cfg, app.log)
	app.ereport.owner = app.ereportOwnerLookup
	httpClient := newHTTPClient()
	app.chat["deepseek"] = openAICompatClient{
		name:        "deepseek",
		baseURL:     cfg.DeepSeekBaseURL,
		apiKey:      cfg.DeepSeekKey,
		model:       cfg.DeepSeekModel,
		visionModel: cfg.DeepSeekVisionModel,
		http:        httpClient,
	}
	app.chat["openrouter"] = newOpenRouterClient(cfg.OpenRouterKey, cfg.OpenRouterModel, cfg.OpenRouterVisionModel, cfg.OpenRouterBaseURL, httpClient)
	app.chat["kimi"] = openAICompatClient{
		name:    "kimi",
		baseURL: cfg.KimiBaseURL,
		apiKey:  cfg.KimiKey,
		model:   cfg.KimiModel,
		http:    httpClient,
	}
	app.log.Info("ai.providers",
		"deepseek_configured", strings.TrimSpace(cfg.DeepSeekKey) != "",
		"deepseek_model", cfg.DeepSeekModel,
		"deepseek_vision_model", cfg.DeepSeekVisionModel,
		"openrouter_configured", strings.TrimSpace(cfg.OpenRouterKey) != "",
		"openrouter_model", cfg.OpenRouterModel,
		"kimi_configured", strings.TrimSpace(cfg.KimiKey) != "",
		"kimi_model", cfg.KimiModel,
	)
	app.bootstrapAdmin()
	app.maybeSeedHomescoolMaterials()
	app.maybeSeedHomescoolCurriculum()
	return app
}

func (a *App) Handler() http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /health", healthHandler)
	mux.HandleFunc("GET /api/health", healthHandler)
	mux.HandleFunc("GET /api/info", infoHandler)
	mux.HandleFunc("GET /api/auth/csrf", a.csrfHandler)
	mux.HandleFunc("GET /api/auth/me", a.meHandler)
	mux.HandleFunc("POST /api/auth/register", a.registerHandler)
	mux.HandleFunc("POST /api/auth/verify-email", a.verifyEmailHandler)
	mux.HandleFunc("POST /api/auth/resend-verification", a.resendVerificationHandler)
	mux.HandleFunc("POST /api/auth/login", a.loginHandler)
	mux.HandleFunc("POST /api/auth/refresh", a.refreshHandler)
	mux.HandleFunc("POST /api/auth/logout", a.logoutHandler)
	mux.HandleFunc("POST /api/auth/change-password", a.changePasswordHandler)
	mux.HandleFunc("POST /api/auth/request-password-reset", a.requestPasswordResetHandler)
	mux.HandleFunc("POST /api/auth/reset-password", a.resetPasswordHandler)
	mux.HandleFunc("PATCH /api/profile", a.patchProfileHandler)
	mux.HandleFunc("POST /api/profile", a.patchProfileHandler)
	mux.HandleFunc("PATCH /profile", a.patchProfileHandler)
	mux.HandleFunc("POST /profile", a.patchProfileHandler)
	mux.HandleFunc("POST /api/profile/avatar", a.uploadAvatarHandler)
	mux.HandleFunc("DELETE /api/profile/avatar", a.deleteAvatarHandler)
	mux.HandleFunc("GET /api/profile/avatar", a.getAvatarHandler)
	mux.HandleFunc("POST /profile/avatar", a.uploadAvatarHandler)
	mux.HandleFunc("DELETE /profile/avatar", a.deleteAvatarHandler)
	mux.HandleFunc("GET /profile/avatar", a.getAvatarHandler)
	mux.HandleFunc("GET /api/admin/users", a.listUsersHandler)
	mux.HandleFunc("PUT /api/admin/users/{id}/services", a.setUserServicesHandler)
	mux.HandleFunc("PUT /api/admin/users/{id}/articles-default", a.setArticlesDefaultHandler)
	mux.HandleFunc("GET /api/admin/articles", a.listAdminArticlesHandler)
	mux.HandleFunc("PUT /api/admin/articles/{id}", a.setArticlePublicationHandler)
	mux.HandleFunc("POST /api/admin/diagnostics/email-test", a.emailTestHandler)
	mux.HandleFunc("POST /api/admin/diagnostics/ai-chat-test", a.aiChatTestHandler)
	mux.HandleFunc("POST /api/chat", a.publicChatHandler)
	mux.HandleFunc("POST /api/ordinato/runs", a.ordinatoCreateRunHandler)
	mux.HandleFunc("GET /api/ordinato/runs/{id}", a.ordinatoGetRunHandler)
	mux.HandleFunc("GET /api/ordinato/runs/{id}/events", a.ordinatoEventsHandler)
	mux.HandleFunc("POST /api/publisher/publish", a.publisherPublishHandler)
	mux.HandleFunc("GET /api/publisher/jobs/{id}", a.publisherGetJobHandler)
	mux.HandleFunc("POST /api/profile/ask", a.publicChatHandler)

	mux.HandleFunc("GET /api/subscriptions/catalog", a.subscriptionsCatalogHandler)
	mux.HandleFunc("GET /api/subscriptions/entitlements", a.subscriptionsEntitlementsHandler)
	mux.HandleFunc("GET /api/subscriptions/entitlements/preview", a.subscriptionsEntitlementsPreviewHandler)
	mux.HandleFunc("GET /api/subscriptions/access/{serviceID}", a.subscriptionsAccessHandler)
	mux.HandleFunc("GET /api/articles", a.listArticlesHandler)
	mux.HandleFunc("GET /api/articles/{id}/pdf", a.getArticlePDFHandler)
	mux.HandleFunc("GET /api/articles/{id}", a.getArticleHandler)
	mux.HandleFunc("POST /api/payments/intents", a.paymentsCreateIntentHandler)
	mux.HandleFunc("GET /api/payments/status/{intentID}", a.paymentsStatusHandler)
	mux.HandleFunc("GET /api/preferences/{key}", a.preferencesGetHandler)
	mux.HandleFunc("PUT /api/preferences/{key}", a.preferencesPutHandler)

	mux.HandleFunc("GET /api/ereport/access", a.ereportAccessHandler)
	mux.HandleFunc("GET /api/ereport/orgs", a.ereportGetOrgsHandler)
	mux.HandleFunc("POST /api/ereport/orgs", a.ereportCreateOrgHandler)
	mux.HandleFunc("PUT /api/ereport/orgs", a.ereportPutOrgsHandler)
	mux.HandleFunc("GET /api/ereport/orgs/{orgId}", a.ereportGetOrgHandler)
	mux.HandleFunc("DELETE /api/ereport/orgs/{orgId}", a.ereportDeleteOrgHandler)
	mux.HandleFunc("POST /api/ereport/orgs/{orgId}/reports", a.ereportCreateReportHandler)
	mux.HandleFunc("POST /api/ereport/orgs/{orgId}/import", a.ereportImportReportHandler)
	mux.HandleFunc("POST /api/ereport/orgs/{orgId}/invites", a.ereportCreateOrgInviteHandler)
	mux.HandleFunc("GET /api/ereport/orgs/{orgId}/reports/{reportId}", a.ereportGetReportHandler)
	mux.HandleFunc("PUT /api/ereport/orgs/{orgId}/reports/{reportId}", a.ereportPutReportHandler)
	mux.HandleFunc("PATCH /api/ereport/orgs/{orgId}/reports/{reportId}/lock", a.ereportLockReportHandler)
	mux.HandleFunc("PATCH /api/ereport/orgs/{orgId}/reports/{reportId}/site-connector", a.ereportSiteConnectorHandler)
	mux.HandleFunc("DELETE /api/ereport/orgs/{orgId}/reports/{reportId}", a.ereportDeleteReportHandler)
	mux.HandleFunc("POST /api/ereport/orgs/{orgId}/reports/{reportId}/sections", a.ereportPostSectionHandler)
	mux.HandleFunc("PATCH /api/ereport/orgs/{orgId}/reports/{reportId}/sections/{sectionId}", a.ereportPatchSectionHandler)
	mux.HandleFunc("POST /api/ereport/orgs/{orgId}/reports/{reportId}/sections/{sectionId}/groups", a.ereportPostGroupHandler)
	mux.HandleFunc("PATCH /api/ereport/orgs/{orgId}/reports/{reportId}/sections/{sectionId}/groups/{groupId}", a.ereportPatchGroupHandler)
	mux.HandleFunc("POST /api/ereport/orgs/{orgId}/reports/{reportId}/sections/{sectionId}/groups/{groupId}/items", a.ereportPostItemHandler)
	mux.HandleFunc("PATCH /api/ereport/orgs/{orgId}/reports/{reportId}/sections/{sectionId}/groups/{groupId}/items/{itemId}", a.ereportPatchItemHandler)
	mux.HandleFunc("PATCH /api/ereport/orgs/{orgId}/reports/{reportId}/items/{itemId}/lock", a.ereportLockItemHandler)
	mux.HandleFunc("POST /api/ereport/orgs/{orgId}/reports/{reportId}/invites", a.ereportCreateReportInviteHandler)
	mux.HandleFunc("POST /api/ereport/orgs/{orgId}/reports/{reportId}/images", a.ereportUploadImageHandler)
	mux.HandleFunc("GET /api/ereport/orgs/{orgId}/reports/{reportId}/images/{imageId}", a.ereportGetImageHandler)
	mux.HandleFunc("GET /api/ereport/orgs/{orgId}/reports/{reportId}/installer", a.ereportGetInstallerHandler)
	mux.HandleFunc("POST /api/ereport/orgs/{orgId}/reports/{reportId}/installer", a.ereportPostInstallerHandler)
	mux.HandleFunc("GET /api/ereport/orgs/{orgId}/reports/{reportId}/installer/file", a.ereportGetInstallerFileHandler)
	mux.HandleFunc("GET /api/ereport/orgs/{orgId}/reports/{reportId}/history", a.ereportListHistoryHandler)
	mux.HandleFunc("POST /api/ereport/orgs/{orgId}/reports/{reportId}/history", a.ereportCreateHistoryHandler)
	mux.HandleFunc("GET /api/ereport/orgs/{orgId}/reports/{reportId}/history/{snapshotId}", a.ereportGetHistoryHandler)
	mux.HandleFunc("POST /api/ereport/orgs/{orgId}/reports/{reportId}/history/{snapshotId}/restore", a.ereportRestoreHistoryHandler)
	mux.HandleFunc("GET /api/ereport/orgs/{orgId}/reports/{reportId}/branches", a.ereportListBranchesHandler)
	mux.HandleFunc("POST /api/ereport/orgs/{orgId}/reports/{reportId}/branches", a.ereportCreateBranchHandler)
	mux.HandleFunc("POST /api/ereport/orgs/{orgId}/reports/{reportId}/branches/merge", a.ereportMergeOwnerBranchHandler)
	mux.HandleFunc("GET /api/ereport/orgs/{orgId}/reports/{reportId}/branches/{userId}", a.ereportGetBranchHandler)
	mux.HandleFunc("PUT /api/ereport/orgs/{orgId}/reports/{reportId}/branches/{userId}", a.ereportPutBranchHandler)
	mux.HandleFunc("POST /api/ereport/orgs/{orgId}/reports/{reportId}/branches/{userId}/sessions", a.ereportStartBranchSessionHandler)
	mux.HandleFunc("POST /api/ereport/orgs/{orgId}/reports/{reportId}/branches/{userId}/sessions/{sessionId}/stop", a.ereportStopBranchSessionHandler)
	mux.HandleFunc("GET /api/ereport/shared", a.ereportListSharedHandler)
	mux.HandleFunc("GET /api/ereport/shared/orgs/{orgId}/reports/{reportId}", a.ereportGetSharedReportHandler)
	mux.HandleFunc("PUT /api/ereport/shared/orgs/{orgId}/reports/{reportId}", a.ereportPutSharedReportHandler)
	mux.HandleFunc("POST /api/ereport/shared/orgs/{orgId}/reports/{reportId}/images", a.ereportSharedUploadImageHandler)
	mux.HandleFunc("GET /api/ereport/shared/orgs/{orgId}/reports/{reportId}/images/{imageId}", a.ereportSharedGetImageHandler)
	mux.HandleFunc("GET /api/ereport/shared/orgs/{orgId}/reports/{reportId}/installer", a.ereportSharedGetInstallerHandler)
	mux.HandleFunc("GET /api/ereport/shared/orgs/{orgId}/reports/{reportId}/installer/file", a.ereportSharedGetInstallerFileHandler)
	mux.HandleFunc("GET /api/ereport/shared/orgs/{orgId}/reports/{reportId}/branches", a.ereportListBranchesHandler)
	mux.HandleFunc("POST /api/ereport/shared/orgs/{orgId}/reports/{reportId}/branches", a.ereportCreateBranchHandler)
	mux.HandleFunc("POST /api/ereport/shared/orgs/{orgId}/reports/{reportId}/branches/merge", a.ereportMergeOwnerBranchDenied)
	mux.HandleFunc("GET /api/ereport/shared/orgs/{orgId}/reports/{reportId}/branches/{userId}", a.ereportGetBranchHandler)
	mux.HandleFunc("PUT /api/ereport/shared/orgs/{orgId}/reports/{reportId}/branches/{userId}", a.ereportPutBranchHandler)
	mux.HandleFunc("POST /api/ereport/shared/orgs/{orgId}/reports/{reportId}/branches/{userId}/sessions", a.ereportStartBranchSessionHandler)
	mux.HandleFunc("POST /api/ereport/shared/orgs/{orgId}/reports/{reportId}/branches/{userId}/sessions/{sessionId}/stop", a.ereportStopBranchSessionHandler)

	mux.HandleFunc("GET /api/ereport/invites/{inviteId}", a.ereportGetInviteHandler)
	mux.HandleFunc("GET /api/ereport/invites/{inviteId}/report", a.ereportInviteViewReportHandler)
	mux.HandleFunc("GET /api/ereport/invites/{inviteId}/images/{imageId}", a.ereportInviteViewImageHandler)
	mux.HandleFunc("POST /api/ereport/invites/{inviteId}/otp", a.ereportInviteOTPHandler)
	mux.HandleFunc("POST /api/ereport/invites/{inviteId}/verify", a.ereportInviteVerifyHandler)
	mux.HandleFunc("POST /api/ereport/invites/{inviteId}/claim", a.ereportInviteClaimHandler)
	mux.HandleFunc("GET /api/ereport/invite-session", a.ereportInviteSessionHandler)
	mux.HandleFunc("GET /api/ereport/invite-session/reports/{reportId}", a.ereportInviteGetReportHandler)
	mux.HandleFunc("PUT /api/ereport/invite-session/reports/{reportId}", a.ereportInvitePutReportHandler)
	mux.HandleFunc("POST /api/ereport/invite-session/reports/{reportId}/images", a.ereportInviteUploadImageHandler)
	mux.HandleFunc("GET /api/ereport/invite-session/reports/{reportId}/images/{imageId}", a.ereportInviteGetImageHandler)
	mux.HandleFunc("GET /api/ereport/invite-session/reports/{reportId}/installer", a.ereportInviteGetInstallerHandler)
	mux.HandleFunc("GET /api/ereport/invite-session/reports/{reportId}/installer/file", a.ereportInviteGetInstallerFileHandler)

	mux.HandleFunc("GET /api/apikeys", a.listAPIKeysHandler)
	mux.HandleFunc("POST /api/apikeys", a.createAPIKeyHandler)
	mux.HandleFunc("DELETE /api/apikeys/{id}", a.deleteAPIKeyHandler)
	mux.HandleFunc("GET /api/admin/apikeys", a.apiKeysListHandler)
	mux.HandleFunc("POST /api/admin/apikeys", a.apiKeysCreateHandler)
	mux.HandleFunc("DELETE /api/admin/apikeys/{id}", a.apiKeysDeleteHandler)

	mux.HandleFunc("GET /api/v1/docs", a.v1DocsHandler)
	mux.HandleFunc("GET /api/v1/ereport/access", a.withAPIKey(productEreport, a.ereportV1AccessHandler))
	mux.HandleFunc("GET /api/v1/ereport/orgs", a.withAPIKey(productEreport, a.ereportV1OrgsHandler))
	mux.HandleFunc("GET /api/v1/ereport/library", a.withAPIKey(productEreport, a.ereportV1LibraryHandler))
	mux.HandleFunc("GET /api/v1/ereport/orgs/{orgId}/reports", a.withAPIKey(productEreport, a.ereportV1OrgReportsHandler))
	mux.HandleFunc("GET /api/v1/ereport/orgs/{orgId}/reports/{reportId}", a.withEreportV1OrEmbed(a.ereportV1GetReportHandler))
	mux.HandleFunc("POST /api/v1/ereport/orgs/{orgId}/reports/{reportId}", a.withAPIKey(productEreport, a.ereportV1PostReportHandler))
	mux.HandleFunc("GET /api/v1/ereport/orgs/{orgId}/reports/{reportId}/branches", a.withAPIKey(productEreport, a.ereportV1ListBranchesHandler))
	mux.HandleFunc("POST /api/v1/ereport/orgs/{orgId}/reports/{reportId}/branches", a.withAPIKey(productEreport, a.ereportV1CreateBranchHandler))
	mux.HandleFunc("GET /api/v1/ereport/orgs/{orgId}/reports/{reportId}/branches/compare", a.withAPIKey(productEreport, a.ereportV1CompareBranchesHandler))
	mux.HandleFunc("GET /api/v1/ereport/orgs/{orgId}/reports/{reportId}/branches/{userId}", a.withAPIKey(productEreport, a.ereportV1GetBranchHandler))
	mux.HandleFunc("POST /api/v1/ereport/orgs/{orgId}/reports/{reportId}/sections", a.withAPIKey(productEreport, a.ereportV1PostSectionHandler))
	mux.HandleFunc("PATCH /api/v1/ereport/orgs/{orgId}/reports/{reportId}/sections/{sectionId}", a.withAPIKey(productEreport, a.ereportV1PatchSectionHandler))
	mux.HandleFunc("POST /api/v1/ereport/orgs/{orgId}/reports/{reportId}/sections/{sectionId}/groups", a.withAPIKey(productEreport, a.ereportV1PostGroupHandler))
	mux.HandleFunc("PATCH /api/v1/ereport/orgs/{orgId}/reports/{reportId}/sections/{sectionId}/groups/{groupId}", a.withAPIKey(productEreport, a.ereportV1PatchGroupHandler))
	mux.HandleFunc("POST /api/v1/ereport/orgs/{orgId}/reports/{reportId}/sections/{sectionId}/groups/{groupId}/items", a.withAPIKey(productEreport, a.ereportV1PostItemHandler))
	mux.HandleFunc("PATCH /api/v1/ereport/orgs/{orgId}/reports/{reportId}/sections/{sectionId}/groups/{groupId}/items/{itemId}", a.withEreportV1OrEmbed(a.ereportV1PatchItemHandler))
	mux.HandleFunc("DELETE /api/v1/ereport/orgs/{orgId}/reports/{reportId}/sections/{sectionId}/groups/{groupId}/items/{itemId}", a.withEreportV1OrEmbed(a.ereportV1DeleteItemHandler))
	mux.HandleFunc("POST /api/v1/ereport/orgs/{orgId}/reports/{reportId}/images", a.withEreportV1OrEmbed(a.ereportV1UploadImageHandler))
	mux.HandleFunc("GET /api/v1/ereport/orgs/{orgId}/reports/{reportId}/images/{imageId}", a.withEreportV1OrEmbed(a.ereportV1GetImageHandler))
	mux.HandleFunc("POST /api/v1/ereport/embed-token", a.withAPIKey(productEreport, a.ereportV1EmbedTokenHandler))
	mux.HandleFunc("GET /api/v1/ereport/embed/state", a.withEreportEmbedAuth(a.ereportV1EmbedStateHandler))
	mux.HandleFunc("POST /api/v1/ereport/embed/quick-issue", a.withEreportEmbedAuth(a.ereportV1EmbedQuickIssueHandler))
	mux.HandleFunc("GET /api/v1/homescool/access", a.withAPIKey(productHomescool, a.homescoolV1AccessHandler))
	mux.HandleFunc("GET /api/v1/homescool/materials", a.withAPIKey(productHomescool, a.homescoolV1ListMaterialsHandler))
	mux.HandleFunc("GET /api/v1/homescool/materials/{materialId}", a.withAPIKey(productHomescool, a.homescoolV1GetMaterialHandler))
	mux.HandleFunc("POST /api/v1/homescool/materials", a.withAPIKey(productHomescool, a.homescoolV1PostMaterialHandler))
	mux.HandleFunc("DELETE /api/v1/homescool/materials/{materialId}", a.withAPIKey(productHomescool, a.homescoolV1DeleteMaterialHandler))
	mux.HandleFunc("GET /api/v1/homescool/students", a.withAPIKey(productHomescool, a.homescoolV1StudentsHandler))
	mux.HandleFunc("GET /api/v1/homescool/progress", a.withAPIKey(productHomescool, a.homescoolV1ProgressHandler))
	mux.HandleFunc("PATCH /api/v1/homescool/progress/sections", a.withAPIKey(productHomescool, a.homescoolV1SectionHandler))
	mux.HandleFunc("GET /api/v1/homescool/activities/photo", a.withAPIKey(productHomescool, a.homescoolV1ActivityPhotoHandler))
	mux.HandleFunc("POST /api/v1/homescool/activities/photo", a.withAPIKey(productHomescool, a.homescoolV1ActivityPhotoHandler))
	mux.HandleFunc("PUT /api/v1/homescool/activities/record", a.withAPIKey(productHomescool, a.homescoolV1ActivityRecordHandler))
	mux.HandleFunc("GET /api/v1/epam/access", a.withAPIKey(productEpam, a.epamV1AccessHandler))
	mux.HandleFunc("GET /api/v1/epam/epams", a.withAPIKey(productEpam, a.epamV1ListHandler))
	mux.HandleFunc("GET /api/v1/epam/epams/{id}", a.withAPIKey(productEpam, a.epamV1GetHandler))
	mux.HandleFunc("POST /api/v1/epam/epams", a.withAPIKey(productEpam, a.epamV1CreateHandler))
	mux.HandleFunc("PUT /api/v1/epam/epams/{id}", a.withAPIKey(productEpam, a.epamV1UpdateHandler))
	mux.HandleFunc("PATCH /api/v1/epam/epams/{id}/publication", a.withAPIKey(productEpam, a.epamV1PublicationHandler))

	mux.HandleFunc("GET /api/latin/calvins-institutes", a.latinCalvinsInstitutesHandler)
	mux.HandleFunc("GET /api/latin/calvins-institutes/paragraphs", a.latinCalvinsParagraphsHandler)
	mux.HandleFunc("GET /api/latin/calvins-institutes/paragraphs/chapters/{book}/{chapter}", a.latinCalvinsParagraphChapterHandler)

	mux.HandleFunc("GET /api/scrib/library", a.scribGetLibraryHandler)
	mux.HandleFunc("PUT /api/scrib/library", a.scribReorderLibraryHandler)
	mux.HandleFunc("POST /api/scrib/books", a.scribCreateBookHandler)
	mux.HandleFunc("GET /api/scrib/books/{bookId}", a.scribGetBookHandler)
	mux.HandleFunc("PUT /api/scrib/books/{bookId}", a.scribRenameBookHandler)
	mux.HandleFunc("DELETE /api/scrib/books/{bookId}", a.scribDeleteBookHandler)
	mux.HandleFunc("POST /api/scrib/books/{bookId}/sheets", a.scribCreateSheetHandler)
	mux.HandleFunc("GET /api/scrib/books/{bookId}/sheets/{sheetId}", a.scribGetSheetHandler)
	mux.HandleFunc("PUT /api/scrib/books/{bookId}/sheets/{sheetId}", a.scribPutSheetHandler)
	mux.HandleFunc("DELETE /api/scrib/books/{bookId}/sheets/{sheetId}", a.scribDeleteSheetHandler)
	mux.HandleFunc("POST /api/scrib/books/{bookId}/sheets/{sheetId}/move", a.scribMoveSheetHandler)
	mux.HandleFunc("POST /api/scrib/print/pdf", a.scribPrintPDFHandler)
	mux.HandleFunc("GET /api/scrib/streak/config", a.scribStreakGetConfigHandler)
	mux.HandleFunc("PUT /api/scrib/streak/config", a.scribStreakPutConfigHandler)
	mux.HandleFunc("GET /api/scrib/streak/today", a.scribStreakGetTodayHandler)
	mux.HandleFunc("GET /api/scrib/streak/days", a.scribStreakListDaysHandler)
	mux.HandleFunc("GET /api/scrib/streak/days/{date}", a.scribStreakGetDayHandler)
	mux.HandleFunc("POST /api/scrib/streak/days/{date}/complete", a.scribStreakCompleteDayHandler)
	mux.HandleFunc("GET /api/scrib/streak/stats", a.scribStreakStatsHandler)
	mux.HandleFunc("GET /api/scrib/streak/snapshots/{snapshotId}", a.scribStreakGetSnapshotHandler)

	mux.HandleFunc("GET /api/epams/series-tree", a.listEpamSeriesTreeHandler)
	mux.HandleFunc("GET /api/epams/catalog", a.listEpamCatalogHandler)
	mux.HandleFunc("POST /api/epams/series", a.createEpamSeriesHandler)
	mux.HandleFunc("PUT /api/epams/series/{id}", a.updateEpamSeriesHandler)
	mux.HandleFunc("DELETE /api/epams/series/{id}", a.deleteEpamSeriesHandler)
	mux.HandleFunc("POST /api/epams/authors", a.createEpamAuthorHandler)
	mux.HandleFunc("PUT /api/epams/authors/{id}", a.updateEpamAuthorHandler)
	mux.HandleFunc("DELETE /api/epams/authors/{id}", a.deleteEpamAuthorHandler)
	mux.HandleFunc("GET /api/epams/footers", a.listFootersHandler)
	mux.HandleFunc("POST /api/epams/footers", a.createFooterHandler)
	mux.HandleFunc("PUT /api/epams/footers/{id}", a.updateFooterHandler)
	mux.HandleFunc("DELETE /api/epams/footers/{id}", a.deleteFooterHandler)
	mux.HandleFunc("GET /api/epams", a.listEpamsHandler)
	mux.HandleFunc("POST /api/epams", a.createEpamHandler)
	mux.HandleFunc("POST /api/epams/{id}/copy", a.copyEpamHandler)
	mux.HandleFunc("GET /api/epams/{id}", a.getEpamHandler)
	mux.HandleFunc("PUT /api/epams/{id}", a.updateEpamHandler)
	mux.HandleFunc("PATCH /api/epams/{id}/publication", a.setEpamPublicationHandler)
	mux.HandleFunc("DELETE /api/epams/{id}", a.deleteEpamHandler)
	mux.HandleFunc("POST /api/documents/pamphlet/pdf", a.pamphletPDFHandler)
	mux.HandleFunc("POST /api/documents/pamphlet/merge-pdf", a.pamphletMergePDFHandler)
	mux.HandleFunc("POST /api/documents/pamphlet/preview", a.pamphletPreviewHandler)

	mux.HandleFunc("POST /api/homescool/students", a.registerHomescoolStudentHandler)
	mux.HandleFunc("GET /api/homescool/students", a.listHomescoolStudentsHandler)
	mux.HandleFunc("GET /api/homescool/students/{studentSlug}", a.getHomescoolStudentHandler)
	mux.HandleFunc("GET /api/homescool/students/{studentSlug}/folders/{folder}", a.listTeacherStudentFolderHandler)
	mux.HandleFunc("POST /api/homescool/task-templates", a.createTaskTemplateHandler)
	mux.HandleFunc("GET /api/homescool/task-templates", a.listTaskTemplatesHandler)
	mux.HandleFunc("GET /api/homescool/task-templates/{templateId}", a.getTaskTemplateHandler)
	mux.HandleFunc("PUT /api/homescool/task-templates/{templateId}", a.updateTaskTemplateHandler)
	mux.HandleFunc("POST /api/homescool/catalogs", a.createCatalogEntryHandler)
	mux.HandleFunc("GET /api/homescool/catalogs", a.listCatalogEntriesHandler)
	mux.HandleFunc("POST /api/homescool/students/{studentSlug}/tasks", a.assignTasksHandler)
	mux.HandleFunc("GET /api/homescool/students/{studentSlug}/tasks", a.listTeacherStudentTasksHandler)
	mux.HandleFunc("POST /api/homescool/students/{studentSlug}/tasks/{taskId}/grade", a.gradeTaskHandler)
	mux.HandleFunc("POST /api/homescool/students/{studentSlug}/tasks/{taskId}/archive", a.archiveTaskHandler)
	mux.HandleFunc("GET /api/homescool/learning", a.listHomescoolLearningHandler)
	mux.HandleFunc("GET /api/homescool/learning/{teacherSlug}/folders/{folder}", a.listLearningFolderHandler)
	mux.HandleFunc("GET /api/homescool/learning/{teacherSlug}/tasks", a.listLearningTasksHandler)
	mux.HandleFunc("GET /api/homescool/learning/{teacherSlug}/tasks/{taskId}", a.getLearningTaskHandler)
	mux.HandleFunc("POST /api/homescool/learning/{teacherSlug}/tasks/{taskId}/submit", a.submitLearningTaskHandler)
	mux.HandleFunc("GET /api/homescool/materials", a.listHomescoolMaterialsHandler)
	mux.HandleFunc("GET /api/homescool/materials/{materialId}", a.getHomescoolMaterialHandler)
	mux.HandleFunc("GET /api/homescool/materials/{materialId}/html", a.getHomescoolMaterialHTMLHandler)
	mux.HandleFunc("GET /api/homescool/materials/{materialId}/document", a.getHomescoolMaterialDocumentHandler)
	mux.HandleFunc("PATCH /api/homescool/materials/{materialId}/support", a.patchHomescoolMaterialSupportHandler)
	mux.HandleFunc("GET /api/homescool/materials/{materialId}/pdf", a.getHomescoolMaterialPDFHandler)
	mux.HandleFunc("POST /api/homescool/print/pdf", a.postHomescoolPrintPDFHandler)
	mux.HandleFunc("POST /api/homescool/materials/{materialId}/print/pdf", a.postHomescoolMaterialPrintPDFHandler)
	mux.HandleFunc("POST /api/homescool/preview", a.postHomescoolPreviewHandler)
	mux.HandleFunc("POST /api/homescool/revision/ocr", a.postHomescoolRevisionOCRHandler)
	mux.HandleFunc("GET /api/homescool/progress", a.getHomescoolProgressHandler)
	mux.HandleFunc("GET /api/homescool/progress/summary", a.getHomescoolProgressSummaryHandler)
	mux.HandleFunc("POST /api/homescool/progress/photos", a.postHomescoolProgressPhotoHandler)
	mux.HandleFunc("DELETE /api/homescool/progress/photos/{photoId}", a.deleteHomescoolProgressPhotoHandler)
	mux.HandleFunc("GET /api/homescool/progress/photos/{photoId}/{variant}", a.getHomescoolProgressPhotoHandler)
	mux.HandleFunc("GET /api/eoschool/arithpack/days", a.listArithpackDaysHandler)
	mux.HandleFunc("POST /api/eoschool/arithpack/days", a.postArithpackDayHandler)
	mux.HandleFunc("GET /api/eoschool/arithpack/backup", a.getArithpackBackupHandler)
	mux.HandleFunc("GET /api/eoschool/arithpack/days/{day}/photos/{name}", a.getArithpackPhotoHandler)
	mux.HandleFunc("GET /api/homescool/web-assets/{name}", a.getHomescoolWebAssetHandler)
	mux.HandleFunc("GET /api/eoschool/curriculum/students", a.listEoschoolCurriculumStudentsHandler)
	mux.HandleFunc("POST /api/eoschool/curriculum/students", a.createEoschoolCurriculumStudentHandler)
	mux.HandleFunc("PATCH /api/eoschool/curriculum/students/{studentKey}", a.patchEoschoolCurriculumStudentHandler)
	mux.HandleFunc("DELETE /api/eoschool/curriculum/students/{studentKey}", a.deleteEoschoolCurriculumStudentHandler)
	mux.HandleFunc("GET /api/eoschool/curriculum/students/{studentKey}/photo", a.getEoschoolCurriculumStudentPhotoHandler)
	mux.HandleFunc("GET /api/eoschool/curriculum/tutors", a.listEoschoolCurriculumTutorsHandler)
	mux.HandleFunc("PUT /api/eoschool/curriculum/tutors/{userId}/students", a.putEoschoolCurriculumTutorStudentsHandler)
	mux.HandleFunc("GET /api/eoschool/curriculum/progress", a.getEoschoolCurriculumProgressHandler)
	mux.HandleFunc("PATCH /api/eoschool/curriculum/progress/sections", a.patchEoschoolCurriculumSectionHandler)
	mux.HandleFunc("PUT /api/eoschool/curriculum/semester-works", a.putEoschoolSemesterWorksHandler)
	mux.HandleFunc("PUT /api/eoschool/curriculum/outings", a.putEoschoolOutingsHandler)
	mux.HandleFunc("POST /api/eoschool/curriculum/outings/image", a.postEoschoolOutingImageHandler)
	mux.HandleFunc("DELETE /api/eoschool/curriculum/outings/image", a.deleteEoschoolOutingImageHandler)
	mux.HandleFunc("GET /api/eoschool/curriculum/outings/image", a.getEoschoolOutingImageHandler)
	mux.HandleFunc("POST /api/eoschool/curriculum/activities/photo", a.postEoschoolCurriculumActivityPhotoHandler)
	mux.HandleFunc("DELETE /api/eoschool/curriculum/activities/photo", a.deleteEoschoolCurriculumActivityPhotoHandler)
	mux.HandleFunc("GET /api/eoschool/curriculum/activities/photo", a.getEoschoolCurriculumActivityPhotoHandler)
	mux.HandleFunc("PATCH /api/eoschool/curriculum/activities/score", a.patchEoschoolCurriculumActivityScoreHandler)
	mux.HandleFunc("PUT /api/eoschool/curriculum/activities/record", a.putEoschoolCurriculumActivityRecordHandler)
	mux.HandleFunc("GET /api/eoschool/curriculum/materials", a.listEoschoolCurriculumMaterialsHandler)
	mux.HandleFunc("POST /api/eoschool/curriculum/materials", a.postEoschoolCurriculumMaterialHandler)
	mux.HandleFunc("POST /api/eoschool/curriculum/materials/url", a.postEoschoolCurriculumMaterialURLHandler)
	mux.HandleFunc("PATCH /api/eoschool/curriculum/materials/{id}", a.patchEoschoolCurriculumMaterialHandler)
	mux.HandleFunc("POST /api/eoschool/curriculum/materials/{id}/extract", a.postEoschoolCurriculumMaterialExtractHandler)
	mux.HandleFunc("DELETE /api/eoschool/curriculum/materials/{id}", a.deleteEoschoolCurriculumMaterialHandler)
	mux.HandleFunc("GET /api/eoschool/curriculum/materials/{id}/file", a.getEoschoolCurriculumMaterialFileHandler)
	mux.HandleFunc("GET /api/eoschool/curriculum/materials/{id}/thumb", a.getEoschoolCurriculumMaterialThumbHandler)
	mux.HandleFunc("GET /api/eoschool/curriculum/homework", a.getEoschoolHomeworkHandler)
	mux.HandleFunc("PUT /api/eoschool/curriculum/homework", a.putEoschoolHomeworkHandler)
	mux.HandleFunc("POST /api/eoschool/curriculum/homework/lock", a.postEoschoolHomeworkLockHandler)
	mux.HandleFunc("POST /api/eoschool/curriculum/day-preview", a.postEoschoolMPPECurriculumDayPreviewHandler)
	mux.HandleFunc("POST /api/eoschool/curriculum/class-retry", a.postEoschoolClassRetryPDFHandler)
	mux.HandleFunc("POST /api/eoschool/curriculum/week-preview", a.postEoschoolMPPECurriculumWeekPreviewHandler)
	mux.HandleFunc("POST /api/eoschool/curriculum/program-preview", a.postEoschoolMPPECurriculumProgramPreviewHandler)
	mux.HandleFunc("POST /api/eoschool/curriculum/portfolio-preview", a.postEoschoolMPPECurriculumPortfolioPreviewHandler)

	a.registerEvoiceRoutes(mux)
	a.registerEoprojectRoutes(mux)
	a.registerEmusicRoutes(mux)
	a.registerVoiceRoutes(mux)
	a.registerEeyesRoutes(mux)

	return a.withObservability(mux)
}
