// Package protocol defines the sync API between server and client, and the
// reconcile rule both sides apply to an incoming index entry.
//
// Endpoints (all under /api/v1, Bearer token, client device ID in X-Fdsync-Device):
//
//	GET  /folders                          → []Folder
//	GET  /folders/{id}                     → Folder
//	GET  /folders/{id}/index?since=N       → IndexPage (in-scope entries changed after N)
//	GET  /folders/{id}/wait?since=N&rules=H → WaitResult (long poll until the index passes N or the rules change)
//	POST /folders/{id}/push                → PushResult (client's changed entries)
//	PUT  /folders/{id}/content?path=&hash= ← file body the server asked for (PushResult.Need)
//	GET  /folders/{id}/content?path=&hash= → file body
//	GET  /folders/{id}/conflicts           → []Conflict
//	POST /folders/{id}/conflicts/resolve   ← ResolveRequest
//	PUT  /folders/{id}/rules               ← RulesRequest
//	POST /folders/{id}/tree                ← TreeReport (gzip): the client's whole folder, metadata only
//	POST /hello                            ← Hello (who the client is, its bindings)
//	GET  /requests?wait=30                 → []Request (long poll: things the server needs from this client)
//	PUT  /requests/{rid}                   ← the answer (file content, or empty with X-Fdsync-Error)
//	GET  /clipboard                        → ClipboardList (captured Windows clipboard images, newest first)
//	GET  /clipboard/{id}                   → image/png body (marks item read by WSL)
//	POST /clipboard                        ← image body from WSL (copies to Windows clipboard + notifies)
//	POST /clipboard/text                   ← ClipboardTextRequest from WSL (copies text to Windows clipboard)
//	GET  /notes                            → NoteList (sticky notes the user didn't make private; no content)
//	GET  /notes/{id}                       → Note with content (a group: with its items)
//	GET  /notes/{id}/images/{img}          → image/png body
//	POST /notes                            ← NoteCreate (JSON), or multipart: "note" = NoteCreate, "image" = files
//	PATCH /notes/{id}                      ← NoteUpdate (own notes and notes the user assigned)
//	POST /notes/{id}/images                ← image body (appended to an image note)
//	DELETE /notes/{id}                     (own notes only)
//	POST /notify                           ← NotifyRequest (desktop toast & host notification)
package protocol

import (
	"crypto/sha256"
	"encoding/base64"
	"time"

	"fdsync/internal/fsx"
	"fdsync/internal/index"
	"fdsync/internal/scan"
	"fdsync/internal/vv"
)

const (
	APIPrefix    = "/api/v1"
	HeaderDevice = "X-Fdsync-Device"
	HeaderHash   = "X-Fdsync-Hash"
	PageSize     = 2000
)

type Folder struct {
	ID        string   `json:"id"`
	Rules     []string `json:"rules"`
	Excluded  []string `json:"excluded"`  // out of scope whatever the rules say (manual and auto exclusions)
	RulesHash string   `json:"rulesHash"` // changes whenever the scope (rules or exclusions) changes
	Seq       uint64   `json:"seq"`
}

type IndexPage struct {
	Entries []index.Entry `json:"entries"`
	Next    uint64        `json:"next"` // cursor for the next request
	More    bool          `json:"more"`
}

type WaitResult struct {
	Seq       uint64 `json:"seq"`
	RulesHash string `json:"rulesHash"`
	// Nudge changes whenever the server wants clients to run a round even
	// though the index didn't move (e.g. a resolved conflict needs an upload).
	Nudge uint64 `json:"nudge"`
}

type PushRequest struct {
	Entries  []index.Entry `json:"entries"`
	TreeHash string        `json:"treeHash"` // of the client's latest TreeReport
	Pulled   uint64        `json:"pulled"`   // the client's cursor: it has every server change up to here
}

type Need struct {
	Path string `json:"path"`
	Hash string `json:"hash"`
	// Source is the client's path to read from when it differs from Path
	// ("keep both": the client's version is saved under a new name).
	Source string `json:"source,omitempty"`
	// Delta: the server has an old version with blocks; send only these
	// blocks (PUT with X-Fdsync-Blocks), the rest it copies locally.
	Delta   bool  `json:"delta,omitempty"`
	Missing []int `json:"missing,omitempty"`
}

