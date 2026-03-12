// User types
export interface User {
  id: string
  email: string
  name: string
  avatar_url: string
  provider: string
  created_at: string
}

// Room types
export interface Room {
  id: string
  name: string
  description: string
  owner_id: string
  is_public: boolean
  created_at: string
  updated_at: string
}

export interface RoomMember {
  id: string
  room_id: string
  user_id: string
  role: 'owner' | 'editor' | 'viewer'
  joined_at: string
}

export interface Invitation {
  id: string
  room_id: string
  email: string
  inviter_id: string
  role: string
  token: string
  expires_at: string
}

// Document types
export interface Document {
  id: string
  room_id: string
  title: string
  content: string
  version: number
  created_at: string
  updated_at: string
}

export interface DocumentVersion {
  id: string
  document_id: string
  content: string
  version: number
  created_by: string
  created_at: string
}

// File types
export interface FileAttachment {
  id: string
  room_id: string
  name: string
  size: number
  mime_type: string
  store_path: string
  upload_by: string
  created_at: string
}

// Presence types
export interface PresenceInfo {
  user_id: string
  room_id: string
  name: string
  avatar: string
  cursor?: CursorPosition
  color: string
  last_seen: string
}

export interface CursorPosition {
  line: number
  column: number
}

// WebSocket message types
export interface WSMessage<T = unknown> {
  type: string
  room_id?: string
  payload?: T
}

export type WSMessageType =
  | 'sync_step1'
  | 'sync_step2'
  | 'sync_update'
  | 'awareness_update'
  | 'presence'
  | 'cursor'
  | 'join'
  | 'leave'
  | 'error'

// Auth types
export interface AuthTokens {
  token: string
  refresh_token: string
  user_id: string
}

export interface LoginRequest {
  email: string
  password: string
}

export interface RegisterRequest {
  email: string
  password: string
  name: string
}

// API response types
export interface ApiError {
  error: string
  code?: number
}

export interface ApiResponse<T> {
  data: T
  message?: string
}
