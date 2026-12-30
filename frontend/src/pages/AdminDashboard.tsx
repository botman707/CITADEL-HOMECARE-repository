import { useCallback, useEffect, useMemo, useRef, useState, type FormEvent } from 'react'
import { QRCodeSVG } from 'qrcode.react'
import { Icon } from '../components/Icon'
import { useTheme } from '../app/theme'

type AppointmentStatus =
  | 'Pending'
  | 'Under Review'
  | 'Assigned'
  | 'Accepted'
  | 'Confirmed'
  | 'Rescheduled'
  | 'Completed'
  | 'Cancelled'
  | 'Declined'

type AppointmentRequest = {
  id: number
  firstName: string
  lastName: string
  phoneCountryIso2: string
  phoneCountryCode: string
  phoneNumber: string
  phoneE164: string
  email: string
  whoNeedsCare: string
  primaryService: string
  preferredDate?: string
  preferredTime?: string
  additionalNotes: string
  status: AppointmentStatus
  assignedToUserId?: number
  assignedToName?: string
  createdAt: string
  updatedAt: string
}

type CallRequest = {
  id: number
  firstName: string
  lastName: string
  phone: string
  email: string
  careType: string
  message: string
  status: 'new' | 'contacted' | 'closed'
  createdAt: string
}

type Overview = {
  requests: CallRequest[]
  appointmentRequests: AppointmentRequest[]
  appointmentRequestTotal: number
  appointmentCounts: Record<AppointmentStatus, number>
  activeStaffCount: number
  requestPage: number
  requestPageSize: number
  requestTotal: number
  requestCounts: Record<'new' | 'contacted' | 'closed', number>
  activity: AdminActivity[]
}

type AdminActivity = {
  id: number
  action: string
  actorUserId?: number
  details?: string
  createdAt: string
}

type AdminReport = {
  from: string
  to: string
  generatedAt: string
  totalRequests: number
  requestCounts: Record<CallRequest['status'], number>
  totalAppointments: number
  appointmentCounts: Record<'Confirmed' | 'Rescheduled' | 'Completed', number>
  appointmentRequests: AppointmentRequest[]
  totalPageViews: number
  topPages: { pagePath: string; views: number }[]
  requests: CallRequest[]
  activity: AdminActivity[]
}

type PortalUser = {
  id: number
  email: string
  role: 'admin' | 'staff'
  active: boolean
  firstName: string
  lastName: string
  jobTitle: string
  department: string
  availability: 'active' | 'on_leave'
  setupComplete: boolean
  createdAt: string
}

type AuthUser = Pick<PortalUser, 'id' | 'email' | 'role' | 'firstName' | 'lastName' | 'jobTitle' | 'department'>
type PortalLoginView = 'sign-in' | 'reset-password'

type LoginChallenge = {
  step: 'mfa' | 'enroll'
  challengeToken: string
  secret?: string
  otpauthUrl?: string
}

type AuthSession = {
  user: AuthUser
  csrfToken: string
  recoveryCodes?: string[]
}

type PortalSection =
  | 'overview'
  | 'pending'
  | 'bookings'
  | 'reports'
  | 'staff'

type NavItem = { id: PortalSection; label: string }

const localAdminMode = import.meta.env.VITE_ADMIN_AUTH_MODE !== 'totp'
const allStatuses: AppointmentStatus[] = [
  'Pending', 'Under Review', 'Assigned', 'Accepted', 'Confirmed',
  'Rescheduled', 'Completed', 'Cancelled', 'Declined',
]
const bookingsPerPage = 20
const auditEventsPerPage = 20
const reportBookingsPerPage = 20
const appointmentStatusColors: Record<AppointmentStatus, string> = {
  Pending: 'var(--chart-pending)',
  'Under Review': 'var(--chart-review)',
  Assigned: 'var(--chart-assigned)',
  Accepted: 'var(--chart-accepted)',
  Confirmed: 'var(--chart-confirmed)',
  Rescheduled: 'var(--chart-rescheduled)',
  Completed: 'var(--chart-completed)',
  Cancelled: 'var(--chart-cancelled)',
  Declined: 'var(--chart-declined)',
}

const adminNavigation: NavItem[] = [
  { id: 'overview', label: 'Dashboard' },
  { id: 'bookings', label: 'Booking Management' },
  { id: 'staff', label: 'Staff Management' },
  { id: 'reports', label: 'Reports' },
]

const staffNavigation: NavItem[] = [
  { id: 'overview', label: 'Overview' },
  { id: 'pending', label: 'Pending Requests' },
]

async function fetchOverview(token: string, csrfToken: string, monitoring = false): Promise<Overview> {
  const headers = new Headers()
  if (token) headers.set('Authorization', `Bearer ${token}`)
  if (csrfToken) headers.set('X-CSRF-Token', csrfToken)
  const response = await fetch(`/api/admin/overview?${monitoring ? 'monitoring=1' : ''}`, {
    headers,
    credentials: 'same-origin',
    cache: 'no-store',
  })
  if (!response.ok) {
    throw new Error(response.status === 401
      ? token ? 'That local admin token was not accepted.' : 'Your session has expired. Sign in again.'
      : 'Could not load the workspace. Check that the services are running.')
  }
  return response.json() as Promise<Overview>
}

async function fetchAdminActivity(token: string, csrfToken: string, from: string, to: string): Promise<AdminActivity[]> {
  const headers = new Headers()
  if (token) headers.set('Authorization', `Bearer ${token}`)
  if (csrfToken) headers.set('X-CSRF-Token', csrfToken)
  const query = new URLSearchParams({ from, to })
  const response = await fetch(`/api/admin/activity?${query}`, {
    headers,
    credentials: 'same-origin',
    cache: 'no-store',
  })
  if (!response.ok) throw new Error('Could not load audit trail activity. Check the date range and try again.')
  const result = await response.json() as { activity: AdminActivity[] }
  return result.activity
}

function localDateInput(date: Date): string {
  const year = date.getFullYear()
  const month = String(date.getMonth() + 1).padStart(2, '0')
  const day = String(date.getDate()).padStart(2, '0')
  return `${year}-${month}-${day}`
}

function csvCell(value: string | number): string {
  const text = String(value)
  const safeText = /^[\t\r ]*[=+\-@]/.test(text) ? `'${text}` : text
  return `"${safeText.replaceAll('"', '""')}"`
}

function inviteLink(token: string): string {
  return `${window.location.origin}/portal#invite=${encodeURIComponent(token)}`
}

function statusClass(status: string): string {
  return `portal-status portal-status-${status.toLowerCase().replaceAll(' ', '-')}`
}

function activityDescription(activity: AdminActivity): string {
  if (activity.action === 'admin_page_view') {
    const page = activity.details?.replace(/^page=/, '') ?? ''
    const labels: Record<string, string> = {
      overview: 'Dashboard',
      bookings: 'Booking Management',
      staff: 'Staff Management',
      reports: 'Reports',
    }
    return `Visited ${labels[page] ?? 'an admin page'}`
  }
  return activity.action.replaceAll('_', ' ')
}

