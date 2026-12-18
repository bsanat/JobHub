import { lazy, Suspense, useEffect } from "react";
import { Navigate, Route, Routes, useLocation } from "react-router-dom";
import { JobHubLoader } from "./components/ui/JobHubLoader";
import { OnboardingGate } from "./app/OnboardingGate";

const HomePage = lazy(() => import("./pages/HomePage").then((module) => ({ default: module.HomePage })));
const StudentsPage = lazy(() => import("./pages/StudentsPage").then((module) => ({ default: module.StudentsPage })));
const JobsPage = lazy(() => import("./pages/JobsPage").then((module) => ({ default: module.JobsPage })));
const JobDetailPage = lazy(() => import("./pages/JobDetailPage").then((module) => ({ default: module.JobDetailPage })));
const LoginPage = lazy(() => import("./pages/LoginPage").then((module) => ({ default: module.LoginPage })));
const RegisterPage = lazy(() => import("./pages/RegisterPage").then((module) => ({ default: module.RegisterPage })));
const AuthCallbackPage = lazy(() => import("./pages/AuthCallbackPage").then((module) => ({ default: module.AuthCallbackPage })));
const OnboardingPage = lazy(() => import("./pages/OnboardingPage").then((module) => ({ default: module.OnboardingPage })));
const AccountPage = lazy(() => import("./pages/AccountPage").then((module) => ({ default: module.AccountPage })));
const EmployerPage = lazy(() => import("./pages/EmployerPage").then((module) => ({ default: module.EmployerPage })));
const EmployerVacanciesPage = lazy(() => import("./pages/EmployerVacanciesPage").then((module) => ({ default: module.EmployerVacanciesPage })));
const EmployerVacancyFormPage = lazy(() => import("./pages/EmployerVacancyFormPage").then((module) => ({ default: module.EmployerVacancyFormPage })));
const AdminPage = lazy(() => import("./pages/AdminPage").then((module) => ({ default: module.AdminPage })));
const ProtectedRoute = lazy(() => import("./pages/ProtectedRoute").then((module) => ({ default: module.ProtectedRoute })));
const ProfilePage = lazy(() => import("./pages/ProfilePage").then((module) => ({ default: module.ProfilePage })));
const SavedPage = lazy(() => import("./pages/SavedPage").then((module) => ({ default: module.SavedPage })));
const ApplicationsPage = lazy(() => import("./pages/ApplicationsPage").then((module) => ({ default: module.ApplicationsPage })));
const EmployerApplicantsPage = lazy(() => import("./pages/EmployerApplicantsPage").then((module) => ({ default: module.EmployerApplicantsPage })));
const ResumePage = lazy(() => import("./pages/ResumePage").then((module) => ({ default: module.ResumePage })));
const AssistantPage = lazy(() => import("./pages/AssistantPage").then((module) => ({ default: module.AssistantPage })));
const AlertLinkPage = lazy(() => import("./pages/AlertLinkPage").then((module) => ({ default: module.AlertLinkPage })));
const NotFoundPage = lazy(() => import("./pages/NotFoundPage").then((module) => ({ default: module.NotFoundPage })));
const CompaniesPage = lazy(() => import("./pages/CompaniesPage").then((module) => ({ default: module.CompaniesPage })));
const CompanyProfilePage = lazy(() => import("./pages/CompanyProfilePage").then((module) => ({ default: module.CompanyProfilePage })));
const EmployerCompanyPage = lazy(() => import("./pages/EmployerCompanyPage").then((module) => ({ default: module.EmployerCompanyPage })));
const LegalPage = lazy(() => import("./pages/LegalPage").then((module) => ({ default: module.LegalPage })));

const ComponentShowcasePage = lazy(() =>
  import("./pages/ComponentShowcasePage").then((module) => ({
    default: module.ComponentShowcasePage,
  })),
);

