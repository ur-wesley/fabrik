/** Domain types of the Ideas map. Mirrors `cli/internal/ideas/types.go`. */

export type IdeaTagSource = 'user' | 'ai';
export type IdeaLinkState = 'own' | 'suggested';
export type IdeaRelation = '' | 'builds_on' | 'same_problem' | 'contradicts';
export type IdeaAIStatus = 'pending' | 'done' | 'failed';
export type IdeaPromotedKind = '' | 'task' | 'thought';

export interface IdeaTag {
  readonly name: string;
  readonly source: IdeaTagSource;
}

export interface Idea {
  readonly id: string;
  readonly sheet_id: string;
  readonly position: number;
  readonly body: string;
  readonly label: string;
  readonly question: string;
  readonly promoted_kind: IdeaPromotedKind;
  readonly promoted_ref: string;
  readonly ai_status: IdeaAIStatus;
  /** Provider and model that answered last for this idea; empty before that. */
  readonly ai_provider: string;
  readonly ai_model: string;
  readonly visited_at: string;
  readonly created_at: string;
  readonly updated_at: string;
  readonly x: number | null;
  readonly y: number | null;
  readonly tags: readonly IdeaTag[];
  readonly revision: number;
  readonly private: boolean;
  readonly pinned: boolean;
}

/** Undirected connection; `a_id < b_id`. */
export interface IdeaLink {
  readonly a_id: string;
  readonly b_id: string;
  readonly state: IdeaLinkState;
  readonly relation: IdeaRelation;
  readonly reason: string;
}

export interface IdeaSnapshot {
  readonly ideas: readonly Idea[];
  readonly links: readonly IdeaLink[];
}

export interface IdeaParagraph {
  readonly body: string;
  readonly private: boolean;
}

export interface SaveIdeaSheetInput {
  /** Empty creates a new sheet. */
  readonly sheet_id: string;
  readonly base_revision: number;
  readonly paragraphs: readonly IdeaParagraph[];
}

export interface IdeaSheet {
  readonly id: string;
  readonly revision: number;
  readonly ideas: readonly Idea[];
}

export interface IdeaPosition {
  readonly id: string;
  readonly x: number;
  readonly y: number;
  readonly pinned: boolean;
}

export interface IdeaSettings {
  readonly ai_enabled: boolean;
  readonly notice_seen: boolean;
  readonly provider: string;
  readonly model: string;
  readonly daily_limit: number;
  /** Offer questions and directions as soon as an idea is selected. */
  readonly auto_nudges: boolean;
}

/** A new paragraph to start right after the focused idea. */
export interface IdeaContinuation {
  /** Text to take over; empty to write an own answer. */
  readonly text: string;
  /** The question being answered, kept in view while writing. */
  readonly question: string;
}

/** Questions and directions that help to continue one idea. */
export interface IdeaNudges {
  readonly questions: readonly string[];
  readonly directions: readonly string[];
  readonly provider: string;
  readonly model: string;
  /** Why nothing new came back; empty on success. */
  readonly problem: string;
}

/** What the settings page shows: choices plus the live state of the background runner. */
export interface IdeaAIStatusView {
  readonly settings: IdeaSettings;
  /** Provider that would receive text right now, after resolving defaults. */
  readonly resolved_provider: string;
  readonly resolved_model: string;
  /** Empty when AI can run; otherwise a sentence saying why it cannot. */
  readonly unavailable_reason: string;
  readonly runs_today: number;
  readonly last_error: string;
}

/** Result of saving a sheet. `conflict` means the save was based on an outdated revision. */
export type IdeaSaveOutcome =
  | { readonly kind: 'saved'; readonly sheet: IdeaSheet }
  | { readonly kind: 'conflict' }
  | { readonly kind: 'failed' };