export default function AdminDashboard({ allowLocalAdminToken = false }: { allowLocalAdminToken?: boolean }) {
  const [token, setToken] = useState('')
  const [tokenInput, setTokenInput] = useState('')
  const [emailInput, setEmailInput] = useState('')
  const [passwordInput, setPasswordInput] = useState('')
  const [mfaCode, setMfaCode] = useState('')
  const [authChallenge, setAuthChallenge] = useState<LoginChallenge | null>(null)
  const [authUser, setAuthUser] = useState<AuthUser | null>(null)
  const [csrfToken, setCsrfToken] = useState('')
  const [recoveryCodes, setRecoveryCodes] = useState<string[]>([])
  const [overview, setOverview] = useState<Overview | null>(null)
  const [managedUsers, setManagedUsers] = useState<PortalUser[]>([])
  const [section, setSection] = useState<PortalSection>('overview')
  const [bookingPage, setBookingPage] = useState(1)
  const [error, setError] = useState('')
  const [notificationMessage, setNotificationMessage] = useState('')
  const [loading, setLoading] = useState(false)
  const [lastUpdated, setLastUpdated] = useState<Date | null>(null)
  const notificationAudioRef = useRef<AudioContext | null>(null)
  const lastTrackedAdminSection = useRef<PortalSection | null>(null)
  const [inviteToken, setInviteToken] = useState(() => {
    const hash = new URLSearchParams(window.location.hash.slice(1))
    return hash.get('invite') ?? ''
  })
  const [invitePassword, setInvitePassword] = useState('')
  const [invitePasswordAgain, setInvitePasswordAgain] = useState('')
  const [inviteMessage, setInviteMessage] = useState('')
  const [localAccountMode, setLocalAccountMode] = useState(!allowLocalAdminToken)
  const [loginView, setLoginView] = useState<PortalLoginView>('sign-in')
  const [invitationLinkValue, setInvitationLinkValue] = useState('')
  const [copiedInvitation, setCopiedInvitation] = useState(false)
  const [newStaff, setNewStaff] = useState({
    firstName: '',
    lastName: '',
    email: '',
    jobTitle: '',
    department: '',
    role: 'staff' as PortalUser['role'],
  })
  const [report, setReport] = useState<AdminReport | null>(null)
  const [reportFrom, setReportFrom] = useState('')
  const [reportTo, setReportTo] = useState('')
  const [reportBookingPage, setReportBookingPage] = useState(1)
  const [auditFrom, setAuditFrom] = useState(() => {
    const date = new Date()
    date.setDate(date.getDate() - 29)
    return localDateInput(date)
  })
  const [auditTo, setAuditTo] = useState(() => localDateInput(new Date()))
  const [auditActivity, setAuditActivity] = useState<AdminActivity[] | null>(null)
  const [auditLoading, setAuditLoading] = useState(false)
  const [auditPage, setAuditPage] = useState(1)
  const reportFromDate = report?.from ?? ''
  const reportToDate = report?.to ?? ''

  const isAdmin = Boolean(token) || authUser?.role === 'admin'
  const hasWorkspace = overview !== null
  const navigation = isAdmin ? adminNavigation : staffNavigation
  const appointments = useMemo(() => overview?.appointmentRequests ?? [], [overview?.appointmentRequests])
  const staffMembers = managedUsers.filter((user) => user.role === 'staff')
  const auditEvents = auditActivity ?? overview?.activity ?? []
  const auditPageCount = Math.max(1, Math.ceil(auditEvents.length / auditEventsPerPage))
  const visibleAuditEvents = auditEvents.slice((auditPage - 1) * auditEventsPerPage, auditPage * auditEventsPerPage)
  const auditFirstEvent = auditEvents.length === 0 ? 0 : (auditPage - 1) * auditEventsPerPage + 1
  const auditLastEvent = Math.min(auditPage * auditEventsPerPage, auditEvents.length)
  const reportBookings = report?.appointmentRequests ?? []
  const reportBookingPageCount = Math.max(1, Math.ceil(reportBookings.length / reportBookingsPerPage))
  const visibleReportBookings = reportBookings.slice(
    (reportBookingPage - 1) * reportBookingsPerPage,
    reportBookingPage * reportBookingsPerPage,
  )
  const reportBookingFirst = reportBookings.length === 0 ? 0 : (reportBookingPage - 1) * reportBookingsPerPage + 1
  const reportBookingLast = Math.min(reportBookingPage * reportBookingsPerPage, reportBookings.length)

  const loadManagedUsers = useCallback(async (bearerToken: string, csrf: string) => {
    const headers = new Headers()
    if (bearerToken) headers.set('Authorization', `Bearer ${bearerToken}`)
    if (csrf) headers.set('X-CSRF-Token', csrf)
    const response = await fetch('/api/auth/users', {
      headers,
      credentials: 'same-origin',
      cache: 'no-store',
    })
    if (!response.ok) throw new Error('Could not load staff accounts.')
    const result = await response.json() as { users: PortalUser[] }
    setManagedUsers(result.users)
  }, [])

  const loadWorkspace = useCallback(async (bearerToken: string, csrf: string) => {
    const data = await fetchOverview(bearerToken, csrf, true)
    setOverview(data)
    setLastUpdated(new Date())
    return data
  }, [])

  const loadAdminReport = useCallback(async (
    from: string,
    to: string,
    bearerToken: string,
    csrf: string,
    monitoring = true,
  ) => {
    const headers = new Headers()
    if (bearerToken) headers.set('Authorization', `Bearer ${bearerToken}`)
    if (csrf) headers.set('X-CSRF-Token', csrf)
    const query = new URLSearchParams({ from, to })
    if (monitoring) query.set('monitoring', '1')
    const response = await fetch(`/api/admin/report?${query}`, {
      headers,
      credentials: 'same-origin',
      cache: 'no-store',
    })
    if (!response.ok) throw new Error('Could not load the report. Check the date range and try again.')
    return response.json() as Promise<AdminReport>
  }, [])

  const unlockNotificationSound = async () => {
    if (typeof window.AudioContext === 'undefined') {
      console.warn('Pending assignment notification sound is unavailable in this browser.')
      return false
    }
    try {
      const audioContext = notificationAudioRef.current ?? new window.AudioContext()
      notificationAudioRef.current = audioContext
      if (audioContext.state !== 'running') await audioContext.resume()
      return audioContext.state === 'running'
    } catch (audioError) {
      console.warn('Pending assignment notification sound could not be enabled.', audioError)
      return false
    }
  }

  const playAssignmentChime = (audioReady: boolean) => {
    const audioContext = notificationAudioRef.current
    if (!audioReady || !audioContext || audioContext.state !== 'running') {
      console.warn('Pending assignment notification sound was blocked by the browser.')
      return false
    }
    try {
      const startTime = audioContext.currentTime
      const oscillator = audioContext.createOscillator()
      const gain = audioContext.createGain()
      oscillator.type = 'sine'
      oscillator.frequency.setValueAtTime(660, startTime)
      oscillator.frequency.setValueAtTime(880, startTime + 0.13)
      gain.gain.setValueAtTime(0.0001, startTime)
      gain.gain.exponentialRampToValueAtTime(0.07, startTime + 0.02)
      gain.gain.exponentialRampToValueAtTime(0.0001, startTime + 0.36)
      oscillator.connect(gain)
      gain.connect(audioContext.destination)
      oscillator.start(startTime)
      oscillator.stop(startTime + 0.37)
      return true
    } catch (audioError) {
      console.warn('Pending assignment notification sound could not be played.', audioError)
      return false
    }
  }

  const notifyPendingAssignments = (data: Overview, audioReady: boolean) => {
    const pendingAssignments = data.appointmentCounts.Assigned
    if (pendingAssignments === 0) return
    if (!playAssignmentChime(audioReady)) {
      setNotificationMessage(`${pendingAssignments} assignment${pendingAssignments === 1 ? ' is' : 's are'} awaiting acceptance. Allow sound for this site to hear notifications.`)
    }
  }

  useEffect(() => () => {
    const audioContext = notificationAudioRef.current
    if (audioContext && audioContext.state !== 'closed') {
      void audioContext.close().catch((audioError: unknown) => {
        console.warn('Pending assignment audio context could not be closed.', audioError)
      })
    }
  }, [])

  const openWorkspace = async (event: FormEvent<HTMLFormElement>) => {
    event.preventDefault()
    setLoading(true)
    setError('')
    setNotificationMessage('')
    try {
      if (localAdminMode && !localAccountMode) {
        const soundReady = await unlockNotificationSound()
        setToken(tokenInput)
        const data = await loadWorkspace(tokenInput, '')
        if (data) {
          notifyPendingAssignments(data, soundReady)
          await loadManagedUsers(tokenInput, '')
        }
        setTokenInput('')
        setSection('overview')
        return
      }
      const response = await fetch('/api/auth/login', {
        method: 'POST',
        headers: { 'Content-Type': 'application/json' },
        credentials: 'same-origin',
        body: JSON.stringify({ email: emailInput.trim(), password: passwordInput }),
      })
      if (!response.ok) throw new Error(response.status === 429
        ? 'Too many sign-in attempts. Wait a few minutes and try again.'
        : 'Sign-in failed. Check your email and password.')
      setAuthChallenge(await response.json() as LoginChallenge)
      setPasswordInput('')
      setMfaCode('')
    } catch (requestError) {
      setError(requestError instanceof Error ? requestError.message : 'Could not open the workspace.')
      setToken('')
      setOverview(null)
    } finally {
      setLoading(false)
    }
  }

  const verifyMfa = async (event: FormEvent<HTMLFormElement>) => {
    event.preventDefault()
    if (!authChallenge) return
    const soundReady = await unlockNotificationSound()
    setLoading(true)
    setError('')
    setNotificationMessage('')
    try {
      const response = await fetch('/api/auth/verify', {
        method: 'POST',
        headers: { 'Content-Type': 'application/json' },
        credentials: 'same-origin',
        body: JSON.stringify({ challengeToken: authChallenge.challengeToken, code: mfaCode.trim() }),
      })
      if (!response.ok) throw new Error(response.status === 429
        ? 'Too many verification attempts. Start sign-in again in a few minutes.'
        : 'The code was not accepted. Check your authenticator app or recovery code.')
      const session = await response.json() as AuthSession
      setAuthUser(session.user)
      setCsrfToken(session.csrfToken)
      setRecoveryCodes(session.recoveryCodes ?? [])
      setAuthChallenge(null)
      setMfaCode('')
      const data = await loadWorkspace('', session.csrfToken)
      notifyPendingAssignments(data, soundReady)
      if (session.user.role === 'admin') await loadManagedUsers('', session.csrfToken)
      setSection(session.user.role === 'admin' ? 'overview' : 'overview')
    } catch (requestError) {
      setError(requestError instanceof Error ? requestError.message : 'Could not verify your authenticator code.')
    } finally {
      setLoading(false)
    }
  }

  useEffect(() => {
    if (localAdminMode && !localAccountMode || inviteToken) return
    let cancelled = false
    void fetch('/api/auth/session', { credentials: 'same-origin', cache: 'no-store' })
      .then(async (response) => {
        if (response.status === 401) return null
        if (!response.ok) throw new Error('Could not restore your session.')
        return response.json() as Promise<AuthSession>
      })
      .then(async (session) => {
        if (!session || cancelled) return
        setAuthUser(session.user)
        setCsrfToken(session.csrfToken)
        await loadWorkspace('', session.csrfToken)
        if (session.user.role === 'admin') await loadManagedUsers('', session.csrfToken)
      })
      .catch((requestError: unknown) => {
        if (!cancelled) setError(requestError instanceof Error ? requestError.message : 'Could not restore your session.')
      })
    return () => { cancelled = true }
  }, [inviteToken, localAccountMode, loadManagedUsers, loadWorkspace])

  useEffect(() => {
    if (!isAdmin || !hasWorkspace) {
      lastTrackedAdminSection.current = null
      return
    }
    if (lastTrackedAdminSection.current === section) return
    lastTrackedAdminSection.current = section
    const headers = new Headers({ 'Content-Type': 'application/json' })
    if (token) headers.set('Authorization', `Bearer ${token}`)
    if (csrfToken) headers.set('X-CSRF-Token', csrfToken)
    void fetch('/api/admin/page-view', {
      method: 'POST',
      headers,
      credentials: 'same-origin',
      body: JSON.stringify({ page: section }),
    })
      .then((response) => {
        if (!response.ok) throw new Error('Could not record this admin page visit.')
      })
      .catch((requestError: unknown) => {
        if (lastTrackedAdminSection.current === section) lastTrackedAdminSection.current = null
        setError(requestError instanceof Error ? requestError.message : 'Could not record this admin page visit.')
      })
  }, [csrfToken, hasWorkspace, isAdmin, section, token])

  useEffect(() => {
    if (!isAdmin || !hasWorkspace || auditActivity !== null) return
    let cancelled = false
    void fetchAdminActivity(token, csrfToken, auditFrom, auditTo)
      .then((activities) => {
        if (!cancelled) setAuditActivity(activities)
      })
      .catch((requestError: unknown) => {
        if (!cancelled) setError(requestError instanceof Error ? requestError.message : 'Could not load audit trail activity.')
      })
    return () => { cancelled = true }
  }, [auditActivity, auditFrom, auditTo, csrfToken, hasWorkspace, isAdmin, token])

  useEffect(() => {
    if (!hasWorkspace || (!localAdminMode && !authUser)) return
    let refreshing = false
    const interval = window.setInterval(() => {
      if (refreshing) return
      refreshing = true
      void (async () => {
        try {
          await loadWorkspace(token, csrfToken)
          if (isAdmin) {
            const refreshes: Promise<void>[] = [loadManagedUsers(token, csrfToken)]
            if (reportFromDate && reportToDate) {
              refreshes.push(loadAdminReport(reportFromDate, reportToDate, token, csrfToken).then(setReport))
            }
            await Promise.all(refreshes)
          }
        } catch (requestError: unknown) {
          const message = requestError instanceof Error ? requestError.message : 'Could not refresh the workspace.'
          setError(message)
          if (message.includes('session has expired')) {
            setOverview(null)
            setAuthUser(null)
            setCsrfToken('')
          }
        } finally {
          refreshing = false
        }
      })()
    }, 30_000)
    return () => window.clearInterval(interval)
  }, [hasWorkspace, token, csrfToken, authUser, isAdmin, loadWorkspace, loadManagedUsers, loadAdminReport, reportFromDate, reportToDate])

  const refresh = async () => {
    setLoading(true)
    setError('')
    try {
      await loadWorkspace(token, csrfToken)
      if (isAdmin) {
        await loadManagedUsers(token, csrfToken)
        if (report) setReport(await loadAdminReport(report.from, report.to, token, csrfToken))
      }
    } catch (requestError) {
      setError(requestError instanceof Error ? requestError.message : 'Could not refresh the workspace.')
    } finally {
      setLoading(false)
    }
  }

  const filterAuditTrail = async (event: FormEvent<HTMLFormElement>) => {
    event.preventDefault()
    setAuditLoading(true)
    setError('')
    try {
      const activities = await fetchAdminActivity(token, csrfToken, auditFrom, auditTo)
      setAuditActivity(activities)
      setAuditPage(1)
    } catch (requestError) {
      setError(requestError instanceof Error ? requestError.message : 'Could not load audit trail activity.')
    } finally {
      setAuditLoading(false)
    }
  }

  const downloadAuditTrail = async () => {
    setAuditLoading(true)
    setError('')
    try {
      const activities = await fetchAdminActivity(token, csrfToken, auditFrom, auditTo)
      setAuditActivity(activities)
      setAuditPage(1)
      const rows = [
        ['ID', 'Activity', 'User', 'Details', 'Date and time'],
        ...activities.map((activity) => [
          String(activity.id),
          activityDescription(activity),
          activity.actorUserId ? `Account user ${activity.actorUserId}` : 'Local administrator',
          activity.action === 'admin_page_view' ? '' : activity.details ?? '',
          new Date(activity.createdAt).toLocaleString(),
        ]),
      ]
      const csv = `\uFEFF${rows.map((row) => row.map(csvCell).join(',')).join('\r\n')}`
      const url = URL.createObjectURL(new Blob([csv], { type: 'text/csv;charset=utf-8' }))
      const link = document.createElement('a')
      link.href = url
      link.download = `citadel-audit-trail-${auditFrom}-to-${auditTo}.csv`
      link.click()
      window.setTimeout(() => URL.revokeObjectURL(url), 0)
    } catch (requestError) {
      setError(requestError instanceof Error ? requestError.message : 'Could not download the audit trail report.')
    } finally {
      setAuditLoading(false)
    }
  }

  const mutate = async (url: string, method: string, body?: unknown) => {
    const headers = new Headers()
    if (body !== undefined) headers.set('Content-Type', 'application/json')
    if (token) headers.set('Authorization', `Bearer ${token}`)
    if (csrfToken) headers.set('X-CSRF-Token', csrfToken)
    const response = await fetch(url, {
      method,
      headers,
      credentials: 'same-origin',
      body: body === undefined ? undefined : JSON.stringify(body),
    })
    if (!response.ok) {
      const message = await response.text()
      throw new Error(message.trim() || `Request failed (${response.status}).`)
    }
    return response
  }

  const updateAppointmentStatus = async (request: AppointmentRequest, status: AppointmentStatus) => {
    setError('')
    try {
      await mutate(`/api/admin/appointment-requests/${request.id}/status`, 'PATCH', { status })
      await loadWorkspace(token, csrfToken)
    } catch (requestError) {
      setError(requestError instanceof Error ? requestError.message : 'Could not update the booking.')
    }
  }

  const assignAppointment = async (request: AppointmentRequest, userId: string) => {
    setError('')
    try {
      await mutate(`/api/admin/appointment-requests/${request.id}/assignment`, 'PATCH', {
        assignedToUserId: userId ? Number(userId) : null,
      })
      await loadWorkspace(token, csrfToken)
    } catch (requestError) {
      setError(requestError instanceof Error ? requestError.message : 'Could not assign the booking.')
    }
  }

  const createStaff = async (event: FormEvent<HTMLFormElement>) => {
    event.preventDefault()
    setError('')
    setInvitationLinkValue('')
    try {
      const response = await mutate('/api/auth/users', 'POST', newStaff)
      const result = await response.json() as { user: PortalUser; invitationToken: string }
      setManagedUsers((users) => [result.user, ...users])
      setInvitationLinkValue(inviteLink(result.invitationToken))
      setNewStaff({ firstName: '', lastName: '', email: '', jobTitle: '', department: '', role: 'staff' })
    } catch (requestError) {
      setError(requestError instanceof Error ? requestError.message : 'Could not invite this team member.')
    }
  }

  const updateStaff = async (event: FormEvent<HTMLFormElement>, user: PortalUser) => {
    event.preventDefault()
    const fields = new FormData(event.currentTarget)
    const active = fields.get('active') === 'true'
    const values = {
      firstName: String(fields.get('firstName') ?? ''),
      lastName: String(fields.get('lastName') ?? ''),
      jobTitle: String(fields.get('jobTitle') ?? ''),
      department: String(fields.get('department') ?? ''),
      role: String(fields.get('role') ?? user.role),
      availability: String(fields.get('availability') ?? user.availability),
      active,
    }
    setError('')
    try {
      const response = await mutate(`/api/auth/users/${user.id}`, 'PATCH', values)
      const result = await response.json() as { user: PortalUser }
      setManagedUsers((users) => users.map((entry) => entry.id === user.id ? result.user : entry))
    } catch (requestError) {
      setError(requestError instanceof Error ? requestError.message : 'Could not update the staff account.')
    }
  }

  const issueUserLink = async (user: PortalUser) => {
    setError('')
    try {
      const response = await mutate(`/api/auth/users/${user.id}/invitation`, 'POST')
      const result = await response.json() as { invitationToken: string }
      setInvitationLinkValue(inviteLink(result.invitationToken))
      setCopiedInvitation(false)
      setSection('staff')
    } catch (requestError) {
      setError(requestError instanceof Error ? requestError.message : 'Could not issue the password setup link.')
    }
  }

  const acceptInvitation = async (event: FormEvent<HTMLFormElement>) => {
    event.preventDefault()
    setInviteMessage('')
    setError('')
    if (invitePassword.length < 12) {
      setError('Use a password with at least 12 characters.')
      return
    }
    if (invitePassword !== invitePasswordAgain) {
      setError('The passwords do not match.')
      return
    }
    setLoading(true)
    try {
      const response = await fetch('/api/auth/invitations/accept', {
        method: 'POST',
        headers: { 'Content-Type': 'application/json' },
        body: JSON.stringify({ token: inviteToken, password: invitePassword }),
      })
      if (!response.ok) throw new Error(response.status === 410
        ? 'This setup link has expired or was already used. Ask an administrator for a new one.'
        : 'Could not set your password. Check the link and try again.')
      setInviteToken('')
      window.history.replaceState(null, '', window.location.pathname)
      setInvitePassword('')
      setInvitePasswordAgain('')
      setInviteMessage('Password set. You can now sign in and complete authenticator setup.')
    } catch (requestError) {
      setError(requestError instanceof Error ? requestError.message : 'Could not set your password.')
    } finally {
      setLoading(false)
    }
  }

  const signOut = async () => {
    if (csrfToken) {
      setLoading(true)
      try {
        const response = await fetch('/api/auth/logout', {
          method: 'POST',
          headers: { 'X-CSRF-Token': csrfToken },
          credentials: 'same-origin',
        })
        if (!response.ok) throw new Error('Could not securely sign out. Please try again.')
      } catch (requestError) {
        setError(requestError instanceof Error ? requestError.message : 'Could not securely sign out.')
        setLoading(false)
        return
      }
      setLoading(false)
    }
    setOverview(null)
    setToken('')
    setTokenInput('')
    setAuthUser(null)
    setCsrfToken('')
    setAuthChallenge(null)
    setMfaCode('')
    setRecoveryCodes([])
    setManagedUsers([])
    setInvitationLinkValue('')
    setSection('overview')
    setError('')
  }

  const generateReport = async (event: FormEvent<HTMLFormElement>) => {
    event.preventDefault()
    setError('')
    try {
      const generatedReport = await loadAdminReport(reportFrom, reportTo, token, csrfToken, false)
      setReport(generatedReport)
      setReportBookingPage(1)
    } catch (requestError) {
      setError(requestError instanceof Error ? requestError.message : 'Could not generate the report. Choose a valid range and try again.')
    }
  }

  const downloadOperationalReport = () => {
    if (!report) return
    try {
      const rows: (string | number)[][] = [
        ['Citadel Homecare operational report'],
        ['Appointment date range', report.from, report.to],
        ['Generated at', new Date(report.generatedAt).toLocaleString()],
        [],
        ['Summary'],
        ['Approved bookings', report.totalAppointments],
        ['Confirmed bookings', report.appointmentCounts.Confirmed],
        ['Rescheduled bookings', report.appointmentCounts.Rescheduled],
        ['Completed bookings', report.appointmentCounts.Completed],
        ['Call enquiries submitted in period', report.totalRequests],
        ['Website page views', report.totalPageViews],
        [],
        ['Approved bookings'],
        [
          'Booking ID', 'First name', 'Last name', 'Phone', 'Email',
          'Who needs care', 'Service', 'Appointment date', 'Appointment time',
          'Status', 'Assigned staff', 'Request submitted', 'Last updated', 'Additional notes',
        ],
        ...report.appointmentRequests.map((booking) => [
          booking.id,
          booking.firstName,
          booking.lastName,
          `${booking.phoneCountryIso2} ${booking.phoneNumber} (${booking.phoneCountryCode})`,
          booking.email,
          booking.whoNeedsCare,
          booking.primaryService,
          booking.preferredDate ?? '',
          booking.preferredTime ?? '',
          booking.status,
          booking.assignedToName ?? 'Unassigned',
          new Date(booking.createdAt).toLocaleString(),
          new Date(booking.updatedAt).toLocaleString(),
          booking.additionalNotes,
        ]),
      ]
      const csv = `\uFEFF${rows.map((row) => row.map(csvCell).join(',')).join('\r\n')}`
      const url = URL.createObjectURL(new Blob([csv], { type: 'text/csv;charset=utf-8' }))
      const link = document.createElement('a')
      link.href = url
      link.download = `citadel-operational-report-${report.from}-to-${report.to}.csv`
      link.click()
      window.setTimeout(() => URL.revokeObjectURL(url), 0)
    } catch (downloadError) {
      setError(downloadError instanceof Error ? downloadError.message : 'Could not download the operational report.')
    }
  }

  const copyInvitation = async () => {
    try {
      await navigator.clipboard.writeText(invitationLinkValue)
      setCopiedInvitation(true)
    } catch {
      setError('Could not copy the link. Select and copy it manually.')
    }
  }

  const upcomingAppointments = useMemo(() => appointments
    .filter((appointment) => appointment.preferredDate && appointment.preferredDate >= new Date().toISOString().slice(0, 10))
    .sort((a, b) => `${a.preferredDate} ${a.preferredTime ?? ''}`.localeCompare(`${b.preferredDate} ${b.preferredTime ?? ''}`)), [appointments])

  const visibleAppointments = useMemo(() => {
    if (section === 'pending') return appointments.filter((item) => item.status === 'Assigned')
    return appointments
  }, [appointments, section])
  const bookingPageCount = Math.max(1, Math.ceil(visibleAppointments.length / bookingsPerPage))
  const currentBookingPage = Math.min(bookingPage, bookingPageCount)
  const bookingPageStart = (currentBookingPage - 1) * bookingsPerPage
  const paginatedAppointments = visibleAppointments.slice(bookingPageStart, bookingPageStart + bookingsPerPage)

  const title = navigation.find((item) => item.id === section)?.label ?? 'Dashboard'

  const renderAdminBookingTable = () => visibleAppointments.length === 0
    ? <p className="portal-empty">No bookings to show here yet.</p>
    : (
      <>
        <div className="portal-table-scroll">
          <table className="portal-booking-table">
            <thead>
              <tr>
                <th scope="col">Booking</th>
                <th scope="col">Visitor</th>
                <th scope="col">Care requirements</th>
                <th scope="col">Appointment</th>
                <th scope="col">Status</th>
                <th scope="col">Assigned staff</th>
              </tr>
            </thead>
            <tbody>
              {paginatedAppointments.map((item) => (
                <tr key={item.id}>
                  <td>
                    <strong>Request #{item.id}</strong>
                    <small>Submitted {new Date(item.createdAt).toLocaleString()}</small>
                  </td>
                  <td>
                    <strong>{item.firstName} {item.lastName}</strong>
                    <a href={`tel:${item.phoneE164}`}>{item.phoneCountryIso2} {item.phoneNumber} ({item.phoneCountryCode})</a>
                    <a href={`mailto:${item.email}`}>{item.email}</a>
                  </td>
                  <td>
                    <strong>{item.primaryService}</strong>
                    <span>Care for {item.whoNeedsCare.toLowerCase()}</span>
                    {item.additionalNotes && (
                      <details className="portal-table-notes">
                        <summary>View notes</summary>
                        <p>{item.additionalNotes}</p>
                      </details>
                    )}
                  </td>
                  <td>{item.preferredDate ? `${item.preferredDate}${item.preferredTime ? ` · ${item.preferredTime}` : ''}` : 'Not specified'}</td>
                  <td>
                    <div className="portal-table-status">
                      <span className={statusClass(item.status)}>{item.status}</span>
                      <select
                        aria-label={`Booking status for request #${item.id}`}
                        value={item.status}
                        onChange={(event) => {
                          if (allStatuses.includes(event.target.value as AppointmentStatus)) {
                            void updateAppointmentStatus(item, event.target.value as AppointmentStatus)
                          }
                        }}
                      >
                        {allStatuses.map((status) => <option key={status}>{status}</option>)}
                      </select>
                    </div>
                  </td>
                  <td>
                    <div className="portal-table-assignee">
                      <span className="portal-table-assignee-name">{item.assignedToName ? `Assigned to ${item.assignedToName}` : 'Unassigned'}</span>
                      <select
                        aria-label={`Assign request #${item.id} to staff`}
                        value={item.assignedToUserId ?? ''}
                        onChange={(event) => void assignAppointment(item, event.target.value)}
                      >
                        <option value="">Unassigned</option>
                        {staffMembers.filter((user) => user.active && user.setupComplete && user.availability === 'active').map((user) => (
                          <option key={user.id} value={user.id}>{user.firstName} {user.lastName} · {user.jobTitle}</option>
                        ))}
                      </select>
                    </div>
                  </td>
                </tr>
              ))}
            </tbody>
          </table>
        </div>
        <nav className="portal-table-pagination" aria-label="Booking table pages">
          <span>Showing {bookingPageStart + 1}–{bookingPageStart + paginatedAppointments.length} of {visibleAppointments.length} bookings</span>
          <div>
            <button type="button" className="admin-quiet-button" onClick={() => setBookingPage((page) => Math.max(1, page - 1))} disabled={currentBookingPage <= 1}>Previous</button>
            <span>Page {currentBookingPage} of {bookingPageCount}</span>
            <button type="button" className="admin-quiet-button" onClick={() => setBookingPage((page) => Math.min(bookingPageCount, page + 1))} disabled={currentBookingPage >= bookingPageCount}>Next</button>
          </div>
        </nav>
      </>
    )

  const renderStaffAssignmentTable = () => visibleAppointments.length === 0
    ? <p className="portal-empty">No assignments to show here yet.</p>
    : (
      <>
        <div className="portal-table-scroll">
          <table className="portal-booking-table">
            <thead>
              <tr>
                <th scope="col">Booking</th>
                <th scope="col">Visitor</th>
                <th scope="col">Care requirements</th>
                <th scope="col">Appointment</th>
                <th scope="col">Status / update request</th>
              </tr>
            </thead>
            <tbody>
              {paginatedAppointments.map((item) => {
                const statusOptions: AppointmentStatus[] = item.status === 'Assigned'
                  ? ['Accepted', 'Declined']
                  : ['Accepted', 'Confirmed', 'Rescheduled'].includes(item.status)
                    ? ['Confirmed', 'Rescheduled', 'Completed']
                    : []

                return (
                  <tr key={item.id}>
                    <td>
                      <strong>Request #{item.id}</strong>
                      <small>Submitted {new Date(item.createdAt).toLocaleString()}</small>
                    </td>
                    <td>
                      <strong>{item.firstName} {item.lastName}</strong>
                      <a href={`tel:${item.phoneE164}`}>{item.phoneCountryIso2} {item.phoneNumber} ({item.phoneCountryCode})</a>
                      <a href={`mailto:${item.email}`}>{item.email}</a>
                    </td>
                    <td>
                      <strong>{item.primaryService}</strong>
                      <span>Care for {item.whoNeedsCare.toLowerCase()}</span>
                      {item.additionalNotes && (
                        <details className="portal-table-notes">
                          <summary>View notes</summary>
                          <p>{item.additionalNotes}</p>
                        </details>
                      )}
                    </td>
                    <td>{item.preferredDate ? `${item.preferredDate}${item.preferredTime ? ` · ${item.preferredTime}` : ''}` : 'Not specified'}</td>
                    <td>
                      <div className="portal-table-status">
                        <span className={statusClass(item.status)}>{item.status}</span>
                        <select
                          aria-label={`Update request #${item.id}`}
                          value={item.status}
                          onChange={(event) => {
                            if (allStatuses.includes(event.target.value as AppointmentStatus)) {
                              void updateAppointmentStatus(item, event.target.value as AppointmentStatus)
                            }
                          }}
                        >
                          <option value={item.status}>{item.status}</option>
                          {statusOptions.filter((status) => status !== item.status).map((status) => (
                            <option key={status} value={status}>{status === 'Accepted' ? 'Accept assignment' : status === 'Declined' ? 'I can’t handle this' : status}</option>
                          ))}
                        </select>
                      </div>
                    </td>
                  </tr>
                )
              })}
            </tbody>
          </table>
        </div>
        <nav className="portal-table-pagination" aria-label="Assignment table pages">
          <span>Showing {bookingPageStart + 1}–{bookingPageStart + paginatedAppointments.length} of {visibleAppointments.length} assignments</span>
          <div>
            <button type="button" className="admin-quiet-button" onClick={() => setBookingPage((page) => Math.max(1, page - 1))} disabled={currentBookingPage <= 1}>Previous</button>
            <span>Page {currentBookingPage} of {bookingPageCount}</span>
            <button type="button" className="admin-quiet-button" onClick={() => setBookingPage((page) => Math.min(bookingPageCount, page + 1))} disabled={currentBookingPage >= bookingPageCount}>Next</button>
          </div>
        </nav>
      </>
    )

  if (inviteToken) {
    return (
      <main className="portal-login-page">
        <section className="portal-login-card">
          <PortalBrand />
          <PortalThemeToggle className="portal-login-theme-toggle" />
          <span className="eyebrow">SECURE ACCOUNT SETUP</span>
          <h1>Set your password</h1>
          <p>Choose a private password with at least 12 characters. You’ll enroll your authenticator the first time you sign in.</p>
          <form onSubmit={acceptInvitation}>
            <label htmlFor="invite-password">New password</label>
            <input id="invite-password" type="password" autoComplete="new-password" minLength={12} value={invitePassword} onChange={(event) => setInvitePassword(event.target.value)} required />
            <label htmlFor="invite-password-again">Confirm password</label>
            <input id="invite-password-again" type="password" autoComplete="new-password" minLength={12} value={invitePasswordAgain} onChange={(event) => setInvitePasswordAgain(event.target.value)} required />
            {inviteMessage && <p className="portal-success" role="status">{inviteMessage}</p>}
            {error && <p className="admin-error" role="alert">{error}</p>}
            <button className="button button-primary" type="submit" disabled={loading}>{loading ? 'Saving password…' : 'Set password'}</button>
          </form>
          <a className="admin-back-link" href="/portal">Back to sign in</a>
        </section>
      </main>
    )
  }

  if (!overview) {
    return (
      <main className="portal-login-page">
        <PortalThemeToggle className="portal-login-theme-toggle" />
        <section className="portal-login-card" aria-labelledby="portal-login-title">
          <PortalBrand variant="login" />
          <h1 className={loginView === 'sign-in' ? 'visually-hidden' : ''} id="portal-login-title">
            {loginView === 'reset-password' ? 'Reset your password' : 'Portal sign in'}
          </h1>
          {authChallenge ? (
            <>
              <p>{authChallenge.step === 'enroll'
                ? 'Scan this code with Google Authenticator or another authenticator app. You can also enter the setup key manually.'
                : 'Your password was accepted. Enter the current code from the authenticator app linked to this account, or use an unused recovery code. Keep these codes private.'}</p>
              {authChallenge.step === 'enroll' && authChallenge.otpauthUrl && (
                <div className="portal-authenticator-qr">
                  <QRCodeSVG value={authChallenge.otpauthUrl} size={200} level="M" includeMargin title="Authenticator setup QR code" />
                </div>
              )}
              {authChallenge.secret && <div className="portal-secret"><strong>Authenticator setup key</strong><code>{authChallenge.secret}</code></div>}
              <form onSubmit={verifyMfa}>
                <label htmlFor="portal-mfa-code">Authenticator or recovery code</label>
                <input id="portal-mfa-code" autoComplete="one-time-code" value={mfaCode} onChange={(event) => setMfaCode(event.target.value)} required />
                {error && <p className="admin-error" role="alert">{error}</p>}
                <button className="button button-primary" type="submit" disabled={loading}>{loading ? 'Verifying…' : 'Verify and sign in'}</button>
              </form>
              <button type="button" className="admin-back-link admin-text-button" onClick={() => { setAuthChallenge(null); setError('') }}>Back to sign in</button>
            </>
          ) : localAdminMode && !localAccountMode ? (
            <>
              <p>Enter the local development admin token from your private <code>.env</code> file.</p>
              <form onSubmit={openWorkspace}>
                <label htmlFor="portal-token">Local admin token</label>
                <input id="portal-token" type="password" autoComplete="current-password" value={tokenInput} onChange={(event) => setTokenInput(event.target.value)} required />
                {error && <p className="admin-error" role="alert">{error}</p>}
                <button className="button button-primary" type="submit" disabled={loading}>{loading ? 'Signing in…' : 'Open workspace'}</button>
              </form>
              <button type="button" className="admin-back-link admin-text-button" onClick={() => { setLocalAccountMode(true); setError('') }}>Staff or account sign-in</button>
            </>
          ) : loginView === 'reset-password' ? (
            <>
              <p>Password resets are handled by a portal administrator. Contact the team to request a secure, single-use reset link; reset links are not sent automatically.</p>
              <a className="portal-contact-admin" href="mailto:info@citadelhomecare.co.uk?subject=Portal%20password%20reset">
                <Icon name="mail" size={17} />Email the administrator
              </a>
              <button type="button" className="admin-back-link admin-text-button" onClick={() => { setLoginView('sign-in'); setError('') }}>Back to sign in</button>
            </>
          ) : (
            <>
              <p>Use your work account. Staff and administrator workspaces share a secure sign-in.</p>
              {inviteMessage && <p className="portal-success" role="status">{inviteMessage}</p>}
              <form onSubmit={openWorkspace}>
                <label className="portal-login-field-label" htmlFor="portal-email"><Icon name="mail" size={16} />Work email</label>
                <input id="portal-email" type="email" autoComplete="username" value={emailInput} onChange={(event) => setEmailInput(event.target.value)} required />
                <label className="portal-login-field-label" htmlFor="portal-password"><Icon name="lock" size={16} />Password</label>
                <input id="portal-password" type="password" autoComplete="current-password" value={passwordInput} onChange={(event) => setPasswordInput(event.target.value)} required />
                {error && <p className="admin-error" role="alert">{error}</p>}
                <button className="button button-primary" type="submit" disabled={loading}>{loading ? 'Signing in…' : 'Sign in'}</button>
              </form>
              <div className="portal-auth-links">
                <button type="button" className="admin-text-button" onClick={() => { setLoginView('reset-password'); setError('') }}>Forgot password?</button>
              </div>
              {localAdminMode && allowLocalAdminToken && <button type="button" className="admin-back-link admin-text-button" onClick={() => { setLocalAccountMode(false); setError('') }}>Use local admin token instead</button>}
            </>
          )}
        </section>
      </main>
    )
  }

  const pendingRequests = overview.appointmentCounts.Pending + overview.appointmentCounts['Under Review']
  const stats = isAdmin
    ? [
      { label: 'Total bookings', value: overview.appointmentRequestTotal, note: 'All visitor requests' },
      { label: 'Pending requests', value: overview.appointmentCounts.Pending + overview.appointmentCounts['Under Review'], note: 'Awaiting review' },
      { label: 'Active staff', value: overview.activeStaffCount, note: 'Available team members' },
      { label: 'Completed bookings', value: overview.appointmentCounts.Completed, note: 'Successfully completed' },
    ]
    : [
      { label: 'Assigned to me', value: appointments.length, note: 'Requests in your queue' },
      { label: 'Awaiting my response', value: overview.appointmentCounts.Assigned, note: 'Accept or decline' },
      { label: 'Upcoming appointments', value: upcomingAppointments.length, note: 'Scheduled meetings' },
      { label: 'Completed', value: overview.appointmentCounts.Completed, note: 'Completed by you' },
    ]

  return (
    <main className="admin-page portal-page">
      <div className="portal-layout">
        <aside className="portal-sidebar" aria-label={`${isAdmin ? 'Administration' : 'Staff'} navigation`}>
          <PortalBrand />
          <p className="portal-sidebar-caption">{isAdmin ? 'ADMINISTRATION' : 'STAFF WORKSPACE'}</p>
          <nav>
            {navigation.map((item) => (
              <button key={item.id} type="button" className={section === item.id ? 'is-selected' : ''} onClick={() => {
                setBookingPage(1)
                setSection(item.id)
              }}>
                <span>{item.label}</span>
                {item.id === 'bookings' && isAdmin && pendingRequests > 0 && <span className="portal-nav-count" aria-label={`${pendingRequests} pending requests`}>{pendingRequests}</span>}
                {item.id === 'pending' && !isAdmin && overview.appointmentCounts.Assigned > 0 && <span className="portal-nav-count">{overview.appointmentCounts.Assigned}</span>}
              </button>
            ))}
          </nav>
          <div className="portal-sidebar-user">
            <span className="portal-avatar">{(authUser?.firstName || 'C').slice(0, 1)}{(authUser?.lastName || 'H').slice(0, 1)}</span>
            <span><strong>{authUser ? `${authUser.firstName} ${authUser.lastName}` : 'Citadel Admin'}</strong><small>{authUser?.jobTitle || (isAdmin ? 'Administrator' : 'Care team')}</small></span>
          </div>
        </aside>

        <div className="portal-content">
          <header className="admin-header portal-header">
            <div className="portal-workspace-label">{isAdmin ? 'Administration Workspace' : 'Staff Workspace'}</div>
            <div className="admin-header-actions">
              <span className="admin-local-badge">{authUser ? `${authUser.firstName} ${authUser.lastName} · ${authUser.role}` : 'Local administrator'}</span>
              <PortalThemeToggle />
              <button type="button" className="admin-quiet-button" onClick={() => void refresh()} disabled={loading}>Refresh</button>
              <button type="button" className="admin-quiet-button" onClick={() => void signOut()}>Sign out</button>
            </div>
          </header>
          <section className="portal-main">
          <div className="portal-title-row">
            <div>
              {!isAdmin && <span className="eyebrow">CITADEL STAFF PORTAL</span>}
              <h1>{title}</h1>
              <p>{isAdmin
                ? 'Review incoming care requests, coordinate the team, and monitor operations.'
                : `Welcome back${authUser?.firstName ? `, ${authUser.firstName}` : ''}. Here is the work assigned to you.`}</p>
            </div>
            <span className="portal-updated">{lastUpdated ? `Updated ${lastUpdated.toLocaleTimeString()}` : 'Live workspace'}</span>
          </div>
          {error && <p className="admin-error admin-page-error" role="alert">{error}</p>}
          {notificationMessage && <p className="portal-notification-message" role="status">{notificationMessage}</p>}
          {!isAdmin && recoveryCodes.length > 0 && (
            <section className="admin-recovery-codes">
              <h2>Save your recovery codes</h2>
              <p>These are shown once. Store them privately; each code can be used once if you lose your authenticator.</p>
              <ul>{recoveryCodes.map((code) => <li key={code}><code>{code}</code></li>)}</ul>
              <button type="button" className="admin-quiet-button" onClick={() => setRecoveryCodes([])}>I have saved these codes</button>
            </section>
          )}

          {section === 'overview' && (
            <>
              <div className="admin-stat-grid portal-stat-grid" aria-label="Workspace summary">
                {stats.map((stat) => <article className="admin-stat-card" key={stat.label}><span>{stat.label}</span><strong>{stat.value}</strong><small>{stat.note}</small></article>)}
              </div>
              {isAdmin ? (
                <>
                  <div className="portal-dashboard-chart-grid">
                    <PortalBarChart
                      title="Bookings by status"
                      rows={allStatuses.map((status) => ({
                        label: status,
                        value: overview.appointmentCounts[status],
                        color: appointmentStatusColors[status],
                      }))}
                      unit="bookings"
                      emptyMessage="No bookings yet"
                    />
                    <PortalDonutChart
                      title="Enquiries by status"
                      rows={[
                        { label: 'New', value: overview.requestCounts.new, color: 'var(--chart-pending)' },
                        { label: 'Contacted', value: overview.requestCounts.contacted, color: 'var(--chart-assigned)' },
                        { label: 'Closed', value: overview.requestCounts.closed, color: 'var(--chart-completed)' },
                      ]}
                      unit="enquiries"
                      emptyMessage="No enquiries yet"
                    />
                  </div>
                  <section className="admin-panel portal-activity-panel">
                    <div className="admin-panel-heading">
                      <div><span className="eyebrow">AUDIT TRAIL</span><h2>Recent activity</h2></div>
                      <span className="admin-count">{auditEvents.length}</span>
                    </div>
                    <form className="portal-audit-controls" onSubmit={filterAuditTrail}>
                      <label>From<input type="date" value={auditFrom} onChange={(event) => setAuditFrom(event.target.value)} required /></label>
                      <label>To<input type="date" value={auditTo} onChange={(event) => setAuditTo(event.target.value)} required /></label>
                      <button type="submit" className="admin-quiet-button" disabled={auditLoading}>Apply filter</button>
                      <button type="button" className="admin-refresh-button" onClick={() => void downloadAuditTrail()} disabled={auditLoading}>Download report</button>
                    </form>
                    {auditLoading && <p className="portal-audit-status" role="status">Loading audit trail…</p>}
                    {auditEvents.length === 0 ? (
                      <p className="portal-panel-intro">No activity was recorded for this date range.</p>
                    ) : (
                      <>
                        <div className="portal-table-scroll portal-audit-scroll">
                          <table className="portal-audit-table">
                            <thead><tr><th>Activity</th><th>User</th><th>Details</th><th>Date and time</th></tr></thead>
                            <tbody>
                              {visibleAuditEvents.map((activity) => (
                                <tr key={activity.id}>
                                  <td><strong>{activityDescription(activity)}</strong></td>
                                  <td>{activity.actorUserId ? `Account user ${activity.actorUserId}` : 'Local administrator'}</td>
                                  <td>{activity.action === 'admin_page_view' ? '—' : activity.details || '—'}</td>
                                  <td><time dateTime={activity.createdAt}>{new Date(activity.createdAt).toLocaleString()}</time></td>
                                </tr>
                              ))}
                            </tbody>
                          </table>
                        </div>
                        <nav className="portal-audit-pagination" aria-label="Audit trail pages">
                          <span>Showing {auditFirstEvent}–{auditLastEvent} of {auditEvents.length} events</span>
                          <div>
                            <button type="button" className="admin-quiet-button" onClick={() => setAuditPage((page) => page - 1)} disabled={auditPage === 1 || auditLoading}>Previous</button>
                            <span>Page {auditPage} of {auditPageCount}</span>
                            <button type="button" className="admin-quiet-button" onClick={() => setAuditPage((page) => page + 1)} disabled={auditPage >= auditPageCount || auditLoading}>Next</button>
                          </div>
                        </nav>
                      </>
                    )}
                  </section>
                </>
              ) : (
                <>
                  <section className="admin-panel">
                    <div className="admin-panel-heading"><div><span className="eyebrow">YOUR ASSIGNMENTS</span><h2>Recent assignments</h2></div></div>
                    {renderStaffAssignmentTable()}
                  </section>
                </>
              )}
            </>
          )}

          {(section === 'bookings' || section === 'pending') && (
            <section className="admin-panel">
              <div className="admin-panel-heading"><div><span className="eyebrow">BOOKING MANAGEMENT</span><h2>{title}</h2></div><span className="admin-count">{visibleAppointments.length}</span></div>
              {section === 'pending' && <p className="portal-panel-intro">These bookings are assigned to you and are waiting for you to accept or decline.</p>}
              {isAdmin && section === 'bookings' ? renderAdminBookingTable() : renderStaffAssignmentTable()}
            </section>
          )}

          {section === 'staff' && isAdmin && (
            <>
              <section className="admin-panel">
                <div className="admin-panel-heading"><div><span className="eyebrow">TEAM DIRECTORY</span><h2>Invite a team member</h2></div><span className="admin-count">{staffMembers.length}</span></div>
                <form className="portal-staff-form" onSubmit={createStaff}>
                  <label>First name<input value={newStaff.firstName} onChange={(event) => setNewStaff({ ...newStaff, firstName: event.target.value })} maxLength={100} required /></label>
                  <label>Last name<input value={newStaff.lastName} onChange={(event) => setNewStaff({ ...newStaff, lastName: event.target.value })} maxLength={100} required /></label>
                  <label>Work email<input type="email" value={newStaff.email} onChange={(event) => setNewStaff({ ...newStaff, email: event.target.value })} maxLength={254} required /></label>
                  <label>Job title<input value={newStaff.jobTitle} onChange={(event) => setNewStaff({ ...newStaff, jobTitle: event.target.value })} maxLength={120} required /></label>
                  <label>Department<input value={newStaff.department} onChange={(event) => setNewStaff({ ...newStaff, department: event.target.value })} maxLength={120} required /></label>
                  <label>Role<select value={newStaff.role} onChange={(event) => setNewStaff({ ...newStaff, role: event.target.value as PortalUser['role'] })}><option value="staff">Staff</option><option value="admin">Administrator</option></select></label>
                  <button type="submit" className="admin-refresh-button">Create account &amp; invitation</button>
                </form>
                <p className="portal-panel-intro">The new team member sets their own password using a single-use link valid for 72 hours. Until email delivery is configured, copy and share the link securely.</p>
                {invitationLinkValue && <div className="portal-invite-link"><label htmlFor="staff-invite-link">One-time setup link</label><div><input id="staff-invite-link" readOnly value={invitationLinkValue} onFocus={(event) => event.currentTarget.select()} /><button type="button" className="admin-quiet-button" onClick={() => void copyInvitation()}>{copiedInvitation ? 'Copied' : 'Copy link'}</button></div><small>Anyone with this link can set the account password once. Treat it as a secret.</small></div>}
              </section>
              <section className="admin-panel">
                <div className="admin-panel-heading"><div><span className="eyebrow">STAFF DIRECTORY</span><h2>Manage team accounts</h2></div><span className="admin-count">{managedUsers.length}</span></div>
                <div className="portal-staff-table-scroll">
                  <table className="portal-staff-table">
                    <thead>
                      <tr>
                        <th scope="col">Team member</th>
                        <th scope="col">Job details</th>
                        <th scope="col">Role</th>
                        <th scope="col">Availability</th>
                        <th scope="col">Account</th>
                        <th scope="col">Actions</th>
                      </tr>
                    </thead>
                    <tbody>
                      {managedUsers.map((user) => {
                        const formId = `staff-edit-${user.id}`
                        return (
                          <tr key={user.id}>
                            <td>
                              <div className="portal-staff-table-fields">
                                <label className="portal-staff-table-field"><span>First</span><input form={formId} name="firstName" aria-label={`First name for ${user.email}`} defaultValue={user.firstName} maxLength={100} required /></label>
                                <label className="portal-staff-table-field"><span>Last</span><input form={formId} name="lastName" aria-label={`Last name for ${user.email}`} defaultValue={user.lastName} maxLength={100} required /></label>
                              </div>
                              <small className="portal-staff-table-email">{user.email}</small>
                              <small className="portal-staff-table-setup">{user.setupComplete ? 'Setup complete' : 'Invitation pending'}</small>
                            </td>
                            <td>
                              <div className="portal-staff-table-fields">
                                <label className="portal-staff-table-field"><span>Title</span><input form={formId} name="jobTitle" aria-label={`Job title for ${user.email}`} defaultValue={user.jobTitle} maxLength={120} required /></label>
                                <label className="portal-staff-table-field"><span>Department</span><input form={formId} name="department" aria-label={`Department for ${user.email}`} defaultValue={user.department} maxLength={120} required /></label>
                              </div>
                            </td>
                            <td>
                              <select form={formId} name="role" aria-label={`Role for ${user.email}`} defaultValue={user.role}>
                                <option value="staff">Staff</option>
                                <option value="admin">Administrator</option>
                              </select>
                            </td>
                            <td>
                              <select form={formId} name="availability" aria-label={`Availability for ${user.email}`} defaultValue={user.availability}>
                                <option value="active">Available</option>
                                <option value="on_leave">On leave</option>
                              </select>
                            </td>
                            <td>
                              <span className={`portal-status ${user.active ? 'portal-status-accepted' : 'portal-status-cancelled'}`}>{user.active ? 'Active' : 'Inactive'}</span>
                              <select form={formId} name="active" aria-label={`Account status for ${user.email}`} defaultValue={String(user.active)}>
                                <option value="true">Active</option>
                                <option value="false">Inactive</option>
                              </select>
                            </td>
                            <td>
                              <div className="portal-staff-table-actions">
                                <form id={formId} onSubmit={(event) => void updateStaff(event, user)} />
                                <button type="submit" form={formId} className="admin-quiet-button">Save changes</button>
                                <button type="button" className="admin-quiet-button" onClick={() => void issueUserLink(user)}>{user.setupComplete ? 'Issue password reset link' : 'Resend invitation'}</button>
                              </div>
                            </td>
                          </tr>
                        )
                      })}
                    </tbody>
                  </table>
                </div>
              </section>
            </>
          )}

          {section === 'reports' && isAdmin && (
            <section className="admin-panel">
              <div className="admin-panel-heading">
                <div><span className="eyebrow">REPORTS</span><h2>Generate operational report</h2></div>
              </div>
              <form className="portal-report-controls" onSubmit={generateReport}>
                <label>From<input type="date" value={reportFrom} onChange={(event) => setReportFrom(event.target.value)} required /></label>
                <label>To<input type="date" value={reportTo} onChange={(event) => setReportTo(event.target.value)} required /></label>
                <button className="admin-refresh-button" type="submit">Generate report</button>
              </form>
              <p className="portal-panel-intro">Approved bookings are filtered by appointment date. Enquiries and website activity use the date they were recorded.</p>
              {report && (
                <>
                  <div className="portal-report-summary" aria-label="Operational report summary">
                    <article><span>Approved bookings</span><strong>{report.totalAppointments}</strong><small>Confirmed, rescheduled, or completed</small></article>
                    <article><span>Call enquiries</span><strong>{report.totalRequests}</strong><small>Submitted during this period</small></article>
                    <article><span>Website page views</span><strong>{report.totalPageViews}</strong><small>Across {report.topPages.length} top pages</small></article>
                    <article><span>Generated</span><strong>{new Date(report.generatedAt).toLocaleString()}</strong><small>{report.from} to {report.to}</small></article>
                  </div>

                  <div className="portal-report-section-heading">
                    <div>
                      <h3>Approved bookings</h3>
                      <p>
                        Confirmed: {report.appointmentCounts.Confirmed}
                        {' · '}Rescheduled: {report.appointmentCounts.Rescheduled}
                        {' · '}Completed: {report.appointmentCounts.Completed}
                      </p>
                    </div>
                    <button type="button" className="admin-refresh-button" onClick={downloadOperationalReport}>Download report</button>
                  </div>

                  {reportBookings.length === 0 ? (
                    <p className="portal-panel-intro">No approved bookings were scheduled in this date range.</p>
                  ) : (
                    <>
                      <div className="portal-table-scroll portal-report-table-scroll">
                        <table className="portal-report-table">
                          <thead>
                            <tr>
                              <th scope="col">Booking</th>
                              <th scope="col">Client</th>
                              <th scope="col">Contact</th>
                              <th scope="col">Care requirements</th>
                              <th scope="col">Appointment</th>
                              <th scope="col">Status</th>
                              <th scope="col">Assigned staff</th>
                              <th scope="col">Last updated</th>
                              <th scope="col">Additional notes</th>
                            </tr>
                          </thead>
                          <tbody>
                            {visibleReportBookings.map((booking) => (
                              <tr key={booking.id}>
                                <td><strong>#{booking.id}</strong><small>Submitted {new Date(booking.createdAt).toLocaleString()}</small></td>
                                <td><strong>{booking.firstName} {booking.lastName}</strong><small>Care for {booking.whoNeedsCare}</small></td>
                                <td>
                                  <a href={`tel:${booking.phoneE164}`}>{booking.phoneCountryIso2} {booking.phoneNumber}</a>
                                  <a href={`mailto:${booking.email}`}>{booking.email}</a>
                                </td>
                                <td><strong>{booking.primaryService}</strong></td>
                                <td><strong>{booking.preferredDate}</strong><small>{booking.preferredTime || 'Time not specified'}</small></td>
                                <td><span className={statusClass(booking.status)}>{booking.status}</span></td>
                                <td>{booking.assignedToName || 'Unassigned'}</td>
                                <td>{new Date(booking.updatedAt).toLocaleString()}</td>
                                <td>{booking.additionalNotes || '—'}</td>
                              </tr>
                            ))}
                          </tbody>
                        </table>
                      </div>
                      <nav className="portal-table-pagination" aria-label="Report booking pages">
                        <span>Showing {reportBookingFirst}–{reportBookingLast} of {reportBookings.length} bookings</span>
                        <div>
                          <button type="button" className="admin-quiet-button" onClick={() => setReportBookingPage((page) => Math.max(1, page - 1))} disabled={reportBookingPage <= 1}>Previous</button>
                          <span>Page {reportBookingPage} of {reportBookingPageCount}</span>
                          <button type="button" className="admin-quiet-button" onClick={() => setReportBookingPage((page) => Math.min(reportBookingPageCount, page + 1))} disabled={reportBookingPage >= reportBookingPageCount}>Next</button>
                        </div>
                      </nav>
                    </>
                  )}

                  {report.topPages.length > 0 && (
                    <div className="portal-report-traffic">
                      <h3>Top website pages</h3>
                      <ul>{report.topPages.map((page) => <li key={page.pagePath}><span>{page.pagePath}</span><strong>{page.views} views</strong></li>)}</ul>
                    </div>
                  )}
                </>
              )}
              <p className="admin-privacy-note">Report exports contain private contact information. Store and share them carefully.</p>
            </section>
          )}

          <p className="admin-last-updated">Workspace data refreshes every 30 seconds. {!isAdmin && 'You can only view bookings assigned to your account.'}</p>
          </section>
        </div>
      </div>
    </main>
  )
}

