import { ModuleMapPage } from './pages/admin/ModuleMapPage'
import { ModuleTracePage } from './pages/admin/ModuleTracePage'
import { lazy, Suspense } from 'react'
import { Navigate, Route, Routes } from 'react-router'
import { AppErrorBoundary } from './components/AppErrorBoundary'
import { BootScreen } from './components/BootScreen'
import { NewRelease } from './components/NewRelease'
import { ServiceOutage } from './components/ServiceOutage'
import { SessionWatcher } from './components/SessionWatcher'
import { SiteLocale } from './components/SiteLocale'
import { SiteTitle } from './components/SiteTitle'
import { HomePage } from './pages/HomePage'
import { NotFoundPage } from './pages/NotFoundPage'
import { SitePageRoute } from './pages/SitePageRoute'
import { CarQrPage } from './pages/CarQrPage'
import { useLaunchWatch } from './cabinet/startPage'
import { loadFresh } from './lib/staleBuild'

// Everything past the site, sign-in and registration loads when first opened, so a visitor
// of the site does not download the cabinet and the admin panel.
const CabinetHome = lazy(() => loadFresh(() => import('./pages/cabinet/CabinetHome')).then((m) => ({ default: m.CabinetHome })))
const CabinetLayout = lazy(() => loadFresh(() => import('./pages/cabinet/CabinetLayout')).then((m) => ({ default: m.CabinetLayout })))
const FeedPage = lazy(() => loadFresh(() => import('./pages/cabinet/FeedPage')).then((m) => ({ default: m.FeedPage })))
const FeedPostPage = lazy(() => loadFresh(() => import('./pages/cabinet/FeedPostPage')).then((m) => ({ default: m.FeedPostPage })))
const MyPenaltiesPage = lazy(() => loadFresh(() => import('./pages/cabinet/MyPenaltiesPage')).then((m) => ({ default: m.MyPenaltiesPage })))
const ModulePageScreen = lazy(() => loadFresh(() => import('./components/modulePage/ModulePageScreen')).then((m) => ({ default: m.ModulePageScreen })))
const MiniAppFormPage = lazy(() => loadFresh(() => import('./pages/MiniAppFormPage')).then((m) => ({ default: m.MiniAppFormPage })))
const MiniAppPagePage = lazy(() => loadFresh(() => import('./pages/MiniAppPagePage')).then((m) => ({ default: m.MiniAppPagePage })))
const AdminLayout = lazy(() => loadFresh(() => import('./pages/admin/AdminLayout')).then((m) => ({ default: m.AdminLayout })))
const ApplicationsPage = lazy(() => loadFresh(() => import('./pages/admin/ApplicationsPage')).then((m) => ({ default: m.ApplicationsPage })))
const AuditPage = lazy(() => loadFresh(() => import('./pages/admin/AuditPage')).then((m) => ({ default: m.AuditPage })))
const ChatsPage = lazy(() => loadFresh(() => import('./pages/admin/ChatsPage')).then((m) => ({ default: m.ChatsPage })))
const HousePage = lazy(() => loadFresh(() => import('./pages/admin/HousePage')).then((m) => ({ default: m.HousePage })))
const PremisePage = lazy(() => loadFresh(() => import('./pages/admin/stock/PremisePage')).then((m) => ({ default: m.PremisePage })))
const ExportPage = lazy(() => loadFresh(() => import('./pages/admin/property/ExportPage')).then((m) => ({ default: m.ExportPage })))
const FieldsPage = lazy(() => loadFresh(() => import('./pages/admin/property/FieldsPage')).then((m) => ({ default: m.FieldsPage })))
const OwnerPage = lazy(() => loadFresh(() => import('./pages/admin/property/OwnerPage')).then((m) => ({ default: m.OwnerPage })))
const OwnersPage = lazy(() => loadFresh(() => import('./pages/admin/property/OwnersPage')).then((m) => ({ default: m.OwnersPage })))
const QueuePage = lazy(() => loadFresh(() => import('./pages/admin/property/QueuePage')).then((m) => ({ default: m.QueuePage })))
const PremisesListPage = lazy(() => loadFresh(() => import('./pages/admin/stock/PremisesListPage')).then((m) => ({ default: m.PremisesListPage })))
const AreasPage = lazy(() => loadFresh(() => import('./pages/admin/stock/AreasPage')).then((m) => ({ default: m.AreasPage })))
const ImportPage = lazy(() => loadFresh(() => import('./pages/admin/stock/ImportPage')).then((m) => ({ default: m.ImportPage })))
const StockPage = lazy(() => loadFresh(() => import('./pages/admin/stock/StockPage')).then((m) => ({ default: m.StockPage })))
const StockReportsPage = lazy(() => loadFresh(() => import('./pages/admin/stock/StockReportsPage')).then((m) => ({ default: m.StockReportsPage })))
const PropertyReportPage = lazy(() => loadFresh(() => import('./pages/admin/property/PropertyReportPage')).then((m) => ({ default: m.PropertyReportPage })))
const HousesPage = lazy(() => loadFresh(() => import('./pages/admin/HousesPage')).then((m) => ({ default: m.HousesPage })))
const LabelsPage = lazy(() => loadFresh(() => import('./pages/admin/LabelsPage')).then((m) => ({ default: m.LabelsPage })))
const FeedAdminPage = lazy(() => loadFresh(() => import('./pages/admin/FeedAdminPage')).then((m) => ({ default: m.FeedAdminPage })))
const PenaltiesPage = lazy(() => loadFresh(() => import('./pages/admin/PenaltiesPage')).then((m) => ({ default: m.PenaltiesPage })))
const PenaltyIssuePage = lazy(() => loadFresh(() => import('./pages/admin/PenaltyIssuePage')).then((m) => ({ default: m.PenaltyIssuePage })))
const PenaltyPage = lazy(() => loadFresh(() => import('./pages/admin/PenaltyPage')).then((m) => ({ default: m.PenaltyPage })))
const PenaltyPersonPage = lazy(() => loadFresh(() => import('./pages/admin/PenaltyPersonPage')).then((m) => ({ default: m.PenaltyPersonPage })))
const SimplePageEditor = lazy(() => loadFresh(() => import('./pages/admin/SimplePageEditor')).then((m) => ({ default: m.SimplePageEditor })))
const SimplePagePage = lazy(() => loadFresh(() => import('./pages/admin/SimplePagePage')).then((m) => ({ default: m.SimplePagePage })))
const SimplePagesPage = lazy(() => loadFresh(() => import('./pages/admin/SimplePagesPage')).then((m) => ({ default: m.SimplePagesPage })))
const SimplePagesSettings = lazy(() => loadFresh(() => import('./pages/admin/SimplePagesSettings')).then((m) => ({ default: m.SimplePagesSettings })))
const FeedPostEditor = lazy(() => loadFresh(() => import('./pages/admin/FeedPostEditor')).then((m) => ({ default: m.FeedPostEditor })))
const ModulesPage = lazy(() => loadFresh(() => import('./pages/admin/ModulesPage')).then((m) => ({ default: m.ModulesPage })))
const InstalledModulePage = lazy(() => loadFresh(() => import('./pages/admin/InstalledModulePage')).then((m) => ({ default: m.InstalledModulePage })))
const ServiceAccountsPage = lazy(() => loadFresh(() => import('./pages/admin/ServiceAccountsPage')).then((m) => ({ default: m.ServiceAccountsPage })))
const NotificationsPage = lazy(() => loadFresh(() => import('./pages/admin/NotificationsPage')).then((m) => ({ default: m.NotificationsPage })))
const BackupsPage = lazy(() => loadFresh(() => import('./pages/admin/BackupsPage')).then((m) => ({ default: m.BackupsPage })))
const PrivacyPage = lazy(() => loadFresh(() => import('./pages/admin/PrivacyPage')).then((m) => ({ default: m.PrivacyPage })))
const ProposalPage = lazy(() => loadFresh(() => import('./pages/admin/ProposalPage')).then((m) => ({ default: m.ProposalPage })))
const ProposalsPage = lazy(() => loadFresh(() => import('./pages/admin/ProposalsPage')).then((m) => ({ default: m.ProposalsPage })))
const MyPrivacyPage = lazy(() => loadFresh(() => import('./pages/cabinet/MyPrivacyPage')).then((m) => ({ default: m.MyPrivacyPage })))
const ProfilePage = lazy(() => loadFresh(() => import('./pages/cabinet/ProfilePage')).then((m) => ({ default: m.ProfilePage })))
const MyTokensPage = lazy(() => loadFresh(() => import('./pages/cabinet/MyTokensPage')).then((m) => ({ default: m.MyTokensPage })))
const DoorbellPage = lazy(() => loadFresh(() => import('./pages/cabinet/DoorbellPage')).then((m) => ({ default: m.DoorbellPage })))
const MyVehiclesPage = lazy(() => loadFresh(() => import('./pages/cabinet/MyVehiclesPage')).then((m) => ({ default: m.MyVehiclesPage })))
const MyPetsPage = lazy(() => loadFresh(() => import('./pages/cabinet/MyPetsPage')).then((m) => ({ default: m.MyPetsPage })))
const MyRequestsPage = lazy(() => loadFresh(() => import('./pages/cabinet/MyRequestsPage')).then((m) => ({ default: m.MyRequestsPage })))
const MyRequestNewPage = lazy(() => loadFresh(() => import('./pages/cabinet/MyRequestsPage')).then((m) => ({ default: m.MyRequestNewPage })))
const MyRequestPage = lazy(() => loadFresh(() => import('./pages/cabinet/MyRequestsPage')).then((m) => ({ default: m.MyRequestPage })))
const RequestsAdminPage = lazy(() => loadFresh(() => import('./pages/admin/RequestsAdminPage')).then((m) => ({ default: m.RequestsAdminPage })))
const ProcessEditorPage = lazy(() => loadFresh(() => import('./pages/admin/ProcessEditorPage')).then((m) => ({ default: m.ProcessEditorPage })))
const RequestPage = lazy(() => loadFresh(() => import('./pages/admin/RequestPage')).then((m) => ({ default: m.RequestPage })))
const SignaturesAdminPage = lazy(() => loadFresh(() => import('./pages/admin/SignaturesAdminPage')).then((m) => ({ default: m.SignaturesAdminPage })))
const SignaturePage = lazy(() => loadFresh(() => import('./pages/admin/SignaturePage')).then((m) => ({ default: m.SignaturePage })))
const MeetingsAdminPage = lazy(() => loadFresh(() => import('./pages/admin/MeetingsAdminPage')).then((m) => ({ default: m.MeetingsAdminPage })))
const MeetingPage = lazy(() => loadFresh(() => import('./pages/admin/MeetingPage')).then((m) => ({ default: m.MeetingPage })))
const MyMeetingsPage = lazy(() => loadFresh(() => import('./pages/cabinet/meetings/MyMeetingsPage')).then((m) => ({ default: m.MyMeetingsPage })))
const MyMeetingPage = lazy(() => loadFresh(() => import('./pages/cabinet/meetings/MyMeetingPage')).then((m) => ({ default: m.MyMeetingPage })))
const MyVotePage = lazy(() => loadFresh(() => import('./pages/cabinet/meetings/MyVotePage')).then((m) => ({ default: m.MyVotePage })))
const MySignaturesPage = lazy(() => loadFresh(() => import('./pages/cabinet/MySignaturesPage')).then((m) => ({ default: m.MySignaturesPage })))
const MySignaturePage = lazy(() => loadFresh(() => import('./pages/cabinet/MySignaturesPage')).then((m) => ({ default: m.MySignaturePage })))
const MyGuestsPage = lazy(() => loadFresh(() => import('./pages/cabinet/MyGuestsPage')).then((m) => ({ default: m.MyGuestsPage })))
const GuestsPage = lazy(() => loadFresh(() => import('./pages/admin/GuestsPage')).then((m) => ({ default: m.GuestsPage })))
const DoorbellAdminPage = lazy(() => loadFresh(() => import('./pages/admin/DoorbellAdminPage')).then((m) => ({ default: m.DoorbellAdminPage })))
const VehiclesAdminPage = lazy(() => loadFresh(() => import('./pages/admin/VehiclesAdminPage')).then((m) => ({ default: m.VehiclesAdminPage })))
const PetsAdminPage = lazy(() => loadFresh(() => import('./pages/admin/PetsAdminPage')).then((m) => ({ default: m.PetsAdminPage })))
const OverviewPage = lazy(() => loadFresh(() => import('./pages/admin/OverviewPage')).then((m) => ({ default: m.OverviewPage })))
const SiteSection = lazy(() => loadFresh(() => import('./pages/admin/SiteSection')).then((m) => ({ default: m.SiteSection })))
const LanguagesPage = lazy(() => loadFresh(() => import('./pages/admin/LanguagesPage')).then((m) => ({ default: m.LanguagesPage })))
const DataPage = lazy(() => loadFresh(() => import('./pages/admin/DataPage')).then((m) => ({ default: m.DataPage })))
const DataItemPage = lazy(() => loadFresh(() => import('./pages/admin/DataItemPage')).then((m) => ({ default: m.DataItemPage })))
const PagePreviewPage = lazy(() => loadFresh(() => import('./pages/admin/PagePreviewPage')).then((m) => ({ default: m.PagePreviewPage })))
const StatusesPage = lazy(() => loadFresh(() => import('./pages/admin/StatusesPage')).then((m) => ({ default: m.StatusesPage })))
const UserCardPage = lazy(() => loadFresh(() => import('./pages/admin/UserCardPage')).then((m) => ({ default: m.UserCardPage })))
const UsersPage = lazy(() => loadFresh(() => import('./pages/admin/UsersPage')).then((m) => ({ default: m.UsersPage })))
const RolesPage = lazy(() => loadFresh(() => import('./pages/admin/RolesPage')).then((m) => ({ default: m.RolesPage })))
const RoleEditor = lazy(() => loadFresh(() => import('./pages/admin/RoleEditor')).then((m) => ({ default: m.RoleEditor })))
const ResidentListPage = lazy(() => loadFresh(() => import('./pages/admin/ResidentListPage')).then((m) => ({ default: m.ResidentListPage })))
const PollPage = lazy(() => loadFresh(() => import('./pages/admin/PollPage')).then((m) => ({ default: m.PollPage })))
const PollsAdminPage = lazy(() => loadFresh(() => import('./pages/admin/PollsAdminPage')).then((m) => ({ default: m.PollsAdminPage })))
const QuestionnairePage = lazy(() => loadFresh(() => import('./pages/admin/QuestionnairePage')).then((m) => ({ default: m.QuestionnairePage })))
const QuestionnairesAdminPage = lazy(() => loadFresh(() => import('./pages/admin/QuestionnairesAdminPage')).then((m) => ({ default: m.QuestionnairesAdminPage })))
const CabinetPollPage = lazy(() => loadFresh(() => import('./pages/cabinet/PollPage')).then((m) => ({ default: m.PollPage })))
const CabinetPollsPage = lazy(() => loadFresh(() => import('./pages/cabinet/PollsPage')).then((m) => ({ default: m.PollsPage })))
const CabinetQuestionnairePage = lazy(() => loadFresh(() => import('./pages/cabinet/questionnaires/QuestionnairePage')).then((m) => ({ default: m.QuestionnairePage })))
const CabinetQuestionnairesPage = lazy(() => loadFresh(() => import('./pages/cabinet/questionnaires/QuestionnairesPage')).then((m) => ({ default: m.QuestionnairesPage })))
const ProjectsPage = lazy(() => loadFresh(() => import('./pages/cabinet/projects/ProjectsPage')).then((m) => ({ default: m.ProjectsPage })))
const ProjectPage = lazy(() => loadFresh(() => import('./pages/cabinet/projects/ProjectPage')).then((m) => ({ default: m.ProjectPage })))
const ProjectManagePage = lazy(() => loadFresh(() => import('./pages/cabinet/projects/ProjectManagePage')).then((m) => ({ default: m.ProjectManagePage })))
const ProjectsAdminPage = lazy(() => loadFresh(() => import('./pages/admin/projects/ProjectsAdminPage')).then((m) => ({ default: m.ProjectsAdminPage })))
const ProjectAdminPage = lazy(() => loadFresh(() => import('./pages/admin/projects/ProjectAdminPage')).then((m) => ({ default: m.ProjectAdminPage })))
const ProjectsSettings = lazy(() => loadFresh(() => import('./pages/admin/projects/ProjectsSettings')).then((m) => ({ default: m.ProjectsSettings })))
const ProjectsSiteRoute = lazy(() => loadFresh(() => import('./pages/projects/PublicProjects')).then((m) => ({ default: m.ProjectsSiteRoute })))
const PublicProjectPage = lazy(() => loadFresh(() => import('./pages/projects/PublicProjects')).then((m) => ({ default: m.PublicProjectPage })))

