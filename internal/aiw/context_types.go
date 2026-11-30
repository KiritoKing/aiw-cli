package aiw

const contextVersion = 1

type contextData struct {
	State     contextState
	Assets    contextCollection[contextAsset]
	Decisions contextCollection[contextDecision]
}

type contextCollection[T any] struct {
	Version int `json:"version"`
	Items   []T `json:"items"`
}

type contextState struct {
	Version      int                     `json:"version"`
	ChangeBranch string                  `json:"change_branch"`
	Title        string                  `json:"title"`
	Goal         string                  `json:"goal"`
	Stage        string                  `json:"stage"`
	Focus        string                  `json:"focus"`
	UpdatedAt    string                  `json:"updated_at"`
	Requirements []contextItem           `json:"requirements"`
	OpenItems    []contextItem           `json:"open_items"`
	Repos        map[string]contextRepo  `json:"repos"`
	Topics       map[string]contextTopic `json:"topics,omitempty"`
}

type contextItem struct {
	ID        string `json:"id"`
	Title     string `json:"title"`
	Detail    string `json:"detail"`
	Status    string `json:"status"`
	Scope     string `json:"scope"`
	UpdatedAt string `json:"updated_at"`
}

type contextRepo struct {
	Status       string `json:"status"`
	External     bool   `json:"external"`
	Role         string `json:"role,omitempty"`
	Branch       string `json:"branch,omitempty"`
	TargetBranch string `json:"target_branch,omitempty"`
	Summary      string `json:"summary,omitempty"`
	MRURL        string `json:"mr_url,omitempty"`
	DevTaskURL   string `json:"dev_task_url,omitempty"`
	UpdatedAt    string `json:"updated_at"`
}

type contextAsset struct {
	ID        string   `json:"id"`
	Kind      string   `json:"kind"`
	Title     string   `json:"title"`
	URL       string   `json:"url"`
	Scope     string   `json:"scope"`
	Status    string   `json:"status"`
	Rev       string   `json:"rev"`
	Summary   string   `json:"summary"`
	Tags      []string `json:"tags"`
	UpdatedAt string   `json:"updated_at"`
}

type contextDecision struct {
	ID           string   `json:"id"`
	Date         string   `json:"date"`
	Status       string   `json:"status"`
	Title        string   `json:"title"`
	Decision     string   `json:"decision"`
	Rationale    string   `json:"rationale"`
	Scope        []string `json:"scope"`
	Supersedes   string   `json:"supersedes"`
	SupersededBy string   `json:"superseded_by"`
	SourceURLs   []string `json:"source_urls"`
	Durability   string   `json:"durability"`
	UpdatedAt    string   `json:"updated_at"`
}

type contextTopic struct {
	Slug      string `json:"slug"`
	Title     string `json:"title"`
	Summary   string `json:"summary"`
	UpdatedAt string `json:"updated_at"`
}

type contextEvent struct {
	TS      string `json:"ts"`
	Actor   string `json:"actor"`
	Harness string `json:"harness"`
	Kind    string `json:"kind"`
	Ref     string `json:"ref"`
	Summary string `json:"summary"`
}

var contextAssetKinds = []string{"doc", "work_item", "bits_task", "pipeline", "mr", "report", "env", "other"}
var contextRequirementStatuses = []string{"planned", "in_progress", "done", "blocked", "dropped"}
var contextOpenStatuses = []string{"open", "blocked", "resolved"}
var contextRepoStatuses = []string{"active", "ready", "blocked", "reference", "done"}
var contextDecisionStatuses = []string{"active", "superseded"}
var contextDurabilities = []string{"change_only", "long_term"}
