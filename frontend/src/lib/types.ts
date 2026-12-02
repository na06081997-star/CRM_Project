export type Role = 'super_admin' | 'admin' | 'coordinator' | 'staff' | 'user'
export type BookingType = 'activity' | 'rental' | 'internal' | 'maintenance' | 'closed'
export type BookingStatus = 'pending' | 'confirmed' | 'cancelled' | 'rejected'
export type RequestStatus = 'pending' | 'approved' | 'rejected' | 'cancelled'
export type PaymentMethod = 'bank_transfer' | 'check' | 'cash' | 'credit_card'
export type TaskStatus = 'open' | 'in_progress' | 'done' | 'cancelled'
export type ID = string

export type AccountStatus = 'pending' | 'active' | 'disabled'

export interface Invitation {
  sentAt: string | null
  createdAt: string
  expiresAt: string
  usedAt: string | null
  status: 'sent' | 'failed' | 'expired' | 'used' | 'revoked'
  deliveryError: string | null
}

export interface User {
  id: ID
  username: string
  email: string
  fullName: string
  phone: string | null
  role: Role
  staffKind: string | null
  avatarColor: string
  isActive: boolean
  createdAt: string
  status: AccountStatus
  hasPassword: boolean
  activatedAt: string | null
  firstLoginAt: string | null
  lastLoginAt: string | null
  loginHistoryKnown: boolean
  invitation?: Invitation
}

/** Step 2 of a login: the code was e-mailed. */
export interface Challenge {
  challenge: string
  email: string
  sent: boolean
  resendIn: number
  codeTtl: number
  flow: 'activation' | 'login'
}

export interface SessionResponse {
  expiresAt: string
  user: User
  permissions: string[]
}

export interface LinkInfo {
  status: 'valid' | 'expired' | 'used' | 'replaced' | 'disabled'
  username?: string
  fullName?: string
  email?: string
  expiresAt: string
}

export interface Me {
  user: User
  permissions: string[]
}

export interface Building {
  id: ID
  name: string
  address: string
  opensAt: string
  closesAt: string
}

export interface Room {
  id: ID
  buildingId: ID
  name: string
  kind: string
  capacity: number
  color: string
  description: string
  rules: string
  equipment: string[]
  hourlyRate: number
  minHours: number
  bufferMinutes: number
  isBookable: boolean
  isActive: boolean
  imageKey: string | null
  sortOrder: number
}

export interface EquipmentItem {
  id: ID
  code: string
  label: string
  flatPrice: number
}

export interface Activity {
  id: ID
  name: string
  description: string
  coordinatorId: ID | null
  defaultRoomId: ID | null
  color: string
  audience: string
  isActive: boolean
  sessionsCount: number
}

export interface Customer {
  id: ID
  name: string
  kind: 'private' | 'organization' | 'internal'
  contactName: string | null
  phone: string | null
  email: string | null
  taxId: string | null
  notes: string
  userId: ID | null
  createdAt: string
  bookingsCount: number
  totalBilled: number
  totalPaid: number
}

export interface Booking {
  id: ID
  roomId: ID
  title: string
  type: BookingType
  status: BookingStatus
  startsAt: string
  endsAt: string
  bufferMinutes: number
  activityId: ID | null
  coordinatorId: ID | null
  customerId: ID | null
  requestId: ID | null
  seriesId: ID | null
  attendees: number
  equipment: string[]
  tablesCount: number
  chairsCount: number
  price: number
  notes: string
  internalNotes?: string
  createdBy: ID | null
  createdAt: string
  cancelRequestedAt: string | null
  cancelRequestedBy: ID | null
  cancelRequestReason: string
  roomName: string
  buildingId: ID
  coordinatorName: string | null
  customerName: string | null
  paidAmount: number
}