// HeaderBlocks lists the blocks in a delta upload ("0-4,9").
const HeaderBlocks = "X-Fdsync-Blocks"

type Rejected struct {
	Path   string `json:"path"`
	Reason string `json:"reason"` // out-of-scope | case-collision | why the path is invalid
	Other  string `json:"other,omitempty"`
}

// ReasonCaseCollision: Windows already has this path in another case. The
// client keeps offering the entry, so it syncs once the other one is gone.
const ReasonCaseCollision = "case-collision"

type PushResult struct {
	Need      []Need     `json:"need,omitempty"`      // upload these files' content
	Conflicts []string   `json:"conflicts,omitempty"` // paths now waiting for the admin
	Rejected  []Rejected `json:"rejected,omitempty"`  // ignored: out of scope or invalid
	WantTree  bool       `json:"wantTree,omitempty"`  // send a TreeReport (server lacks the one with TreeHash)
}

// TreeReport is a client's whole bound folder as metadata, so the panel can
// show items outside the scope. No content.
type TreeReport struct {
	Hash     string          `json:"hash"`
	Items    []scan.Item     `json:"items"`
	Excluded []scan.Excluded `json:"excluded"`
}

// Hello tells the server who the client is. Sent at start and every round.
type Hello struct {
	Name        string         `json:"name"`                  // hostname
	Distro      string         `json:"distro"`                // e.g. "Ubuntu 24.04.1 LTS"
	WSLInstance string         `json:"wslInstance,omitempty"` // $WSL_DISTRO_NAME, e.g. "Ubuntu-24.04"
	Version     string         `json:"version"`
	NetworkMode string         `json:"networkMode"`        // WSL networking: nat | mirrored | bridged
	Warnings    []string       `json:"warnings,omitempty"` // e.g. "watch-limit"
	Bindings    []HelloBinding `json:"bindings"`
	Git         *GitStatus     `json:"git,omitempty"`  // fdsync git / gh on this client (older clients: nil)
	Caps        []string       `json:"caps,omitempty"` // requests this client takes beyond the basics, e.g. CapUpgrade
}

type HelloBinding struct {
	Folder string `json:"folder"`
	Root   string `json:"root"`
}

// GitStatus is what the panel shows about a client's `fdsync git` and
// `fdsync gh`: which projects keep their git data outside the project
// folder, and whether gh is installed and signed in. Never a token.
type GitStatus struct {
	Repos []GitRepo `json:"repos"`
	GH    GHStatus  `json:"gh"`
}

// GitRepo is a project whose `.git` fdsync keeps outside the folder.
type GitRepo struct {
	Path   string    `json:"path"`             // the project folder (work tree)
	Since  time.Time `json:"since"`            // when it was taken over
	NoRepo bool      `json:"noRepo,omitempty"` // dropped: no repository until `fdsync repo attach`
}

// GitInfo answers ReqGitInfo: one taken-over project's repository, read on
// demand for the panel. Remote URLs never carry credentials.
type GitInfo struct {
	Path     string      `json:"path"`
	NoRepo   bool        `json:"noRepo,omitempty"`
	Branch   string      `json:"branch,omitempty"` // "" when detached or without commits
	Head     string      `json:"head,omitempty"`   // full commit hash
	Upstream string      `json:"upstream,omitempty"`
	Ahead    int         `json:"ahead"`
	Behind   int         `json:"behind"`
	Changed  int         `json:"changed"` // paths with uncommitted changes (incl. untracked)
	Remotes  []GitRemote `json:"remotes"`
	Commits  []GitCommit `json:"commits"` // newest first, at most GitInfoCommits
}

// GitInfoCommits is how many commits a GitInfo lists.
const GitInfoCommits = 50

type GitRemote struct {
	Name string `json:"name"`
	URL  string `json:"url"`
}

type GitCommit struct {
	Hash    string    `json:"hash"`
	Author  string    `json:"author"`
	Date    time.Time `json:"date"`
	Subject string    `json:"subject"`
	Refs    string    `json:"refs,omitempty"` // e.g. "HEAD -> main, origin/main"
}

// GitDropRequest asks the admin to approve `fdsync repo drop`: deleting a
// project's git history. Nothing is deleted before the panel approves.
//
//	POST /git/drops        ← GitDropRequest → GitDropTicket
//	GET  /git/drops/{id}?wait=30 → GitDropTicket (state changes or the wait ends)
type GitDropRequest struct {
	Path    string `json:"path"`
	Managed bool   `json:"managed"`          // false: a plain .git, taken over before it goes
	Branch  string `json:"branch,omitempty"` // what is about to be lost, for the admin
	Commits int    `json:"commits"`
	Bytes   int64  `json:"bytes"`
}

