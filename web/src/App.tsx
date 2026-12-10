import { lazy, Suspense } from 'react'
import { Navigate, Route, Routes } from 'react-router'
import { BootScreen } from './components/BootScreen'
import { SessionWatcher } from './components/SessionWatcher'
import { SiteLocale } from './components/SiteLocale'
import { SiteTitle } from './components/SiteTitle'
import { HomePage } from './pages/HomePage'
import { NotFoundPage } from './pages/NotFoundPage'
import { SitePageRoute } from './pages/SitePageRoute'

// Everything past the site, sign-in and registration loads when first opened, so a visitor
// of the site does not download the cabinet and the admin panel.
const CabinetHome = lazy(() => import('./pages/cabinet/CabinetHome').then((m) => ({ default: m.CabinetHome })))
const CabinetLayout = lazy(() => import('./pages/cabinet/CabinetLayout').then((m) => ({ default: m.CabinetLayout })))
const FeedPage = lazy(() => import('./pages/cabinet/FeedPage').then((m) => ({ default: m.FeedPage })))
const FeedPostPage = lazy(() => import('./pages/cabinet/FeedPostPage').then((m) => ({ default: m.FeedPostPage })))
const MyPenaltiesPage = lazy(() => import('./pages/cabinet/MyPenaltiesPage').then((m) => ({ default: m.MyPenaltiesPage })))
const AdminLayout = lazy(() => import('./pages/admin/AdminLayout').then((m) => ({ default: m.AdminLayout })))
const ApplicationsPage = lazy(() => import('./pages/admin/ApplicationsPage').then((m) => ({ default: m.ApplicationsPage })))
const AuditPage = lazy(() => import('./pages/admin/AuditPage').then((m) => ({ default: m.AuditPage })))
const ChatsPage = lazy(() => import('./pages/admin/ChatsPage').then((m) => ({ default: m.ChatsPage })))
const HousePage = lazy(() => import('./pages/admin/HousePage').then((m) => ({ default: m.HousePage })))
const PremisePage = lazy(() => import('./pages/admin/stock/PremisePage').then((m) => ({ default: m.PremisePage })))
const ExportPage = lazy(() => import('./pages/admin/property/ExportPage').then((m) => ({ default: m.ExportPage })))
const OwnerPage = lazy(() => import('./pages/admin/property/OwnerPage').then((m) => ({ default: m.OwnerPage })))
const OwnersPage = lazy(() => import('./pages/admin/property/OwnersPage').then((m) => ({ default: m.OwnersPage })))
const QueuePage = lazy(() => import('./pages/admin/property/QueuePage').then((m) => ({ default: m.QueuePage })))
const PremisesListPage = lazy(() => import('./pages/admin/stock/PremisesListPage').then((m) => ({ default: m.PremisesListPage })))
const AreasPage = lazy(() => import('./pages/admin/stock/AreasPage').then((m) => ({ default: m.AreasPage })))
const ImportPage = lazy(() => import('./pages/admin/stock/ImportPage').then((m) => ({ default: m.ImportPage })))
const StockPage = lazy(() => import('./pages/admin/stock/StockPage').then((m) => ({ default: m.StockPage })))
const StockReportsPage = lazy(() => import('./pages/admin/stock/StockReportsPage').then((m) => ({ default: m.StockReportsPage })))
const PropertyReportPage = lazy(() => import('./pages/admin/property/PropertyReportPage').then((m) => ({ default: m.PropertyReportPage })))
const HousesPage = lazy(() => import('./pages/admin/HousesPage').then((m) => ({ default: m.HousesPage })))
const LabelsPage = lazy(() => import('./pages/admin/LabelsPage').then((m) => ({ default: m.LabelsPage })))
const FeedAdminPage = lazy(() => import('./pages/admin/FeedAdminPage').then((m) => ({ default: m.FeedAdminPage })))
const PenaltiesPage = lazy(() => import('./pages/admin/PenaltiesPage').then((m) => ({ default: m.PenaltiesPage })))
const PenaltyIssuePage = lazy(() => import('./pages/admin/PenaltyIssuePage').then((m) => ({ default: m.PenaltyIssuePage })))
const PenaltyPage = lazy(() => import('./pages/admin/PenaltyPage').then((m) => ({ default: m.PenaltyPage })))
const PenaltyPersonPage = lazy(() => import('./pages/admin/PenaltyPersonPage').then((m) => ({ default: m.PenaltyPersonPage })))
const SimplePageEditor = lazy(() => import('./pages/admin/SimplePageEditor').then((m) => ({ default: m.SimplePageEditor })))
const SimplePagePage = lazy(() => import('./pages/admin/SimplePagePage').then((m) => ({ default: m.SimplePagePage })))
const SimplePagesPage = lazy(() => import('./pages/admin/SimplePagesPage').then((m) => ({ default: m.SimplePagesPage })))
const SimplePagesSettings = lazy(() => import('./pages/admin/SimplePagesSettings').then((m) => ({ default: m.SimplePagesSettings })))
const FeedPostEditor = lazy(() => import('./pages/admin/FeedPostEditor').then((m) => ({ default: m.FeedPostEditor })))
const ModulesPage = lazy(() => import('./pages/admin/ModulesPage').then((m) => ({ default: m.ModulesPage })))
const InstalledModulePage = lazy(() => import('./pages/admin/InstalledModulePage').then((m) => ({ default: m.InstalledModulePage })))
const ServiceAccountsPage = lazy(() => import('./pages/admin/ServiceAccountsPage').then((m) => ({ default: m.ServiceAccountsPage })))
const NotificationsPage = lazy(() => import('./pages/admin/NotificationsPage').then((m) => ({ default: m.NotificationsPage })))
const BackupsPage = lazy(() => import('./pages/admin/BackupsPage').then((m) => ({ default: m.BackupsPage })))
const PrivacyPage = lazy(() => import('./pages/admin/PrivacyPage').then((m) => ({ default: m.PrivacyPage })))
const ProposalPage = lazy(() => import('./pages/admin/ProposalPage').then((m) => ({ default: m.ProposalPage })))
const ProposalsPage = lazy(() => import('./pages/admin/ProposalsPage').then((m) => ({ default: m.ProposalsPage })))
const MyPrivacyPage = lazy(() => import('./pages/cabinet/MyPrivacyPage').then((m) => ({ default: m.MyPrivacyPage })))
const MyTokensPage = lazy(() => import('./pages/cabinet/MyTokensPage').then((m) => ({ default: m.MyTokensPage })))
const MyVehiclesPage = lazy(() => import('./pages/cabinet/MyVehiclesPage').then((m) => ({ default: m.MyVehiclesPage })))
const VehiclesAdminPage = lazy(() => import('./pages/admin/VehiclesAdminPage').then((m) => ({ default: m.VehiclesAdminPage })))
const OverviewPage = lazy(() => import('./pages/admin/OverviewPage').then((m) => ({ default: m.OverviewPage })))
const SiteSection = lazy(() => import('./pages/admin/SiteSection').then((m) => ({ default: m.SiteSection })))
const LanguagesPage = lazy(() => import('./pages/admin/LanguagesPage').then((m) => ({ default: m.LanguagesPage })))
const DataPage = lazy(() => import('./pages/admin/DataPage').then((m) => ({ default: m.DataPage })))
const DataItemPage = lazy(() => import('./pages/admin/DataItemPage').then((m) => ({ default: m.DataItemPage })))
const PagePreviewPage = lazy(() => import('./pages/admin/PagePreviewPage').then((m) => ({ default: m.PagePreviewPage })))
const StatusesPage = lazy(() => import('./pages/admin/StatusesPage').then((m) => ({ default: m.StatusesPage })))
const UserCardPage = lazy(() => import('./pages/admin/UserCardPage').then((m) => ({ default: m.UserCardPage })))
const UsersPage = lazy(() => import('./pages/admin/UsersPage').then((m) => ({ default: m.UsersPage })))
const ResidentListPage = lazy(() => import('./pages/admin/ResidentListPage').then((m) => ({ default: m.ResidentListPage })))
const PollPage = lazy(() => import('./pages/admin/PollPage').then((m) => ({ default: m.PollPage })))
const PollsAdminPage = lazy(() => import('./pages/admin/PollsAdminPage').then((m) => ({ default: m.PollsAdminPage })))
const QuestionnairePage = lazy(() => import('./pages/admin/QuestionnairePage').then((m) => ({ default: m.QuestionnairePage })))
const QuestionnairesAdminPage = lazy(() => import('./pages/admin/QuestionnairesAdminPage').then((m) => ({ default: m.QuestionnairesAdminPage })))
const CabinetPollPage = lazy(() => import('./pages/cabinet/PollPage').then((m) => ({ default: m.PollPage })))
const CabinetPollsPage = lazy(() => import('./pages/cabinet/PollsPage').then((m) => ({ default: m.PollsPage })))
const CabinetQuestionnairePage = lazy(() => import('./pages/cabinet/questionnaires/QuestionnairePage').then((m) => ({ default: m.QuestionnairePage })))
const CabinetQuestionnairesPage = lazy(() => import('./pages/cabinet/questionnaires/QuestionnairesPage').then((m) => ({ default: m.QuestionnairesPage })))
const ProjectsPage = lazy(() => import('./pages/cabinet/projects/ProjectsPage').then((m) => ({ default: m.ProjectsPage })))
const ProjectPage = lazy(() => import('./pages/cabinet/projects/ProjectPage').then((m) => ({ default: m.ProjectPage })))
const ProjectManagePage = lazy(() => import('./pages/cabinet/projects/ProjectManagePage').then((m) => ({ default: m.ProjectManagePage })))
const ProjectsAdminPage = lazy(() => import('./pages/admin/projects/ProjectsAdminPage').then((m) => ({ default: m.ProjectsAdminPage })))
const ProjectAdminPage = lazy(() => import('./pages/admin/projects/ProjectAdminPage').then((m) => ({ default: m.ProjectAdminPage })))
const ProjectsSettings = lazy(() => import('./pages/admin/projects/ProjectsSettings').then((m) => ({ default: m.ProjectsSettings })))
const ProjectsSiteRoute = lazy(() => import('./pages/projects/PublicProjects').then((m) => ({ default: m.ProjectsSiteRoute })))
const PublicProjectPage = lazy(() => import('./pages/projects/PublicProjects').then((m) => ({ default: m.PublicProjectPage })))