export default function App() {
  return (
    <>
      <ScrollToTop />
      <Suspense fallback={<div className="route-loading"><JobHubLoader /></div>}>
        <OnboardingGate><Routes>
          <Route path="/" element={<HomePage />} />
          <Route path="/jobs" element={<JobsPage />} />
          <Route path="/students" element={<StudentsPage />} />
          <Route path="/jobs/:jobId" element={<JobDetailPage />} />
          <Route path="/vakansii/:city" element={<JobsPage />} />
          <Route path="/vakansii/:city/:category" element={<JobsPage />} />
          <Route path="/alerts/confirm" element={<AlertLinkPage action="confirm" />} />
          <Route path="/alerts/unsubscribe" element={<AlertLinkPage action="unsubscribe" />} />
          <Route path="/companies" element={<CompaniesPage />} />
          <Route path="/companies/:companyId" element={<CompanyProfilePage />} />
          <Route path="/privacy" element={<LegalPage document="privacy" />} />
          <Route path="/terms" element={<LegalPage document="terms" />} />
          <Route path="/cookies" element={<LegalPage document="cookies" />} />
          <Route path="/login" element={<LoginPage />} />
          <Route path="/register" element={<RegisterPage />} />
          <Route path="/auth/callback" element={<AuthCallbackPage />} />
          <Route path="/onboarding" element={<ProtectedRoute><OnboardingPage /></ProtectedRoute>} />
          <Route path="/account" element={<ProtectedRoute><AccountPage /></ProtectedRoute>} />
          <Route path="/workspace" element={<ProtectedRoute role="job_seeker"><Navigate to="/profile" replace /></ProtectedRoute>} />
          <Route path="/profile" element={<ProtectedRoute role="job_seeker"><ProfilePage /></ProtectedRoute>} />
          <Route path="/saved" element={<ProtectedRoute role="job_seeker"><SavedPage /></ProtectedRoute>} />
          <Route path="/saved-companies" element={<ProtectedRoute role="job_seeker"><Navigate to="/saved?tab=companies" replace /></ProtectedRoute>} />
          <Route path="/applications" element={<ProtectedRoute role="job_seeker"><ApplicationsPage /></ProtectedRoute>} />
          <Route path="/resume" element={<ProtectedRoute role="job_seeker"><ResumePage /></ProtectedRoute>} />
          <Route path="/assistant" element={<ProtectedRoute role="job_seeker"><AssistantPage /></ProtectedRoute>} />
          <Route path="/preferences" element={<ProtectedRoute role="job_seeker"><Navigate to="/resume#preferences" replace /></ProtectedRoute>} />
          <Route path="/employer" element={<ProtectedRoute role="employer"><EmployerPage /></ProtectedRoute>} />
          <Route path="/employer/vacancies" element={<ProtectedRoute role="employer"><EmployerVacanciesPage /></ProtectedRoute>} />
          <Route path="/employer/vacancies/new" element={<ProtectedRoute role="employer"><EmployerVacancyFormPage /></ProtectedRoute>} />
          <Route path="/employer/vacancies/:jobId/edit" element={<ProtectedRoute role="employer"><EmployerVacancyFormPage /></ProtectedRoute>} />
          <Route path="/employer/vacancies/:jobId/applicants" element={<ProtectedRoute role="employer"><EmployerApplicantsPage /></ProtectedRoute>} />
          <Route path="/employer/applications" element={<ProtectedRoute role="employer"><EmployerApplicantsPage /></ProtectedRoute>} />
          <Route path="/employer/company" element={<ProtectedRoute role="employer"><EmployerCompanyPage /></ProtectedRoute>} />
          <Route path="/admin" element={<ProtectedRoute role="admin"><AdminPage /></ProtectedRoute>} />
          <Route path="/dev/ui" element={<ComponentShowcasePage />} />
          <Route path="/dev/components" element={<Navigate to="/dev/ui" replace />} />
          <Route path="*" element={<NotFoundPage />} />
        </Routes></OnboardingGate>
      </Suspense>
    </>
  );
}

function ScrollToTop() {
  const { pathname } = useLocation();
  useEffect(() => {
    window.scrollTo({ top: 0, left: 0 });
  }, [pathname]);
  return null;
}