export interface BookingRequest {
  id: ID
  number: number
  contactName: string
  contactPhone: string
  userId: ID
  customerId: ID | null
  roomId: ID
  route: 'rental' | 'activity'
  activityId: ID | null
  tablesCount: number
  chairsCount: number
  /** Weekly activity (חוג) repeating until this date. */
  repeatUntil: string | null
  approvedCount?: number
  skippedDates?: string[]
  title: string
  eventKind: string
  startsAt: string
  endsAt: string
  attendees: number
  equipment: string[]
  notes: string
  status: RequestStatus
  quotedPrice: number
  finalPrice: number | null
  internalNotes?: string
  rejectionReason: string
  reviewedBy: ID | null
  reviewedAt: string | null
  bookingId: ID | null
  createdAt: string
  roomName: string
  requesterName: string
  requesterEmail: string
  requesterPhone: string | null
  requesterRole: Role
  activityName: string | null
  bookingStatus: BookingStatus | null
  cancelRequested: boolean
  bookingPrice: number | null
  paidAmount: number
  paymentMethod: PaymentMethod | null
  paidAt: string | null
  hasConflict: boolean
}

export interface Payment {
  id: ID
  bookingId: ID
  amount: number
  method: PaymentMethod
  reference: string
  paidAt: string
  notes: string
  recordedBy: ID | null
  createdAt: string
  bookingTitle: string
  customerName: string | null
}

export interface PaymentSummary {
  totalBilled: number
  totalPaid: number
  outstanding: number
  unpaidCount: number
  byMethod: Partial<Record<PaymentMethod, number>>
  paidThisMonth: number
}

export interface Task {
  id: ID
  title: string
  description: string
  kind: string
  status: TaskStatus
  roomId: ID | null
  bookingId: ID | null
  scheduleId: ID | null
  assigneeId: ID | null
  dueAt: string
  completedAt: string | null
  completionNote: string
  reminderSentAt: string | null
  /** Set on tickets opened by a coordinator. */
  reportedBy: ID | null
  createdAt: string
  roomName: string | null
  assigneeName: string | null
  reporterName: string | null
  reporterPhone: string | null
  bookingTitle: string | null
}

export interface TaskSchedule {
  id: ID
  title: string
  kind: string
  roomId: ID | null
  assigneeId: ID | null
  weekdays: number[]
  timeOfDay: string
  durationMinutes: number
  isActive: boolean
}

export interface Conflict {
  bookingId: ID
  title: string
  startsAt: string
  endsAt: string
  reason: 'overlap' | 'buffer' | 'maintenance'
}

export interface Occurrence {
  startsAt: string
  endsAt: string
  free: boolean
}

export interface RoomOption {
  roomId: ID
  roomName: string
  buildingName: string
  capacity: number
}

/** Answer of POST /availability/check: is the slot free, and what else is. */
export interface SlotCheck {
  free: boolean
  conflicts: Conflict[]
  outsideHours: boolean
  hours: string
  inPast: boolean
  bufferMinutes: number
  sameRoom: { start: string; end: string }[] | null
  otherRooms: RoomOption[] | null
  occurrences?: Occurrence[]
}

export interface Contract {
  id: ID
  userId: ID
  title: string
  body: string
  method: 'digital' | 'scan'
  status: 'pending' | 'signed' | 'cancelled'
  expiresAt: string
  sentAt: string | null
  signedName: string
  signedAt: string | null
  createdAt: string
  userName: string
  userEmail: string
  userPhone: string | null
  /** opensign: signed as a PDF in OpenSign; builtin: signature pad on the CRM page. */
  provider?: 'opensign' | 'builtin'
}

export interface PublicContract {
  title: string
  body: string
  status: 'pending' | 'signed' | 'cancelled' | 'expired'
  name: string
  signedAt: string | null
  expiresAt: string
  /** OpenSign document to sign (absent: built-in signature on the page). */
  signUrl?: string
}

export interface PriceQuote {
  hours: number
  billableHours: number
  base: number
  extras: number
  total: number
  lines: { label: string; amount: number }[] | null
}

export interface SignageScreen {
  id: ID
  slug: string
  name: string
  buildingId: ID | null
  theme: 'dark' | 'light'
  welcomeText: string
  rotateSeconds: number
  roomIds: ID[]
  isActive: boolean
}