const LoginLinkPage = lazy(() => import('./pages/LoginLinkPage').then((m) => ({ default: m.LoginLinkPage })))
const LoginPage = lazy(() => import('./pages/LoginPage').then((m) => ({ default: m.LoginPage })))
const OAuthAuthorizePage = lazy(() => import('./pages/OAuthAuthorizePage').then((m) => ({ default: m.OAuthAuthorizePage })))
const RegisterPage = lazy(() => import('./pages/RegisterPage').then((m) => ({ default: m.RegisterPage })))
const SimplePageRoute = lazy(() => import('./pages/SimplePageRoute').then((m) => ({ default: m.SimplePageRoute })))

export default function App() {
  return (
    <>
      <SiteLocale />
      <SiteTitle />
      <SessionWatcher />
      <Suspense fallback={<BootScreen />}>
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
          <Route path="vehicles" element={<MyVehiclesPage />} />
          <Route path="*" element={<NotFoundPage />} />
        </Route>
        <Route path="/admin" element={<AdminLayout />}>
          <Route index element={<OverviewPage />} />
          <Route path="applications" element={<ApplicationsPage />} />
          <Route path="users" element={<UsersPage />} />
          <Route path="applications/auto-approve" element={<ResidentListPage />} />
          <Route path="resident-list" element={<Navigate to="/admin/applications/auto-approve" replace />} />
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
          <Route path="modules/vehicles" element={<VehiclesAdminPage />} />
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
      </Suspense>
    </>
  )
}