const LoginLinkPage = lazy(() => loadFresh(() => import('./pages/LoginLinkPage')).then((m) => ({ default: m.LoginLinkPage })))
const DocumentsSiteRoute = lazy(() => loadFresh(() => import('./pages/documents/PublicDocuments')).then((m) => ({ default: m.DocumentsSiteRoute })))
const DocumentLinkPage = lazy(() => loadFresh(() => import('./pages/documents/PublicDocuments')).then((m) => ({ default: m.DocumentLinkPage })))
const MyDocumentsPage = lazy(() => loadFresh(() => import('./pages/cabinet/MyDocumentsPage')).then((m) => ({ default: m.MyDocumentsPage })))
const DocumentsAdminPage = lazy(() => loadFresh(() => import('./pages/admin/documents/DocumentsAdminPage')).then((m) => ({ default: m.DocumentsAdminPage })))
const LoginPage = lazy(() => loadFresh(() => import('./pages/LoginPage')).then((m) => ({ default: m.LoginPage })))
const OAuthAuthorizePage = lazy(() => loadFresh(() => import('./pages/OAuthAuthorizePage')).then((m) => ({ default: m.OAuthAuthorizePage })))
const RegisterPage = lazy(() => loadFresh(() => import('./pages/RegisterPage')).then((m) => ({ default: m.RegisterPage })))
const SimplePageRoute = lazy(() => loadFresh(() => import('./pages/SimplePageRoute')).then((m) => ({ default: m.SimplePageRoute })))

