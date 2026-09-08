import { BrowserRouter, Navigate, Route, Routes } from 'react-router-dom'
import { QueryClient, QueryClientProvider } from '@tanstack/react-query'

import { ApiError } from '@/lib/api'
import { ThemeProvider } from '@/lib/theme'
import { AuthProvider } from '@/auth/AuthContext'
import { ClubHome, RedirectIfAuthed, RequireActive, RequireAdmin, RequireAuth } from '@/auth/guards'
import { ToastProvider } from '@/components/ui/toast'
import { AppShell } from '@/components/layout/AppShell'

import LoginPage from '@/pages/Login'
import SignupPage from '@/pages/Signup'
import AccountStatusPage from '@/pages/AccountStatus'
import DashboardPage from '@/pages/Dashboard'
import StudentsPage from '@/pages/Students'
import StudentDetailPage from '@/pages/StudentDetail'
import LeaderboardPage from '@/pages/Leaderboard'
import QRCodesPage from '@/pages/QRCodes'
import QROrderPage from '@/pages/QROrder'
import VideosPage from '@/pages/Videos'
import VideoNewPage from '@/pages/VideoNew'
import VideoEditPage from '@/pages/VideoEdit'
import VideoAnalyticsPage from '@/pages/VideoAnalytics'
import TrainersPage from '@/pages/Trainers'
import TrainingRequestsPage from '@/pages/TrainingRequests'
import TrainingRequestNewPage from '@/pages/TrainingRequestNew'
import TrainingRequestDetailPage from '@/pages/TrainingRequestDetail'
import MailboxPage from '@/pages/Mailbox'
import ClubSettingsPage from '@/pages/ClubSettings'
import ProfilePage from '@/pages/Profile'
import AdminClubsPage from '@/pages/admin/AdminClubs'
import AdminRequestsPage from '@/pages/admin/AdminRequests'
import AdminVideosPage from '@/pages/admin/AdminVideos'
import AdminOrdersPage from '@/pages/admin/AdminOrders'
import AdminOverviewPage from '@/pages/admin/AdminOverview'
import NotFoundPage from '@/pages/NotFound'

const queryClient = new QueryClient({
  defaultOptions: {
    queries: {
      staleTime: 30_000,
      refetchOnWindowFocus: false,
      // 401/403/404 will not become successes on a retry; only retry once
      // for genuinely transient failures.
      retry: (failureCount, error) => {
        if (error instanceof ApiError && error.status >= 400 && error.status < 500) return false
        return failureCount < 1
      },
    },
  },
})

export default function App() {
  return (
    <QueryClientProvider client={queryClient}>
      <ThemeProvider>
        <ToastProvider>
          <BrowserRouter>
            <AuthProvider>
              <Routes>
                {/* Signed-out */}
                <Route element={<RedirectIfAuthed />}>
                  <Route path="/login" element={<LoginPage />} />
                  <Route path="/signup" element={<SignupPage />} />
                </Route>

                {/* Signed in, any account status */}
                <Route element={<RequireAuth />}>
                  <Route path="/account-status" element={<AccountStatusPage />} />

                  {/* Active accounts only — mirrors the API's RequireActive */}
                  <Route element={<RequireActive />}>
                    <Route element={<AppShell />}>
                      <Route
                        index
                        element={
                          <ClubHome>
                            <DashboardPage />
                          </ClubHome>
                        }
                      />
                      <Route path="/students" element={<StudentsPage />} />
                      <Route path="/students/:id" element={<StudentDetailPage />} />
                      <Route path="/leaderboard" element={<LeaderboardPage />} />
                      <Route path="/qr-codes" element={<QRCodesPage />} />
                      <Route path="/qr-codes/order" element={<QROrderPage />} />
                      <Route path="/videos" element={<VideosPage />} />
                      <Route path="/videos/new" element={<VideoNewPage />} />
                      <Route path="/videos/:id/edit" element={<VideoEditPage />} />
                      <Route path="/videos/:id/analytics" element={<VideoAnalyticsPage />} />
                      <Route path="/trainers" element={<TrainersPage />} />
                      <Route path="/training-requests" element={<TrainingRequestsPage />} />
                      <Route path="/training-requests/new" element={<TrainingRequestNewPage />} />
                      <Route path="/training-requests/:id" element={<TrainingRequestDetailPage />} />
                      <Route path="/mailbox" element={<MailboxPage />} />
                      <Route path="/club" element={<ClubSettingsPage />} />
                      <Route path="/profile" element={<ProfilePage />} />

                      <Route element={<RequireAdmin />}>
                        <Route path="/admin/clubs" element={<AdminClubsPage />} />
                        <Route path="/admin/requests" element={<AdminRequestsPage />} />
                        <Route path="/admin/videos" element={<AdminVideosPage />} />
                        <Route path="/admin/orders" element={<AdminOrdersPage />} />
                        <Route path="/admin/overview" element={<AdminOverviewPage />} />
                      </Route>

                      <Route path="*" element={<NotFoundPage />} />
                    </Route>
                  </Route>
                </Route>

                <Route path="*" element={<Navigate to="/login" replace />} />
              </Routes>
            </AuthProvider>
          </BrowserRouter>
        </ToastProvider>
      </ThemeProvider>
    </QueryClientProvider>
  )
}