export interface Announcement {
  id: ID
  title: string
  body: string
  imageKey: string | null
  startsAt: string
  endsAt: string | null
  priority: number
  screenId: ID | null
  createdAt: string
}

export interface SignageEvent {
  bookingId: ID
  title: string
  type: BookingType
  startsAt: string
  endsAt: string
  roomId: ID
  roomName: string
  host: string | null
}

export interface SignageRoom {
  roomId: ID
  name: string
  color: string
  state: 'available' | 'occupied' | 'soon' | 'closed'
  current: SignageEvent | null
  next: SignageEvent | null
  minutesRemaining: number
  minutesUntilNext: number
  progressPercent: number
}

export interface SignageView {
  screen: SignageScreen | null
  building: Building | null
  generatedAt: string
  rooms: SignageRoom[]
  upcoming: SignageEvent[] | null
  announcements: Announcement[] | null
  stats: { occupied: number; available: number; today: number }
}

export interface Dashboard {
  todayBookings: number
  ongoingNow: number
  pendingRequests: number
  occupancyToday: number
  occupancyWeek: number
  openTasks: number
  payments: PaymentSummary
  today: Booking[]
  latestRequests: BookingRequest[]
  roomsWeek: { roomId: ID; name: string; color: string; hours: number; percent: number }[] | null
  week: { date: string; count: number; revenue: number }[]
  byType: Partial<Record<BookingType, number>>
  topUnpaid: Booking[]
}

export interface ReportRow {
  key: string
  label: string
  bookings: number
  hours: number
  revenue: number
  paid: number
}

export interface Report {
  from: string
  to: string
  byMonth: ReportRow[]
  byRoom: ReportRow[]
  byType: ReportRow[]
  totals: ReportRow
  paymentsByMethod: ReportRow[]
}

export interface Notification {
  id: ID
  channel: string
  subject: string
  body: string
  status: string
  readAt: string | null
  createdAt: string
  /** In-app path of what the notification is about ("/admin/bookings?…"); empty when none. */
  link?: string
}

export interface AuditEntry {
  id: number
  actorId?: ID | null
  actorName: string | null
  entity: string
  entityId: ID | null
  action: string
  data: Record<string, unknown>
  createdAt: string
  mcpTokenId?: ID
  mcpTokenName?: string
}

export type MCPScope = 'read' | 'full'

export interface MCPToken {
  id: ID
  name: string
  userId: ID
  userName: string
  userRole: Role
  scope: MCPScope
  prefix: string
  allowedIps: string[]
  createdAt: string
  expiresAt: string | null
  lastUsedAt: string | null
  lastUsedIp: string | null
  revokedAt: string | null
}

export interface MCPTokenCreated extends MCPToken {
  token: string
}

export interface Attachment {
  id: ID
  entity: string
  entityId: ID
  filename: string
  contentType: string
  sizeBytes: number
  createdAt: string
}

export interface RoomAvailability {
  room: Room
  freeSlots: { start: string; end: string }[] | null
  windowFree: boolean | null
  estimatedCost: number | null
}

export interface NotificationSetting {
  key: string
  group: string
  label: string
  audience: string
  enabled: boolean
  leadDays?: number
}

export interface Organization {
  name: string
  shortName: string
  subtitle: string
  logoUrl: string
  markUrl: string
  brandColor: string
  phone: string
  email: string
  website: string
  address: string
  updatedAt: string
}

export interface PublicConfig {
  appName: string
  organization: Organization
  authMode: 'dev' | 'password'
  demoCodeRequired?: boolean
  passwordPolicy?: { minLength: number; maxBytes: number }
  timezone: string
  version: string
}

/** Occupied period in the coordinator availability calendar. */
export interface Block {
  id: string
  roomId: ID
  roomName: string
  buildingId: ID
  startsAt: string
  endsAt: string
  type: BookingType
  status: BookingStatus
  title: string
  coordinatorName: string | null
  mine: boolean
  request: boolean
  seriesId: ID | null
  cancelRequested: boolean
}
