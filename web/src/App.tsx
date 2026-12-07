import { Navigate, Route, Routes } from 'react-router'
import { SessionWatcher } from './components/SessionWatcher'
import { SiteLocale } from './components/SiteLocale'
import { HomePage } from './pages/HomePage'
import { LoginLinkPage } from './pages/LoginLinkPage'
import { LoginPage } from './pages/LoginPage'
import { NotFoundPage } from './pages/NotFoundPage'
import { OAuthAuthorizePage } from './pages/OAuthAuthorizePage'
import { RegisterPage } from './pages/RegisterPage'
import { SimplePageRoute } from './pages/SimplePageRoute'
import { SitePageRoute } from './pages/SitePageRoute'
import { CabinetHome } from './pages/cabinet/CabinetHome'
import { CabinetLayout } from './pages/cabinet/CabinetLayout'
import { FeedPage } from './pages/cabinet/FeedPage'
import { FeedPostPage } from './pages/cabinet/FeedPostPage'
import { MyPenaltiesPage } from './pages/cabinet/MyPenaltiesPage'
import { AdminLayout } from './pages/admin/AdminLayout'
import { ApplicationsPage } from './pages/admin/ApplicationsPage'
import { AuditPage } from './pages/admin/AuditPage'
import { ChatsPage } from './pages/admin/ChatsPage'
import { HousePage } from './pages/admin/HousePage'
import { PremisePage } from './pages/admin/stock/PremisePage'
import { ExportPage } from './pages/admin/property/ExportPage'
import { OwnerPage } from './pages/admin/property/OwnerPage'
import { OwnersPage } from './pages/admin/property/OwnersPage'
import { QueuePage } from './pages/admin/property/QueuePage'
import { PremisesListPage } from './pages/admin/stock/PremisesListPage'
import { AreasPage } from './pages/admin/stock/AreasPage'
import { ImportPage } from './pages/admin/stock/ImportPage'
import { StockPage } from './pages/admin/stock/StockPage'
import { StockReportsPage } from './pages/admin/stock/StockReportsPage'
import { PropertyReportPage } from './pages/admin/property/PropertyReportPage'
import { HousesPage } from './pages/admin/HousesPage'
import { LabelsPage } from './pages/admin/LabelsPage'
import { FeedAdminPage } from './pages/admin/FeedAdminPage'
import { PenaltiesPage } from './pages/admin/PenaltiesPage'
import { PenaltyIssuePage } from './pages/admin/PenaltyIssuePage'
import { PenaltyPage } from './pages/admin/PenaltyPage'
import { PenaltyPersonPage } from './pages/admin/PenaltyPersonPage'
import { SimplePageEditor } from './pages/admin/SimplePageEditor'
import { SimplePagePage } from './pages/admin/SimplePagePage'
import { SimplePagesPage } from './pages/admin/SimplePagesPage'
import { SimplePagesSettings } from './pages/admin/SimplePagesSettings'
import { FeedPostEditor } from './pages/admin/FeedPostEditor'
import { ModulesPage } from './pages/admin/ModulesPage'
import { InstalledModulePage } from './pages/admin/InstalledModulePage'
import { ServiceAccountsPage } from './pages/admin/ServiceAccountsPage'
import { NotificationsPage } from './pages/admin/NotificationsPage'
import { BackupsPage } from './pages/admin/BackupsPage'
import { PrivacyPage } from './pages/admin/PrivacyPage'
import { ProposalPage } from './pages/admin/ProposalPage'
import { ProposalsPage } from './pages/admin/ProposalsPage'
import { MyPrivacyPage } from './pages/cabinet/MyPrivacyPage'
import { MyTokensPage } from './pages/cabinet/MyTokensPage'
import { OverviewPage } from './pages/admin/OverviewPage'
import { SiteSection } from './pages/admin/SiteSection'
import { LanguagesPage } from './pages/admin/LanguagesPage'
import { DataPage } from './pages/admin/DataPage'
import { DataItemPage } from './pages/admin/DataItemPage'
import { PagePreviewPage } from './pages/admin/PagePreviewPage'
import { StatusesPage } from './pages/admin/StatusesPage'
import { UserCardPage } from './pages/admin/UserCardPage'
import { UsersPage } from './pages/admin/UsersPage'
import { PollPage } from './pages/admin/PollPage'
import { PollsAdminPage } from './pages/admin/PollsAdminPage'
import { QuestionnairePage } from './pages/admin/QuestionnairePage'
import { QuestionnairesAdminPage } from './pages/admin/QuestionnairesAdminPage'
import { PollPage as CabinetPollPage } from './pages/cabinet/PollPage'
import { PollsPage as CabinetPollsPage } from './pages/cabinet/PollsPage'
import { QuestionnairePage as CabinetQuestionnairePage } from './pages/cabinet/questionnaires/QuestionnairePage'
import { QuestionnairesPage as CabinetQuestionnairesPage } from './pages/cabinet/questionnaires/QuestionnairesPage'
import { ProjectsPage } from './pages/cabinet/projects/ProjectsPage'
import { ProjectPage } from './pages/cabinet/projects/ProjectPage'
import { ProjectManagePage } from './pages/cabinet/projects/ProjectManagePage'
import { ProjectsAdminPage } from './pages/admin/projects/ProjectsAdminPage'
import { ProjectAdminPage } from './pages/admin/projects/ProjectAdminPage'
import { ProjectsSettings } from './pages/admin/projects/ProjectsSettings'
import { ProjectsSiteRoute, PublicProjectPage } from './pages/projects/PublicProjects'