export default function App() {
  useLaunchWatch()
  return (
    <>
      <SiteLocale />
      <SiteTitle />
      <SessionWatcher />
      <ServiceOutage />
      <NewRelease />
      <AppErrorBoundary>
      <Suspense fallback={<BootScreen />}>
      <Routes>
        <Route path="/" element={<HomePage />} />
        <Route path="/register" element={<RegisterPage />} />
        <Route path="/tg/form/:key" element={<MiniAppFormPage />} />
        <Route path="/tg/page/:key" element={<MiniAppPagePage />} />
        <Route path="/c/:code" element={<CarQrPage />} />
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
          <Route path="profile" element={<ProfilePage />} />
          <Route path="privacy" element={<MyPrivacyPage />} />
          <Route path="tokens" element={<MyTokensPage />} />
          <Route path="vehicles" element={<MyVehiclesPage />} />
          <Route path="pets" element={<MyPetsPage />} />
          <Route path="doorbell" element={<DoorbellPage />} />
          <Route path="guests" element={<MyGuestsPage />} />
          <Route path="requests" element={<MyRequestsPage />} />
          <Route path="requests/new" element={<MyRequestNewPage />} />
          <Route path="requests/:id" element={<MyRequestPage />} />
          <Route path="signatures" element={<MySignaturesPage />} />
          <Route path="signatures/:id" element={<MySignaturePage />} />
          <Route path="meetings" element={<MyMeetingsPage />} />
          <Route path="meetings/:id" element={<MyMeetingPage />} />
          <Route path="meetings/:id/votes/:vote" element={<MyVotePage />} />
          <Route path="documents" element={<MyDocumentsPage />} />
          <Route path="m/:module/:page" element={<ModulePageScreen surface="cabinet" />} />
          <Route path="*" element={<NotFoundPage />} />
        </Route>
        <Route path="/admin" element={<AdminLayout />}>
          <Route index element={<OverviewPage />} />
          <Route path="applications" element={<ApplicationsPage />} />
          <Route path="users" element={<UsersPage />} />
          <Route path="applications/auto-approve" element={<ResidentListPage />} />
          <Route path="resident-list" element={<Navigate to="/admin/applications/auto-approve" replace />} />
          <Route path="users/:id" element={<UserCardPage />} />
          <Route path="guests" element={<GuestsPage />} />
          <Route path="roles" element={<RolesPage />} />
          <Route path="roles/new" element={<RoleEditor />} />
          <Route path="roles/:id" element={<RoleEditor />} />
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
          <Route path="property/fields" element={<Navigate to="/admin/modules/property/settings" replace />} />
          <Route path="modules/property/settings" element={<FieldsPage />} />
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
          <Route path="modules/map" element={<ModuleMapPage />} />
          <Route path="modules/trace" element={<ModuleTracePage />} />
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
          <Route path="modules/pets" element={<PetsAdminPage />} />
          <Route path="modules/doorbell" element={<DoorbellAdminPage />} />
          <Route path="requests" element={<RequestsAdminPage />} />
          <Route path="requests/:id" element={<RequestPage />} />
          <Route path="requests/processes/:key" element={<ProcessEditorPage />} />
          <Route path="signatures" element={<SignaturesAdminPage />} />
          <Route path="signatures/:id" element={<SignaturePage />} />
          <Route path="meetings" element={<MeetingsAdminPage />} />
          <Route path="meetings/:id" element={<MeetingPage />} />
          <Route path="modules/projects/settings" element={<ProjectsSettings />} />
          <Route path="modules/projects/:id" element={<ProjectAdminPage />} />
          <Route path="modules/penalties/new" element={<PenaltyIssuePage />} />
          <Route path="modules/penalties/:id" element={<PenaltyPage />} />
          <Route path="modules/penalties/people/:messenger/:externalId" element={<PenaltyPersonPage />} />
          <Route path="m/:module/:page" element={<ModulePageScreen surface="admin" />} />
          <Route path="notifications" element={<NotificationsPage />} />
          <Route path="backups" element={<BackupsPage />} />
          <Route path="documents" element={<DocumentsAdminPage />} />
          <Route path="privacy" element={<PrivacyPage />} />
          <Route path="audit" element={<AuditPage />} />
          <Route path="*" element={<NotFoundPage />} />
        </Route>
        {/* A published page at its own address; after every named route. */}
        <Route path="/p/:slug" element={<SimplePageRoute />} />
        <Route path="/projects" element={<ProjectsSiteRoute />} />
        <Route path="/projects/:id" element={<PublicProjectPage />} />
        <Route path="/documents" element={<DocumentsSiteRoute />} />
        <Route path="/documents/:code" element={<DocumentLinkPage />} />
        <Route path="/:page" element={<SitePageRoute />} />
        <Route path="*" element={<NotFoundPage />} />
      </Routes>
      </Suspense>
      </AppErrorBoundary>
    </>
  )
}