// GitDropTicket is the state of a GitDropRequest.
type GitDropTicket struct {
	ID      string    `json:"id"`
	Code    string    `json:"code"`  // shown on both sides, so the admin approves the right one
	State   string    `json:"state"` // pending | approved | denied | expired
	Expires time.Time `json:"expiresAt"`
}

// SyncPathResult answers the daemon's local POST /sync?path=: the bindings
// that contain the path and ran a round, and their errors joined (if any).
type SyncPathResult struct {
	Folders []string `json:"folders"`
	Error   string   `json:"error,omitempty"`
}

// GHStatus describes the gh that `fdsync gh` runs.
type GHStatus struct {
	Installed bool        `json:"installed"`
	Version   string      `json:"version,omitempty"`
	Accounts  []GHAccount `json:"accounts,omitempty"`
}

// GHAccount is a signed-in gh account (host and user name only).
type GHAccount struct {
	Host string `json:"host"`
	User string `json:"user"`
}

// Request is something the server (on behalf of the panel) asks a client to do.
type Request struct {
	ID      string `json:"id"`
	Kind    string `json:"kind"` // read | delete | list | bind | trash | restore | trash-empty | ...
	Folder  string `json:"folder,omitempty"`
	Path    string `json:"path"`              // read/delete: relative to the binding; list/bind: absolute local path
	Limit   int64  `json:"limit,omitempty"`   // read: at most this many bytes
	Offset  int64  `json:"offset,omitempty"`  // read: starting here
	Trash   string `json:"trash,omitempty"`   // read/restore: a kept version (fsx.TrashItem.ID) instead of the file
	Version string `json:"version,omitempty"` // upgrade: the release to install
}

// CapUpgrade in Hello.Caps: the daemon upgrades itself when the panel asks.
const CapUpgrade = "upgrade"

// CapTrashEmpty in Hello.Caps: the client empties its trash (ReqTrashEmpty).
const CapTrashEmpty = "trash-empty"

// TrashEmptied answers ReqTrashEmpty: what went from the client's trash.
type TrashEmptied struct {
	Files int   `json:"files"`
	Bytes int64 `json:"bytes"` // as held on disk
}

// UpgradeResult answers ReqUpgrade; the daemon restarts right after it.
type UpgradeResult struct {
	From string `json:"from"`
	To   string `json:"to"`
}

// TrashList answers a trash request: one folder's kept versions on the client.
type TrashList struct {
	Folder string          `json:"folder"`
	Items  []fsx.TrashItem `json:"items"`
}

// ListResult answers a list request: the folders inside one local folder.
type ListResult struct {
	Path  string   `json:"path"`
	Home  string   `json:"home"`  // where browsing starts (the allowed root)
	Dirs  []string `json:"dirs"`  // sub-folder names
	Files int      `json:"files"` // how many other entries there are
}

const (
	ReqRead       = "read"
	ReqDelete     = "delete"
	ReqList       = "list"  // the panel browses the client's folders to create a binding
	ReqMkdir      = "mkdir" // create a folder (Path) while picking a binding's local folder
	ReqBind       = "bind"
	ReqUnbind     = "unbind"      // stop syncing Folder on this client (files stay)
	ReqTrash      = "trash"       // list the kept versions of every binding
	ReqRestore    = "restore"     // put a kept version back
	ReqTrashEmpty = "trash-empty" // delete every kept version of every binding → TrashEmptied (CapTrashEmpty)
	ReqGitInfo    = "gitinfo"     // a taken-over project's repository (Path: its folder) → GitInfo
	ReqUpgrade    = "upgrade"     // install release Version over the daemon, then restart it → UpgradeResult
	// HeaderError carries a client's failure to answer a Request.
	HeaderError = "X-Fdsync-Error"
	// HeaderSize is a file's full size when a read was cut at Limit.
	HeaderSize = "X-Fdsync-Size"
)

