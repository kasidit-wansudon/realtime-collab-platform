export type Role = 'owner' | 'editor' | 'viewer'

export interface User {
  id: string
  email: string
  name: string
  created_at: string
  /** When the recovery code was made. null for accounts from before there were codes. */
  recovery_code_at: string | null
}

export interface Session {
  token: string
  refresh_token: string
  user: User
}

export interface Room {
  id: string
  name: string
  description: string
  owner_id: string
  is_public: boolean
  /** Role of the signed-in user. */
  role: Role
  /** False for visitors of a public room. */
  is_member: boolean
  created_at: string
  updated_at: string
}

export interface RoomMember {
  user_id: string
  name: string
  email: string
  role: Role
  joined_at: string
}

export interface Invite {
  token: string
  room_id: string
  role: Role
  expires_at: string
}

export interface Document {
  id: string
  room_id: string
  title: string
  created_at: string
}

export interface DocumentVersion {
  id: string
  document_id: string
  version: number
  content: string
  author_name: string
  created_at: string
}