export default function App() {
  return (
    <>
      <SiteLocale />
      <SessionWatcher />
      <Routes>
        <Route path="/" element={<HomePage />} />
        <Route path="/register" element={<RegisterPage />} />
        <Route path="/login" element={<LoginPage />} />
        <Route path="/login/link" element={<LoginLinkPage />} />
        <Route path="/oauth/authorize" element={<OAuthAuthorizePage />} />
        <Route path="/my" element={<CabinetLayout />}>
          <Route index element={<CabinetHome />} />
          <Route path="feed" element={<FeedPage />} />
          <Route path="penalties" element={<MyPenaltiesPage />} />
          <Route path="feed/:id" element={<FeedPostPage />} />
          <Route path="polls" element={<CabinetPollsPage />} />
          <Route path="polls/:id" element={<CabinetPollPage />} />
          <Route path="questionnaires" element={<CabinetQuestionnairesPage />} />
          <Route path="questionnaires/:id" element={<CabinetQuestionnairePage />} />
          <Route path="projects" element={<ProjectsPage />} />
          <Route path="projects/:id" element={<ProjectPage />} />
          <Route path="projects/:id/manage" element={<ProjectManagePage />} />
          <Route path="privacy" element={<MyPrivacyPage />} />
          <Route path="tokens" element={<MyTokensPage />} />
          <Route path="*" element={<NotFoundPage />} />
        </Route>
        <Route path="/admin" element={<AdminLayout />}>
          <Route index element={<OverviewPage />} />
          <Route path="applications" element={<ApplicationsPage />} />
          <Route path="users" element={<UsersPage />} />
          <Route path="users/:id" element={<UserCardPage />} />
          <Route path="houses" element={<HousesPage />} />
          <Route path="houses/:id" element={<HousePage />} />
          <Route path="stock" element={<StockPage />} />
          <Route path="stock/list" element={<PremisesListPage />} />
          <Route path="stock/areas" element={<AreasPage />} />
          <Route path="stock/import" element={<ImportPage />} />
          <Route path="stock/reports" element={<StockReportsPage />} />
          <Route path="stock/:house" element={<StockPage />} />
          <Route path="premises/:id" element={<PremisePage />} />
          <Route path="property" element={<QueuePage />} />
          <Route path="property/owners" element={<OwnersPage />} />
          <Route path="property/owners/:id" element={<OwnerPage />} />
          <Route path="property/report" element={<PropertyReportPage />} />
          <Route path="property/export" element={<ExportPage />} />
          <Route path="chats" element={<ChatsPage />} />
          <Route path="chats/labels" element={<LabelsPage />} />
          <Route path="statuses" element={<StatusesPage />} />
          <Route path="site" element={<SiteSection />} />
          <Route path="languages" element={<LanguagesPage />} />
          <Route path="data" element={<DataPage />} />
          <Route path="data/:key" element={<DataItemPage />} />
          <Route path="proposals" element={<ProposalsPage />} />
          <Route path="proposals/:id" element={<ProposalPage />} />
          <Route path="pages" element={<Navigate to="/admin/site?tab=pages" replace />} />
          <Route path="pages/:id" element={<PagePreviewPage />} />
          <Route path="modules" element={<ModulesPage />} />
          <Route path="modules/installed/:code" element={<InstalledModulePage />} />
          <Route path="service-accounts" element={<ServiceAccountsPage />} />
          <Route path="modules/service-accounts" element={<Navigate to="/admin/service-accounts" replace />} />
          <Route path="modules/feed" element={<FeedAdminPage />} />
          <Route path="modules/pages" element={<SimplePagesPage />} />
          <Route path="modules/pages/settings" element={<SimplePagesSettings />} />
          <Route path="modules/pages/:id" element={<SimplePagePage />} />
          <Route path="modules/pages/:id/versions/:vid" element={<SimplePageEditor />} />
          <Route path="modules/feed/posts/new" element={<FeedPostEditor />} />
          <Route path="modules/feed/posts/:id" element={<FeedPostEditor />} />
          <Route path="modules/penalties" element={<PenaltiesPage />} />
          <Route path="modules/polls" element={<PollsAdminPage />} />
          <Route path="modules/polls/new" element={<PollPage />} />
          <Route path="modules/polls/:id" element={<PollPage />} />
          <Route path="modules/questionnaires" element={<QuestionnairesAdminPage />} />
          <Route path="modules/questionnaires/new" element={<QuestionnairePage />} />
          <Route path="modules/questionnaires/:id" element={<QuestionnairePage />} />
          <Route path="modules/projects" element={<ProjectsAdminPage />} />
          <Route path="modules/projects/settings" element={<ProjectsSettings />} />
          <Route path="modules/projects/:id" element={<ProjectAdminPage />} />
          <Route path="modules/penalties/new" element={<PenaltyIssuePage />} />
          <Route path="modules/penalties/:id" element={<PenaltyPage />} />
          <Route path="modules/penalties/people/:messenger/:externalId" element={<PenaltyPersonPage />} />
          <Route path="notifications" element={<NotificationsPage />} />
          <Route path="backups" element={<BackupsPage />} />
          <Route path="privacy" element={<PrivacyPage />} />
          <Route path="audit" element={<AuditPage />} />
          <Route path="*" element={<NotFoundPage />} />
        </Route>
        {/* A published page at its own address; after every named route. */}
        <Route path="/p/:slug" element={<SimplePageRoute />} />
        <Route path="/projects" element={<ProjectsSiteRoute />} />
        <Route path="/projects/:id" element={<PublicProjectPage />} />
        <Route path="/:page" element={<SitePageRoute />} />
        <Route path="*" element={<NotFoundPage />} />
      </Routes>
    </>
  )
}