// Conflict is a path both sides changed independently. Each side keeps its
// own version on disk until the admin decides.
type Conflict struct {
	Path     string      `json:"path"`
	Device   string      `json:"device"` // the client involved
	Kind     string      `json:"kind"`   // concurrent-edit | edit-delete
	Server   index.Entry `json:"server"`
	Client   index.Entry `json:"client"`
	Detected time.Time   `json:"detected"`
}

// Resolution choices.
const (
	UseWindows = "windows"
	UseClient  = "client"
	KeepBoth   = "both" // Windows version stays; the client's is saved as name.wsl-<client>.ext
)

type ResolveRequest struct {
	Path string `json:"path"`
	Use  string `json:"use"`
}

type RulesRequest struct {
	Rules []string `json:"rules"`
}

type Error struct {
	Error string `json:"error"`
}

// Action is what to do with a remote entry.
type Action int

const (
	ActNone     Action = iota // local is the same or newer
	ActApply                  // remote is newer: take it
	ActMerge                  // changed on both sides, but to the same content: merge versions
	ActConflict               // changed on both sides differently: ask the admin
)

// Decide compares the local entry (nil if unknown) with a remote one.
func Decide(local, remote *index.Entry) Action {
	if local == nil {
		return ActApply
	}
	switch local.Version.Compare(remote.Version) {
	case vv.Equal, vv.Greater:
		return ActNone
	case vv.Lesser:
		return ActApply
	}
	if local.SameContent(remote) {
		return ActMerge
	}
	return ActConflict
}

// ConflictKind names a conflict for the panel.
func ConflictKind(local, remote *index.Entry) string {
	if local.Deleted != remote.Deleted {
		return "edit-delete"
	}
	return "concurrent-edit"
}

// ---------------------------------------------------------------- pairing (RFC 8628)
//
//	POST /pair/start   ← PairStart       → PairStarted
//	POST /pair/token   ← PairPoll        → Tokens, or {"error": "authorization_pending" | "access_denied" | "expired_token"}
//	POST /token        ← RefreshRequest  → Tokens (the refresh token rotates)

type PairStart struct {
	Device   string `json:"device"`
	Hostname string `json:"hostname"`
	Distro   string `json:"distro"`
}

type PairStarted struct {
	DeviceCode      string `json:"deviceCode"` // secret; the client polls with it
	UserCode        string `json:"userCode"`   // the admin types or checks this in the panel
	VerificationURI string `json:"verificationUri"`
	ExpiresIn       int    `json:"expiresIn"` // seconds
	Interval        int    `json:"interval"`  // seconds between polls
}

type PairPoll struct {
	DeviceCode string `json:"deviceCode"`
}

type RefreshRequest struct {
	RefreshToken string `json:"refreshToken"`
}

type Tokens struct {
	AccessToken  string `json:"accessToken"`
	RefreshToken string `json:"refreshToken"`
	ExpiresIn    int    `json:"expiresIn"`
	Device       string `json:"device"`
	Name         string `json:"name"` // the connection name the admin chose
}

// Fingerprint is how clients pin the server's certificate (like SSH):
// "SHA256:" + base64 of the SHA-256 of the certificate (DER).
func Fingerprint(der []byte) string {
	h := sha256.Sum256(der)
	return "SHA256:" + base64.RawStdEncoding.EncodeToString(h[:])
}

// ---------------------------------------------------------------- clipboard

// ClipboardItem is metadata for one PNG image held in the server's in-memory
// clipboard pool.
type ClipboardItem struct {
	ID             string     `json:"id"`
	CapturedAt     time.Time  `json:"capturedAt"`
	LastReadAt     *time.Time `json:"lastReadAt,omitempty"`
	Width          int        `json:"width"`
	Height         int        `json:"height"`
	OriginalWidth  int        `json:"originalWidth,omitempty"`
	OriginalHeight int        `json:"originalHeight,omitempty"`
	Size           int64      `json:"size"`
	Hash           string     `json:"hash"`
	Selected       bool       `json:"selected"`
	Source         string     `json:"source"` // clipboard | upload | wsl
	Note           string     `json:"note,omitempty"`
}

// ClipboardList is the server's current clipboard image pool, newest first.
type ClipboardList struct {
	Paused       bool            `json:"paused"`
	Compress     bool            `json:"compress"`
	AutoUnselect bool            `json:"autoUnselect"`
	MaxEdge      int             `json:"maxEdge"`
	Max          int             `json:"max"`
	Items        []ClipboardItem `json:"items"`
}