function PortalBrand({ variant = 'default' }: { variant?: 'default' | 'login' }) {
  return (
    <a className={`admin-brand portal-brand${variant === 'login' ? ' portal-login-brand' : ''}`} href="/" aria-label="Citadel Homecare home">
      <img src="/logo.png" alt="" />
      {variant === 'login' ? <span>Citadel Homecare</span> : <>citadel<span>homecare</span></>}
    </a>
  )
}

function PortalThemeToggle({ className = '' }: { className?: string }) {
  const { theme, toggleTheme } = useTheme()
  const nextTheme = theme === 'light' ? 'dark' : 'light'
  return (
    <button
      type="button"
      className={`theme-toggle portal-theme-toggle ${className}`}
      onClick={toggleTheme}
      aria-label={`Switch to ${nextTheme} mode`}
      aria-pressed={theme === 'dark'}
      title={`Switch to ${nextTheme} mode`}
    >
      <Icon name={theme === 'light' ? 'moon' : 'sun'} size={19} />
    </button>
  )
}

function PortalBarChart({
  title,
  rows,
  unit,
  emptyMessage,
}: {
  title: string
  rows: { label: string; value: number; color: string }[]
  unit: string
  emptyMessage: string
}) {
  const total = rows.reduce((sum, row) => sum + row.value, 0)
  const activeRows = rows.filter((row) => row.value > 0)
  const maxValue = Math.max(0, ...activeRows.map((row) => row.value))

  return (
    <section className="admin-panel portal-chart-panel">
      <div className="admin-panel-heading">
        <h2>{title}</h2>
        <span className="admin-count" aria-label={`${total} total ${unit}`}>{total}</span>
      </div>
      {activeRows.length === 0 ? (
        <p className="portal-chart-empty">{emptyMessage}</p>
      ) : (
        <div className="portal-histogram-scroll">
          <div
            className="portal-histogram"
            role="img"
            aria-label={`${total} ${unit} by status: ${activeRows.map(({ label, value }) => `${label} ${value}`).join(', ')}`}
          >
            <div className="portal-histogram-axis" aria-hidden="true"><span>{maxValue}</span><span>0</span></div>
            <div className="portal-histogram-columns">
              {activeRows.map(({ label, value, color }) => (
                <div className="portal-histogram-column" key={label}>
                  <strong>{value}</strong>
                  <div className="portal-histogram-bar-space">
                    <span className="portal-histogram-bar" style={{ height: `${value / maxValue * 100}%`, backgroundColor: color }} />
                  </div>
                  <span className="portal-histogram-label">{label}</span>
                </div>
              ))}
            </div>
          </div>
        </div>
      )}
    </section>
  )
}