// ClipboardTextRequest sends plain UTF-8 text from WSL to the Windows clipboard.
type ClipboardTextRequest struct {
	Text string `json:"text"`
}

// ---------------------------------------------------------------- sticky notes

// Note kinds.
const (
	NoteText   = "text"   // text, viewed as plain text, Markdown or HTML
	NoteImages = "images" // one or more images, no text
	NoteGroup  = "group"  // a window with several notes (one level: no groups in groups)
)

// Views of a text note.
const (
	NoteViewPlain    = "plain"
	NoteViewMarkdown = "markdown"
	NoteViewHTML     = "html"
)

// Note scopes: global notes are visible to all paired WSL instances; instance
// notes are isolated to a single OwnerDevice.
const (
	NoteScopeGlobal   = "global"
	NoteScopeInstance = "instance"
)

// Note is a sticky note on the Windows desktop.
type Note struct {
	ID     string `json:"id"`
	Kind   string `json:"kind"`
	Title  string `json:"title,omitempty"`
	View   string `json:"view,omitempty"`   // text notes: plain | markdown | html
	Text   string `json:"text,omitempty"`   // text notes; left out of lists
	Parent string `json:"parent,omitempty"` // the group it is in
	// Scope: "global" (default / legacy) or "instance" (isolated to OwnerDevice).
	Scope       string `json:"scope,omitempty"`
	OwnerDevice string `json:"ownerDevice,omitempty"`
	// Children are a group's notes, in tab order.
	Children []string    `json:"children,omitempty"`
	Images   []NoteImage `json:"images,omitempty"`
	// Private notes are hidden from clients (the eye button).
	Private bool `json:"private,omitempty"`
	// Assigned notes may be written by clients (the "assign" button).
	Assigned bool `json:"assigned,omitempty"`
	// Origin: "windows", or "wsl:<device>" for a note a client created.
	Origin     string    `json:"origin"`
	OriginName string    `json:"originName,omitempty"` // the connection's name
	Created    time.Time `json:"created"`
	Updated    time.Time `json:"updated"`
	Rev        uint64    `json:"rev"`               // changes on every edit
	Size       int       `json:"size"`              // bytes of text, or of all images
	Preview    string    `json:"preview,omitempty"` // lists: the start of the text
	// Writable: this client may change the note (own or assigned); set in client responses.
	Writable bool `json:"writable,omitempty"`
	// Open: the note's window is shown on the desktop (a note in a group:
	// its group's window); set in client responses. Nil from servers
	// before 2.0.4, which don't say.
	Open *bool `json:"open,omitempty"`
	// Items are a group's notes with their content (GET /notes/{id} of a group).
	Items []Note `json:"items,omitempty"`
}

// NoteImage is one image of an image note (stored as PNG).
type NoteImage struct {
	ID     string `json:"id"`
	Width  int    `json:"width"`
	Height int    `json:"height"`
	Size   int    `json:"size"`
}

// NoteList is what a client may see: notes and groups, without content.
type NoteList struct {
	Notes []Note `json:"notes"`
}

// NoteCreate makes a note. Kind defaults to text, or to images when images
// are sent along.
type NoteCreate struct {
	Kind        string `json:"kind,omitempty"`
	Title       string `json:"title,omitempty"`
	View        string `json:"view,omitempty"`
	Text        string `json:"text,omitempty"`
	Parent      string `json:"parent,omitempty"`      // add to this group
	Scope       string `json:"scope,omitempty"`       // global | instance
	OwnerDevice string `json:"ownerDevice,omitempty"` // panel/host only: owner device for instance scope
}

// NoteUpdate changes a note; nil fields stay as they are. Append adds text
// at the end (after a newline when the text doesn't end with one). With Rev
// set, the change fails with 409 when the note changed since.
type NoteUpdate struct {
	Title  *string `json:"title,omitempty"`
	View   *string `json:"view,omitempty"`
	Text   *string `json:"text,omitempty"`
	Append *string `json:"append,omitempty"`
	Rev    uint64  `json:"rev,omitempty"`
}

// ---------------------------------------------------------------- notifications

// NotifyRequest sends a desktop & host notification from a WSL client.
type NotifyRequest struct {
	Title string `json:"title,omitempty"`
	Body  string `json:"body"`
	Level string `json:"level,omitempty"` // info | success | warn | error
}