function PortalDonutChart({
  title,
  rows,
  unit,
  emptyMessage,
}: {
  title: string
  rows: { label: string; value: number; color: string }[]
  unit: string
  emptyMessage: string
}) {
  const total = rows.reduce((sum, row) => sum + row.value, 0)
  const activeRows = rows.filter((row) => row.value > 0)
  const segments = activeRows.map((row, index) => ({
    ...row,
    share: row.value / total * 100,
    offset: activeRows.slice(0, index).reduce((sum, previous) => sum + previous.value, 0) / total * 100,
  }))

  return (
    <section className="admin-panel portal-chart-panel">
      <div className="admin-panel-heading"><h2>{title}</h2></div>
      <div className="portal-donut-layout">
        <div className="portal-donut">
          <svg viewBox="0 0 120 120" role="img" aria-label={`${total} total ${unit}`}>
            <circle className="portal-donut-track" cx="60" cy="60" r="44" fill="none" />
            {segments.map(({ label, color, share, offset }) => (
                <circle
                  key={label}
                  className="portal-donut-segment"
                  cx="60"
                  cy="60"
                  r="44"
                  pathLength={100}
                  fill="none"
                  stroke={color}
                  strokeDasharray={`${share} ${100 - share}`}
                  strokeDashoffset={-offset}
                />
            ))}
          </svg>
          <div className="portal-donut-center" aria-hidden="true"><strong>{total}</strong><span>{unit}</span></div>
        </div>
        {activeRows.length > 0 ? (
          <ul className="portal-chart-legend">
            {activeRows.map(({ label, value, color }) => (
              <li key={label}>
                <span className="portal-chart-legend-dot" style={{ backgroundColor: color }} aria-hidden="true" />
                <span>{label}</span>
                <strong>{value}</strong>
              </li>
            ))}
          </ul>
        ) : (
          <p className="portal-chart-empty">{emptyMessage}</p>
        )}
      </div>
    </section>
  )
}

