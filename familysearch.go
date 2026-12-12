package arbaso

// FamilySearch integration: download a family tree from FamilySearch and
// turn it into the Gedcom model used by the rest of this library. This is
// a port of the python "getmyancestors" project's login/request flow.

import (
	"bufio"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/cookiejar"
	"net/url"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"
)

// fsFetchConcurrency is the number of concurrent HTTP requests used by
// the parallelized bulk downloads (FetchPortraits, AddSources). Kept
// modest to stay friendly to the FamilySearch API.
const fsFetchConcurrency = 6

const (
	fsDefaultClientID    = "a02j000000KTRjpAAH"
	fsDefaultRedirectURI = "https://misbach.github.io/fs-auth/index_raw.html"
	fsUserAgent          = "Mozilla/5.0 (X11; Linux x86_64; rv:126.0) Gecko/20100101 Firefox/126.0"

	// fsMinRequestInterval is the minimum spacing enforced (session-wide,
	// across all concurrent callers - see FSSession.throttle) between the
	// start of any two outgoing requests, to stay under FamilySearch's
	// rate limit even when fsFetchConcurrency callers are all trying to
	// fire requests at once.
	fsMinRequestInterval = 150 * time.Millisecond
	// fsMaxRetries is how many times a request that got a 429 ("Too Many
	// Requests") is retried (honoring the Retry-After header, or falling
	// back to an increasing delay when it's absent) before giving up.
	fsMaxRetries = 6
)

// FSSession is a minimal FamilySearch OAuth2 + REST client, based on the
// login/request flow of the python "getmyancestors" project.
type FSSession struct {
	client      *http.Client
	username    string
	password    string
	clientID    string
	redirectURI string
	verbose     bool
	timeout     time.Duration

	Fid         string
	Lang        string
	DisplayName string

	// rateMu/nextAllowed implement a simple session-wide rate limiter
	// (see throttle): with multiple goroutines issuing requests
	// concurrently (see fsFetchConcurrency in FetchPortraits/AddSources/
	// AddSpouses), this is what actually spaces them out instead of
	// letting them all hit the API at once.
	rateMu      sync.Mutex
	nextAllowed time.Time

	// loginMu serializes re-logins triggered by 401 responses. With
	// fsFetchConcurrency goroutines sharing one session, several of them
	// can see a 401 (eg. an expired token) at roughly the same time; if
	// each one called login() on its own, they'd race on the shared
	// http.Client cookie jar/accessToken, and - since the 401 branch used
	// to retry unconditionally with no cap - a session stuck in a bad
	// state could retry forever, which looks like a hang. reLogin fixes
	// both problems: only one goroutine actually logs in for any given
	// stale token (the rest just reuse the fresh one once they get the
	// lock), and GetURL/GetPortrait now cap 401 retries at fsMaxRetries.
	loginMu sync.Mutex

	// tokenMu guards accessToken, which is read (for the Authorization
	// header) and written (on login/re-login) from multiple concurrent
	// goroutines once fsFetchConcurrency > 1.
	tokenMu     sync.RWMutex
	accessToken string

	// concurrency/minRequestInterval override the fsFetchConcurrency/
	// fsMinRequestInterval defaults when set via SetConcurrency/
	// SetMinRequestInterval (0 means "use the default").
	concurrency        int
	minRequestInterval time.Duration
}

// token returns the current access token (safe for concurrent use).
func (s *FSSession) token() string {
	s.tokenMu.RLock()
	defer s.tokenMu.RUnlock()
	return s.accessToken
}

// setToken updates the current access token (safe for concurrent use).
func (s *FSSession) setToken(v string) {
	s.tokenMu.Lock()
	s.accessToken = v
	s.tokenMu.Unlock()
}

// SetConcurrency overrides the number of concurrent HTTP requests used by
// the parallelized bulk downloads (FetchPortraits, AddSources, AddSpouses,
// AddNotes). n<=0 is ignored (the fsFetchConcurrency default stays in
// effect). Call this right after NewFSSession, before any of those bulk
// operations.
func (s *FSSession) SetConcurrency(n int) {
	if n > 0 {
		s.concurrency = n
	}
}

// concurrencyVal returns the effective concurrency (the fsFetchConcurrency
// default unless overridden via SetConcurrency).
func (s *FSSession) concurrencyVal() int {
	if s.concurrency > 0 {
		return s.concurrency
	}
	return fsFetchConcurrency
}

// SetMinRequestInterval overrides the minimum spacing enforced (see
// throttle) between the start of any two outgoing requests. d<=0 is
// ignored (the fsMinRequestInterval default stays in effect). Call this
// right after NewFSSession, before any bulk operations.
func (s *FSSession) SetMinRequestInterval(d time.Duration) {
	if d > 0 {
		s.minRequestInterval = d
	}
}

// minRequestIntervalVal returns the effective minimum request spacing
// (the fsMinRequestInterval default unless overridden via
// SetMinRequestInterval).
func (s *FSSession) minRequestIntervalVal() time.Duration {
	if s.minRequestInterval > 0 {
		return s.minRequestInterval
	}
	return fsMinRequestInterval
}

// NewFSSession logs in to FamilySearch using username/password and returns
// an authenticated session. clientID and redirectURI may be empty to use
// the built-in defaults.
func NewFSSession(username, password, clientID, redirectURI string, verbose bool, timeout time.Duration) (s *FSSession, err error) {
	jar, e := cookiejar.New(nil)
	if e != nil {
		err = e
		return
	}
	if clientID == "" {
		clientID = fsDefaultClientID
	}
	if redirectURI == "" {
		redirectURI = fsDefaultRedirectURI
	}
	s = &FSSession{
		// A shared client (with a shared Transport) reuses/keeps-alive
		// its underlying TCP+TLS connections across requests instead of
		// renegotiating one per call; MaxIdleConnsPerHost is raised above
		// its default of 2 so the parallel downloads below (see
		// fsFetchConcurrency) can actually reuse that many connections
		// at once instead of serializing on a tiny idle pool.
		client: &http.Client{
			Jar:     jar,
			Timeout: timeout,
			Transport: &http.Transport{
				MaxIdleConns:        fsFetchConcurrency * 2,
				MaxIdleConnsPerHost: fsFetchConcurrency * 2,
				IdleConnTimeout:     90 * time.Second,
			},
		},
		username:    username,
		password:    password,
		clientID:    clientID,
		redirectURI: redirectURI,
		verbose:     verbose,
		timeout:     timeout,
	}
	err = s.login()
	if err != nil {
		return
	}
	err = s.setCurrent()
	return
}

func (s *FSSession) logf(format string, a ...interface{}) {
	if s.verbose {
		fmt.Printf("[fs] "+format+"\n", a...)
	}
}

// throttle blocks, if needed, so that no two requests (across however
// many concurrent callers - see fsFetchConcurrency) start less than
// fsMinRequestInterval apart. This is what actually keeps the parallel
// bulk downloads (FetchPortraits/AddSources/AddSpouses) from hammering
// the API all at once and triggering 429 ("Too Many Requests") in the
// first place, rather than only reacting to 429s after the fact (see
// retryDelay/the 429 handling in GetURL/GetPortrait).
func (s *FSSession) throttle() {
	s.rateMu.Lock()
	now := time.Now()
	wait := s.nextAllowed.Sub(now)
	if wait < 0 {
		wait = 0
	}
	s.nextAllowed = now.Add(wait).Add(s.minRequestIntervalVal())
	s.rateMu.Unlock()
	if wait > 0 {
		time.Sleep(wait)
	}
}

// reLogin re-authenticates after a 401, coalescing concurrent callers: if
// the session's accessToken has already changed since staleToken was read
// (ie. another goroutine already re-logged in), it does nothing and lets
// the caller retry with the already-fresh token instead of logging in
// again.
func (s *FSSession) reLogin(staleToken string) error {
	s.loginMu.Lock()
	defer s.loginMu.Unlock()
	if s.token() != staleToken {
		return nil
	}
	return s.login()
}

// retryDelay returns how long to wait before retrying a request that
// got a 429 response, honoring the Retry-After header (either as a
// number of seconds, or an HTTP-date) when present, and otherwise
// falling back to a simple exponential backoff based on attempt
// (0-based).
func retryDelay(resp *http.Response, attempt int) time.Duration {
	if ra := resp.Header.Get("Retry-After"); ra != "" {
		if secs, err := strconv.Atoi(ra); err == nil {
			return time.Duration(secs) * time.Second
		}
		if t, err := http.ParseTime(ra); err == nil {
			if d := time.Until(t); d > 0 {
				return d
			}
		}
	}
	d := fsMinRequestInterval * time.Duration(1<<uint(attempt))
	if max := 30 * time.Second; d > max {
		d = max
	}
	return d
}

func (s *FSSession) newRequest(method, u string, body io.Reader) (*http.Request, error) {
	req, err := http.NewRequest(method, u, body)
	if err != nil {
		return nil, err
	}
	req.Header.Set("User-Agent", fsUserAgent)
	return req, nil
}

func (s *FSSession) cookie(rawurl, name string) string {
	u, err := url.Parse(rawurl)
	if err != nil {
		return ""
	}
	for _, c := range s.client.Jar.Cookies(u) {
		if c.Name == name {
			return c.Value
		}
	}
	return ""
}

func (s *FSSession) login() (err error) {
	// 1. Load login page to get XSRF-TOKEN cookie.
	loginPage := "https://www.familysearch.org/auth/familysearch/login"
	s.logf("GET %s", loginPage)
	req, err := s.newRequest("GET", loginPage, nil)
	if err != nil {
		return
	}
	resp, err := s.client.Do(req)
	if err != nil {
		return
	}
	resp.Body.Close()

	xsrf := s.cookie(resp.Request.URL.String(), "XSRF-TOKEN")
	if xsrf == "" {
		for _, d := range []string{
			"https://www.familysearch.org/",
			"https://ident.familysearch.org/",
			"https://familysearch.org/",
		} {
			if v := s.cookie(d, "XSRF-TOKEN"); v != "" {
				xsrf = v
				break
			}
		}
	}
	if xsrf == "" {
		err = fmt.Errorf("familysearch: could not retrieve XSRF-TOKEN cookie")
		return
	}

	// 2. Post credentials.
	identURL := "https://ident.familysearch.org/login"
	form := url.Values{
		"_csrf":    {xsrf},
		"username": {s.username},
		"password": {s.password},
	}
	s.logf("POST %s", identURL)
	req, err = s.newRequest("POST", identURL, strings.NewReader(form.Encode()))
	if err != nil {
		return
	}
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	resp, err = s.client.Do(req)
	if err != nil {
		return
	}
	io.Copy(io.Discard, resp.Body)
	resp.Body.Close()
	if resp.StatusCode >= 400 {
		err = fmt.Errorf("familysearch: login failed with status %s", resp.Status)
		return
	}

	// 3. Get an authorization code.
	authURL := "https://ident.familysearch.org/cis-web/oauth2/v3/authorization"
	q := url.Values{
		"response_type": {"code"},
		"scope":         {"openid profile email qualifies_for_affiliate_account country"},
		"client_id":     {s.clientID},
		"redirect_uri":  {s.redirectURI},
		"username":      {s.username},
	}
	s.logf("GET %s", authURL)
	req, err = s.newRequest("GET", authURL+"?"+q.Encode(), nil)
	if err != nil {
		return
	}
	resp, err = s.client.Do(req)
	if err != nil {
		return
	}
	io.Copy(io.Discard, resp.Body)
	resp.Body.Close()

	finalURL := resp.Request.URL
	code := finalURL.Query().Get("code")
	if code == "" {
		err = fmt.Errorf(
			"familysearch: could not obtain authorization code, please log in manually at %s",
			finalURL.String(),
		)
		return
	}

	// 4. Exchange code for an access token.
	tokenURL := "https://ident.familysearch.org/cis-web/oauth2/v3/token"
	form = url.Values{
		"grant_type":   {"authorization_code"},
		"client_id":    {s.clientID},
		"code":         {code},
		"redirect_uri": {s.redirectURI},
	}
	s.logf("POST %s", tokenURL)
	req, err = s.newRequest("POST", tokenURL, strings.NewReader(form.Encode()))
	if err != nil {
		return
	}
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	resp, err = s.client.Do(req)
	if err != nil {
		return
	}
	defer resp.Body.Close()
	var data struct {
		AccessToken string `json:"access_token"`
	}
	if e := json.NewDecoder(resp.Body).Decode(&data); e != nil {
		err = fmt.Errorf("familysearch: invalid token response: %w", e)
		return
	}
	if data.AccessToken == "" {
		err = fmt.Errorf("familysearch: no access_token in response")
		return
	}
	s.setToken(data.AccessToken)
	return
}

// GetPortrait downloads the portrait image bytes for the individual fid
// from FamilySearch (/platform/tree/persons/{fid}/portrait), following
// redirects automatically (the endpoint normally replies with a redirect
// to the actual image URL). Returns (nil, nil) if the person has no
// portrait (404/204/410). Automatically throttles (see
// FSSession.throttle) and retries on 429 ("Too Many Requests", see
// retryDelay/fsMaxRetries), which matters a lot more than it used to now
// that callers (FetchPortraits) issue these concurrently.
func (s *FSSession) GetPortrait(fid string) (data []byte, err error) {
	base := "https://api.familysearch.org"
	path := "/platform/tree/persons/" + fid + "/portrait"
	for attempt := 0; ; attempt++ {
		s.throttle()
		s.logf("GET %s", path)
		req, e := s.newRequest("GET", base+path, nil)
		if e != nil {
			err = e
			return
		}
		req.Header.Set("Accept", "image/*")
		req.Header.Set("Authorization", "Bearer "+s.token())
		resp, e := s.client.Do(req)
		if e != nil {
			err = e
			return
		}
		s.logf("status: %s", resp.Status)
		switch resp.StatusCode {
		case 204, 404, 405, 410:
			resp.Body.Close()
			return nil, nil
		case 401:
			resp.Body.Close()
			if attempt >= fsMaxRetries {
				err = fmt.Errorf("familysearch: GET %s: 401 (giving up after %d retries)", path, attempt)
				return
			}
			if e := s.reLogin(s.token()); e != nil {
				err = e
				return
			}
			continue
		case 429:
			resp.Body.Close()
			if attempt >= fsMaxRetries {
				err = fmt.Errorf("familysearch: GET %s: %s (giving up after %d retries)", path, resp.Status, attempt)
				return
			}
			s.logf("429 on %s, retrying (attempt %d)", path, attempt+1)
			time.Sleep(retryDelay(resp, attempt))
			continue
		}
		if resp.StatusCode >= 400 {
			body, _ := io.ReadAll(resp.Body)
			resp.Body.Close()
			err = fmt.Errorf("familysearch: GET %s: %s: %s", path, resp.Status, string(body))
			return
		}
		data, err = io.ReadAll(resp.Body)
		resp.Body.Close()
		return
	}
}

// GetURL retrieves a JSON structure from the FamilySearch API.
// Automatically throttles (see FSSession.throttle) and retries on 429
// ("Too Many Requests", see retryDelay/fsMaxRetries), which matters a lot
// more than it used to now that callers (AddSources, AddSpouses, ...)
// issue these concurrently.
func (s *FSSession) GetURL(path string) (data map[string]interface{}, err error) {
	base := "https://api.familysearch.org"
	for attempt := 0; ; attempt++ {
		s.throttle()
		s.logf("GET %s", path)
		req, e := s.newRequest("GET", base+path, nil)
		if e != nil {
			err = e
			return
		}
		req.Header.Set("Accept", "application/x-gedcomx-v1+json")
		req.Header.Set("Authorization", "Bearer "+s.token())
		resp, e := s.client.Do(req)
		if e != nil {
			err = e
			return
		}
		s.logf("status: %s", resp.Status)
		if resp.StatusCode == 204 {
			resp.Body.Close()
			return nil, nil
		}
		if resp.StatusCode == 404 || resp.StatusCode == 405 || resp.StatusCode == 410 {
			body, _ := io.ReadAll(resp.Body)
			resp.Body.Close()
			s.logf("WARNING %s: %s", path, string(body))
			return nil, nil
		}
		if resp.StatusCode == 401 {
			resp.Body.Close()
			if attempt >= fsMaxRetries {
				err = fmt.Errorf("familysearch: GET %s: 401 (giving up after %d retries)", path, attempt)
				return
			}
			if e := s.reLogin(s.token()); e != nil {
				err = e
				return
			}
			continue
		}
		if resp.StatusCode == 429 {
			resp.Body.Close()
			if attempt >= fsMaxRetries {
				err = fmt.Errorf("familysearch: GET %s: %s (giving up after %d retries)", path, resp.Status, attempt)
				return
			}
			s.logf("429 on %s, retrying (attempt %d)", path, attempt+1)
			time.Sleep(retryDelay(resp, attempt))
			continue
		}
		if resp.StatusCode >= 400 {
			body, _ := io.ReadAll(resp.Body)
			resp.Body.Close()
			err = fmt.Errorf("familysearch: GET %s: %s: %s", path, resp.Status, string(body))
			return
		}
		e = json.NewDecoder(resp.Body).Decode(&data)
		resp.Body.Close()
		if e != nil {
			err = fmt.Errorf("familysearch: invalid JSON from %s: %w", path, e)
			return
		}
		return
	}
}

func (s *FSSession) setCurrent() (err error) {
	data, err := s.GetURL("/platform/users/current")
	if err != nil || data == nil {
		return
	}
	users, _ := data["users"].([]interface{})
	if len(users) == 0 {
		return
	}
	u, _ := users[0].(map[string]interface{})
	if v, ok := u["personId"].(string); ok {
		s.Fid = v
	}
	if v, ok := u["preferredLanguage"].(string); ok {
		s.Lang = v
	}
	if v, ok := u["displayName"].(string); ok {
		s.DisplayName = v
	}
	return
}

// --- JSON decoding helpers (the FamilySearch GedcomX JSON is loosely typed,
// so we just walk map[string]interface{} / []interface{} directly) ---

func fsAsMap(v interface{}) map[string]interface{} {
	m, _ := v.(map[string]interface{})
	return m
}
func fsAsList(v interface{}) []interface{} {
	l, _ := v.([]interface{})
	return l
}
func fsAsString(v interface{}) string {
	s, _ := v.(string)
	return s
}
func fsAsBool(v interface{}) bool {
	b, _ := v.(bool)
	return b
}

// --- Tree model ---

type fsCoupleKey [2]string // father fid, mother fid ("" = none)

type fsName struct {
	Given   string
	Surname string
}

func (n fsName) String() string { return fmt.Sprintf("%s /%s/", n.Given, n.Surname) }

type fsFact struct {
	Tag   string // GEDCOM tag, e.g. BIRT, DEAT, OCCU...
	Value string
	Date  string
	Place string
}

type fsSourceRef struct {
	SrcFid string
	Quote  string
}

type fsSource struct {
	Num      int
	Fid      string
	Url      string
	Citation string
	Title    string
}

type fsIndi struct {
	Num        int
	Fid        string
	Living     bool
	Name       fsName
	Gender     string
	Facts      []fsFact
	FamcFid    map[fsCoupleKey]bool
	FamsFid    map[fsCoupleKey]bool
	Parents    map[fsCoupleKey]bool
	Children   map[[3]string]bool // father, mother, child
	Spouses    map[[3]string]bool // father, mother, relfid
	SourceRefs []fsSourceRef
	// Notes holds the free-form research notes attached to this
	// individual on FamilySearch (fetched by AddNotes, which is opt-in -
	// see fsConfig.Notes/the "notes" familysearch:KEY=VAL argument -
	// since notes tend to be long, discussion-style text that most
	// exports don't actually want pulled in by default).
	Notes []string
	// NotesChecked is true once AddNotes has actually asked FamilySearch
	// about this individual's notes this run (or a previous one, see the
	// "_NONOTES" marker read back by MergeGedcomFile), regardless of
	// whether any were found. Without this, an individual with
	// genuinely zero notes would have an empty Notes slice
	// indistinguishable from "never checked", and AddNotes would end up
	// re-querying them forever on every run - exactly the same problem FetchPortraits
	// solves for portrait-less individuals via its own ".no_portrait"
	// sentinel file (see fsNoPortraitFilename), just persisted inline in
	// the GEDCOM here instead of in a side file, since notes (unlike
	// portraits) don't have their own directory to keep a sentinel in.
	NotesChecked bool
	// Fetched is true once this individual's data has actually been
	// retrieved from the FamilySearch API in this run. Individuals seeded
	// purely from a merged GEDCOM file (see MergeGedcomFile) start as not
	// fetched, so AddIndis will still query FamilySearch for them the
	// first time they are needed (eg. during an ascend/descend walk),
	// since the merged file may only record a shallower lineage than
	// what FamilySearch actually has.
	Fetched bool

	// PortraitFile, when non-empty, is the path (relative to the GEDCOM
	// output file's own directory) of a previously downloaded portrait
	// image for this individual, eg. "photos/L123456.jpg". Set by
	// FetchPortraits.
	PortraitFile string
}

type fsFam struct {
	Num        int
	Husb       string
	Wife       string
	Fid        string
	Facts      []fsFact
	ChilFid    map[string]bool
	SourceRefs []fsSourceRef
	// Notes holds the free-form research notes attached to this couple
	// relationship on FamilySearch (fetched by AddNotes; see fsIndi.Notes
	// for why this is opt-in).
	Notes []string
	// NotesChecked mirrors fsIndi.NotesChecked, but for the couple
	// relationship's own notes.
	NotesChecked bool
}

// FSTree is an in-memory family tree built from FamilySearch data (and/or
// a merged GEDCOM file), ready to be printed as GEDCOM with GedcomPrint.
type FSTree struct {
	fs          *FSSession
	indi        map[string]*fsIndi
	fam         map[fsCoupleKey]*fsFam
	sources     map[string]*fsSource
	indiCounter int
	famCounter  int

	// mu guards concurrent writes to shared tree state (currently just
	// "sources") made from the parallel workers in AddSources.
	mu sync.Mutex
}

// NewFSTree creates an empty tree bound to the given FamilySearch session.
func NewFSTree(fs *FSSession) *FSTree {
	return &FSTree{fs: fs, indi: map[string]*fsIndi{}, fam: map[fsCoupleKey]*fsFam{}, sources: map[string]*fsSource{}}
}

// NumIndividuals returns the number of individuals currently in the tree.
func (t *FSTree) NumIndividuals() int { return len(t.indi) }

// NumFamilies returns the number of families currently in the tree.
func (t *FSTree) NumFamilies() int { return len(t.fam) }

// AllFids returns the FamilySearch ids of every individual currently in
// the tree.
func (t *FSTree) AllFids() []string {
	out := make([]string, 0, len(t.indi))
	for fid := range t.indi {
		out = append(out, fid)
	}
	return out
}

// RootFid returns the FamilySearch id of the logged-in user, as reported
// by the bound session.
func (t *FSTree) RootFid() string {
	if t.fs == nil {
		return ""
	}
	return t.fs.Fid
}

// factTags maps GedcomX fact type URIs to GEDCOM tags (a small, pragmatic
// subset of FACT_TAGS from getmyancestors/classes/constants.py).
var factTags = map[string]string{
	"http://gedcomx.org/Birth":               "BIRT",
	"http://gedcomx.org/Christening":         "CHR",
	"http://gedcomx.org/Death":               "DEAT",
	"http://gedcomx.org/Burial":              "BURI",
	"http://gedcomx.org/Cremation":           "CREM",
	"http://gedcomx.org/Baptism":             "BAPM",
	"http://gedcomx.org/AdultChristening":    "CHRA",
	"http://gedcomx.org/Confirmation":        "CONF",
	"http://gedcomx.org/Naturalization":      "NATU",
	"http://gedcomx.org/Emigration":          "EMIG",
	"http://gedcomx.org/Immigration":         "IMMI",
	"http://gedcomx.org/Census":              "CENS",
	"http://gedcomx.org/Divorce":             "DIV",
	"http://gedcomx.org/Marriage":            "MARR",
	"http://gedcomx.org/Engagement":          "ENGA",
	"http://gedcomx.org/MarriageBanns":       "MARB",
	"http://gedcomx.org/Occupation":          "OCCU",
	"http://gedcomx.org/Religion":            "RELI",
	"http://gedcomx.org/Residence":           "RESI",
	"http://gedcomx.org/Education":           "EDUC",
	"http://gedcomx.org/NationalId":          "IDNO",
	"http://gedcomx.org/PhysicalDescription": "DSCR",
}

// fsTagToURI is the inverse of factTags, used to recover a fact's GedcomX
// type from the GEDCOM tag found in a merged file.
var fsTagToURI = func() map[string]string {
	m := map[string]string{}
	for uri, tag := range factTags {
		if _, exists := m[tag]; !exists {
			m[tag] = uri
		}
	}
	return m
}()

func fsParsePerson(data map[string]interface{}) *fsIndi {
	indi := &fsIndi{
		Fid:      fsAsString(data["id"]),
		Living:   fsAsBool(data["living"]),
		FamcFid:  map[fsCoupleKey]bool{},
		FamsFid:  map[fsCoupleKey]bool{},
		Parents:  map[fsCoupleKey]bool{},
		Children: map[[3]string]bool{},
		Spouses:  map[[3]string]bool{},
	}
	for _, nv := range fsAsList(data["names"]) {
		n := fsAsMap(nv)
		if !fsAsBool(n["preferred"]) {
			continue
		}
		forms := fsAsList(n["nameForms"])
		if len(forms) == 0 {
			continue
		}
		for _, pv := range fsAsList(fsAsMap(forms[0])["parts"]) {
			p := fsAsMap(pv)
			switch fsAsString(p["type"]) {
			case "http://gedcomx.org/Given":
				indi.Name.Given = fsAsString(p["value"])
			case "http://gedcomx.org/Surname":
				indi.Name.Surname = fsAsString(p["value"])
			}
		}
	}
	if g := fsAsMap(data["gender"]); g != nil {
		switch fsAsString(g["type"]) {
		case "http://gedcomx.org/Male":
			indi.Gender = "M"
		case "http://gedcomx.org/Female":
			indi.Gender = "F"
		default:
			indi.Gender = "U"
		}
	}
	for _, fv := range fsAsList(data["facts"]) {
		if f, ok := fsParseFact(fsAsMap(fv)); ok {
			indi.Facts = append(indi.Facts, f)
		}
	}
	return indi
}

func fsParseFact(f map[string]interface{}) (fsFact, bool) {
	typ := fsAsString(f["type"])
	tag, ok := factTags[typ]
	if !ok {
		return fsFact{}, false
	}
	out := fsFact{Tag: tag, Value: fsAsString(f["value"])}
	if d := fsAsMap(f["date"]); d != nil {
		out.Date = fsAsString(d["original"])
	}
	if p := fsAsMap(f["place"]); p != nil {
		out.Place = fsAsString(p["original"])
	}
	return out, true
}

const fsMaxPersons = 100 // FamilySearch API limit, as used by getmyancestors

// AddIndis fetches and adds individuals (and the relationships returned
// alongside them) to the tree.
func (t *FSTree) AddIndis(fids []string) (err error) {
	var newFids []string
	seen := map[string]bool{}
	for _, fid := range fids {
		if fid == "" || seen[fid] {
			continue
		}
		seen[fid] = true
		if existing := t.indi[fid]; existing != nil && existing.Fetched {
			continue
		}
		newFids = append(newFids, fid)
	}
	for len(newFids) > 0 {
		batch := newFids
		if len(batch) > fsMaxPersons {
			batch = batch[:fsMaxPersons]
		}
		newFids = newFids[len(batch):]

		data, e := t.fs.GetURL("/platform/tree/persons?pids=" + strings.Join(batch, ","))
		if e != nil {
			err = e
			return
		}
		if data == nil {
			continue
		}
		for _, pv := range fsAsList(data["persons"]) {
			p := fsAsMap(pv)
			indi := fsParsePerson(p)
			indi.Fetched = true
			// If this individual was already known (eg. seeded from a
			// merged GEDCOM file), keep its existing relationship sets
			// so nothing already discovered is lost; the freshly
			// fetched name/gender/facts replace the (possibly partial)
			// merged ones.
			if existing := t.indi[indi.Fid]; existing != nil {
				indi.FamcFid = existing.FamcFid
				indi.FamsFid = existing.FamsFid
				indi.Parents = existing.Parents
				indi.Children = existing.Children
				indi.Spouses = existing.Spouses
				indi.SourceRefs = existing.SourceRefs
			}
			t.indi[indi.Fid] = indi
		}
		for _, rv := range fsAsList(data["childAndParentsRelationships"]) {
			r := fsAsMap(rv)
			father := fsResourceId(r["parent1"])
			mother := fsResourceId(r["parent2"])
			child := fsResourceId(r["child"])
			if ci := t.indi[child]; ci != nil {
				ci.Parents[fsCoupleKey{father, mother}] = true
			}
			if fi := t.indi[father]; father != "" && fi != nil {
				fi.Children[[3]string{father, mother, child}] = true
			}
			if mi := t.indi[mother]; mother != "" && mi != nil {
				mi.Children[[3]string{father, mother, child}] = true
			}
		}
		for _, rv := range fsAsList(data["relationships"]) {
			r := fsAsMap(rv)
			if fsAsString(r["type"]) != "http://gedcomx.org/Couple" {
				continue
			}
			p1 := fsResourceId(r["person1"])
			p2 := fsResourceId(r["person2"])
			relfid := fsAsString(r["id"])
			if i1 := t.indi[p1]; i1 != nil {
				i1.Spouses[[3]string{p1, p2, relfid}] = true
			}
			if i2 := t.indi[p2]; i2 != nil {
				i2.Spouses[[3]string{p1, p2, relfid}] = true
			}
		}
	}
	return
}

func fsResourceId(v interface{}) string {
	m := fsAsMap(v)
	if m == nil {
		return ""
	}
	return fsAsString(m["resourceId"])
}

func (t *FSTree) addFam(father, mother string) *fsFam {
	key := fsCoupleKey{father, mother}
	if f, ok := t.fam[key]; ok {
		return f
	}
	f := &fsFam{Husb: father, Wife: mother, ChilFid: map[string]bool{}}
	t.fam[key] = f
	return f
}

func (t *FSTree) addTrio(father, mother, child string) {
	key := fsCoupleKey{father, mother}
	if fi := t.indi[father]; father != "" && fi != nil {
		fi.FamsFid[key] = true
	}
	if mi := t.indi[mother]; mother != "" && mi != nil {
		mi.FamsFid[key] = true
	}
	ci := t.indi[child]
	if ci != nil && ((t.indi[father] != nil) || (t.indi[mother] != nil)) {
		ci.FamcFid[key] = true
		fam := t.addFam(father, mother)
		fam.ChilFid[child] = true
	}
}

// AddParents fetches the parents of fids, one generation up, and returns the
// new individual fids added.
func (t *FSTree) AddParents(fids map[string]bool) (added map[string]bool, err error) {
	added = map[string]bool{}
	var parents []string
	for fid := range fids {
		ind := t.indi[fid]
		if ind == nil {
			continue
		}
		for couple := range ind.Parents {
			if couple[0] != "" {
				parents = append(parents, couple[0])
			}
			if couple[1] != "" {
				parents = append(parents, couple[1])
			}
		}
	}
	if len(parents) > 0 {
		if err = t.AddIndis(parents); err != nil {
			return
		}
	}
	for fid := range fids {
		ind := t.indi[fid]
		if ind == nil {
			continue
		}
		for couple := range ind.Parents {
			father, mother := couple[0], couple[1]
			fOK := father != "" && t.indi[father] != nil
			mOK := mother != "" && t.indi[mother] != nil
			if (fOK && mOK) || (father == "" && mOK) || (mother == "" && fOK) {
				t.addTrio(father, mother, fid)
			}
		}
	}
	for _, p := range parents {
		added[p] = true
	}
	return
}

// AddChildren fetches one generation of children of fids.
func (t *FSTree) AddChildren(fids map[string]bool) (added map[string]bool, err error) {
	added = map[string]bool{}
	type rel = [3]string
	var rels []rel
	for fid := range fids {
		ind := t.indi[fid]
		if ind == nil {
			continue
		}
		for r := range ind.Children {
			rels = append(rels, r)
		}
	}
	if len(rels) == 0 {
		return
	}
	var toFetch []string
	for _, r := range rels {
		for _, x := range r {
			if x != "" {
				toFetch = append(toFetch, x)
			}
		}
	}
	if err = t.AddIndis(toFetch); err != nil {
		return
	}
	for _, r := range rels {
		father, mother, child := r[0], r[1], r[2]
		ci := t.indi[child]
		if ci == nil {
			continue
		}
		fOK := father != "" && t.indi[father] != nil
		mOK := mother != "" && t.indi[mother] != nil
		if (fOK && mOK) || (father == "" && mOK) || (mother == "" && fOK) {
			t.addTrio(father, mother, child)
			added[child] = true
		}
	}
	return
}

// AddSpouses fetches spouse relationships (and marriage facts) for fids.
func (t *FSTree) AddSpouses(fids map[string]bool) (err error) {
	type rel = [3]string
	relSet := map[rel]bool{}
	for fid := range fids {
		ind := t.indi[fid]
		if ind == nil {
			continue
		}
		for r := range ind.Spouses {
			relSet[r] = true
		}
	}
	if len(relSet) == 0 {
		return
	}
	var toFetch []string
	for r := range relSet {
		toFetch = append(toFetch, r[0], r[1])
	}
	if err = t.AddIndis(toFetch); err != nil {
		return
	}

	// First pass: cheap, sequential - create/link the family records and
	// collect the (hopefully much smaller) list of newly-seen couples
	// whose marriage facts still need to be fetched. This must stay
	// sequential since addFam mutates the shared t.fam map.
	type pending struct {
		fam    *fsFam
		relfid string
	}
	var toFetchFacts []pending
	for r := range relSet {
		father, mother, relfid := r[0], r[1], r[2]
		if t.indi[father] == nil || t.indi[mother] == nil {
			continue
		}
		key := fsCoupleKey{father, mother}
		t.indi[father].FamsFid[key] = true
		t.indi[mother].FamsFid[key] = true
		fam := t.addFam(father, mother)
		if fam.Fid == "" {
			fam.Fid = relfid
			toFetchFacts = append(toFetchFacts, pending{fam, relfid})
		}
	}

	// Second pass: the actual network calls, one per newly-seen couple,
	// run concurrently (see fsFetchConcurrency) instead of one at a time,
	// since each one is an independent request for a different
	// relationship.
	return parallelDo(len(toFetchFacts), t.fs.concurrencyVal(), func(i int) error {
		p := toFetchFacts[i]
		data, e := t.fs.GetURL("/platform/tree/couple-relationships/" + p.relfid)
		if e != nil {
			return e
		}
		if data == nil {
			return nil
		}
		rels := fsAsList(data["relationships"])
		if len(rels) == 0 {
			return nil
		}
		for _, fv := range fsAsList(fsAsMap(rels[0])["facts"]) {
			if f, ok := fsParseFact(fsAsMap(fv)); ok {
				p.fam.Facts = append(p.fam.Facts, f)
			}
		}
		return nil
	})
}

// ResetNum assigns sequential GEDCOM numeric identifiers to individuals and
// families, in a stable (sorted) order.
func (t *FSTree) ResetNum() {
	fids := make([]string, 0, len(t.indi))
	for fid := range t.indi {
		fids = append(fids, fid)
	}
	fsSortStrings(fids)
	for i, fid := range fids {
		t.indi[fid].Num = i + 1
	}

	keys := make([]fsCoupleKey, 0, len(t.fam))
	for k := range t.fam {
		keys = append(keys, k)
	}
	fsSortCoupleKeys(keys)
	for i, k := range keys {
		t.fam[k].Num = i + 1
	}

	srcFids := make([]string, 0, len(t.sources))
	for fid := range t.sources {
		srcFids = append(srcFids, fid)
	}
	fsSortStrings(srcFids)
	for i, fid := range srcFids {
		t.sources[fid].Num = i + 1
	}
}

func fsSortStrings(s []string) {
	for i := 1; i < len(s); i++ {
		for j := i; j > 0 && s[j-1] > s[j]; j-- {
			s[j-1], s[j] = s[j], s[j-1]
		}
	}
}

func fsSortCoupleKeys(s []fsCoupleKey) {
	for i := 1; i < len(s); i++ {
		for j := i; j > 0 && (s[j-1][0]+s[j-1][1]) > (s[j][0]+s[j][1]); j-- {
			s[j-1], s[j] = s[j], s[j-1]
		}
	}
}

// fsParseSourceDescriptions parses the "sourceDescriptions" array found in a
// FamilySearch sources response (eg. from /platform/tree/persons/{fid}/sources
// or /platform/tree/couple-relationships/{relid}/sources) into fsSource
// values keyed by their description id.
func fsParseSourceDescriptions(data map[string]interface{}) map[string]*fsSource {
	out := map[string]*fsSource{}
	for _, dv := range fsAsList(data["sourceDescriptions"]) {
		d := fsAsMap(dv)
		id := fsAsString(d["id"])
		if id == "" {
			continue
		}
		src := &fsSource{Fid: id}
		if about := fsAsString(d["about"]); about != "" {
			src.Url = strings.Replace(
				about,
				"familysearch.org/platform/memories/memories",
				"www.familysearch.org/photos/artifacts",
				1,
			)
		}
		if cits := fsAsList(d["citations"]); len(cits) > 0 {
			src.Citation = fsAsString(fsAsMap(cits[0])["value"])
		}
		if titles := fsAsList(d["titles"]); len(titles) > 0 {
			src.Title = fsAsString(fsAsMap(titles[0])["value"])
		}
		out[id] = src
	}
	return out
}

// mergeSourceDescriptions merges descs into t.sources. Safe for concurrent
// use (see AddSources, which calls this from parallel workers).
func (t *FSTree) mergeSourceDescriptions(descs map[string]*fsSource) {
	t.mu.Lock()
	defer t.mu.Unlock()
	for id, s := range descs {
		if _, ok := t.sources[id]; !ok {
			t.sources[id] = s
		}
	}
}

func fsSourceRefsFromAttributed(list []interface{}) (refs []fsSourceRef) {
	for _, sv := range list {
		s := fsAsMap(sv)
		descId := fsAsString(s["descriptionId"])
		if descId == "" {
			continue
		}
		quote := ""
		if att := fsAsMap(s["attribution"]); att != nil {
			quote = fsAsString(att["changeMessage"])
		}
		refs = append(refs, fsSourceRef{SrcFid: descId, Quote: quote})
	}
	return
}

// fetchIndiSources retrieves and attaches the sources cited on the
// individual fid.
func (t *FSTree) fetchIndiSources(fid string) (err error) {
	indi := t.indi[fid]
	if indi == nil {
		return
	}
	data, e := t.fs.GetURL("/platform/tree/persons/" + fid + "/sources")
	if e != nil {
		err = e
		return
	}
	if data == nil {
		return
	}
	t.mergeSourceDescriptions(fsParseSourceDescriptions(data))
	persons := fsAsList(data["persons"])
	if len(persons) == 0 {
		return
	}
	p := fsAsMap(persons[0])
	indi.SourceRefs = fsSourceRefsFromAttributed(fsAsList(p["sources"]))
	return
}

// fetchFamSources retrieves and attaches the sources cited on the marriage
// (couple relationship) of fam, if fam.Fid is known.
func (t *FSTree) fetchFamSources(fam *fsFam) (err error) {
	if fam.Fid == "" {
		return
	}
	data, e := t.fs.GetURL("/platform/tree/couple-relationships/" + fam.Fid + "/sources")
	if e != nil {
		err = e
		return
	}
	if data == nil {
		return
	}
	t.mergeSourceDescriptions(fsParseSourceDescriptions(data))
	rels := fsAsList(data["relationships"])
	if len(rels) == 0 {
		return
	}
	r := fsAsMap(rels[0])
	fam.SourceRefs = fsSourceRefsFromAttributed(fsAsList(r["sources"]))
	return
}

// fsNotesFromList turns a GedcomX "notes" array (as found on a person or
// relationship record, eg. [{"subject":"...","text":"..."}]) into flat
// "Subject: Text" strings (just "Text" when there's no subject), ready to
// be stored on fsIndi.Notes/fsFam.Notes and later printed as GEDCOM NOTE
// lines.
func fsNotesFromList(list []interface{}) (notes []string) {
	for _, nv := range list {
		n := fsAsMap(nv)
		subject := fsAsString(n["subject"])
		text := fsAsString(n["text"])
		if text == "" && subject == "" {
			continue
		}
		switch {
		case subject == "":
			notes = append(notes, text)
		case text == "":
			notes = append(notes, subject)
		default:
			notes = append(notes, subject+": "+text)
		}
	}
	return
}

// fetchIndiNotes retrieves and attaches the research notes recorded on
// the individual fid.
func (t *FSTree) fetchIndiNotes(fid string) (err error) {
	indi := t.indi[fid]
	if indi == nil {
		return
	}
	data, e := t.fs.GetURL("/platform/tree/persons/" + fid + "/notes")
	if e != nil {
		err = e
		return
	}
	indi.NotesChecked = true
	if data == nil {
		return
	}
	persons := fsAsList(data["persons"])
	if len(persons) == 0 {
		return
	}
	p := fsAsMap(persons[0])
	indi.Notes = fsNotesFromList(fsAsList(p["notes"]))
	return
}

// fetchFamNotes retrieves and attaches the research notes recorded on the
// marriage (couple relationship) of fam, if fam.Fid is known.
func (t *FSTree) fetchFamNotes(fam *fsFam) (err error) {
	if fam.Fid == "" {
		return
	}
	data, e := t.fs.GetURL("/platform/tree/couple-relationships/" + fam.Fid + "/notes")
	if e != nil {
		err = e
		return
	}
	fam.NotesChecked = true
	if data == nil {
		return
	}
	rels := fsAsList(data["relationships"])
	if len(rels) == 0 {
		return
	}
	r := fsAsMap(rels[0])
	fam.Notes = fsNotesFromList(fsAsList(r["notes"]))
	return
}

// fsNoteCacheEntry is one record in the on-disk notes cache file (see
// loadNotesCache/saveNotesCache): the notes found for one individual/
// family id, plus whether it was actually checked (so a genuinely
// note-less id can be told apart from one never looked up, the same
// role fsIndi.NotesChecked/the "_NONOTES" GEDCOM marker play in-memory/
// inline - see their own doc comments for why that distinction matters).
type fsNoteCacheEntry struct {
	Notes   []string `json:"notes,omitempty"`
	Checked bool     `json:"checked"`
}

// loadNotesCache reads the JSON notes cache file at path (see AddNotes),
// returning an empty map if it doesn't exist (or fails to parse - a
// corrupt/missing cache just means everything gets (re-)fetched, same
// as the first run ever).
func loadNotesCache(path string) map[string]fsNoteCacheEntry {
	cache := map[string]fsNoteCacheEntry{}
	if path == "" {
		return cache
	}
	data, err := os.ReadFile(path)
	if err != nil {
		return cache
	}
	_ = json.Unmarshal(data, &cache)
	return cache
}

// saveNotesCache writes cache to path as JSON (pretty-printed, so it's
// also reasonably diff-friendly/human-readable if ever inspected by
// hand).
func saveNotesCache(path string, cache map[string]fsNoteCacheEntry) error {
	if path == "" {
		return nil
	}
	if dir := filepath.Dir(path); dir != "" && dir != "." {
		if err := os.MkdirAll(dir, 0755); err != nil {
			return err
		}
	}
	data, err := json.MarshalIndent(cache, "", "  ")
	if err != nil {
		return err
	}
	return os.WriteFile(path, data, 0644)
}

// AddNotes downloads the research notes recorded on every individual
// that has actually been fetched from FamilySearch this run (see
// fsIndi.Fetched), and on every family whose marriage relationship id
// (Fid) is known. Unlike AddSources, this is never called automatically
// by the "familysearch" CLI operation unless explicitly requested (see
// fsIndi.Notes's doc comment on why), since notes tend to be long,
// discussion-style free text most exports don't actually want pulled in
// by default.
//
// cacheFile, when non-empty, is a JSON file (created/updated as needed)
// recording which ids have already been checked and what notes (if any)
// were found, keyed by FamilySearch id - independent of the GEDCOM
// output file itself, so (unlike the in-GEDCOM "_NONOTES" marker alone,
// see fsIndi.NotesChecked) the cache survives even when the previous
// .ged file is deleted/not merged back in via MergeGedcomFile, as long
// as this same cacheFile path is reused across runs. An empty cacheFile
// just skips this persistent layer (falling back to whatever the
// in-memory/GEDCOM-inline NotesChecked state already knows about this
// run).
//
// Individuals/families already known (from the cache file, or a merged
// GEDCOM file, see MergeGedcomFile/fsIndi.NotesChecked) to have been
// checked before - whether or not any notes were actually found - are
// skipped, the same way AddSources/FetchPortraits avoid re-fetching
// already-known data. The remaining downloads run concurrently (see
// fsFetchConcurrency) to keep wall-clock time down.
func (t *FSTree) AddNotes(cacheFile string) (err error) {
	cache := loadNotesCache(cacheFile)
	var cacheMu sync.Mutex
	cacheDirty := false

	// Apply anything already known from the cache file first (cheap,
	// sequential, no network), same spirit as FetchPortraits' own
	// disk-cache-check pass.
	for _, indi := range t.indi {
		if !indi.Fetched || indi.NotesChecked || len(indi.Notes) > 0 {
			continue
		}
		if e, ok := cache[indi.Fid]; ok {
			indi.Notes = e.Notes
			indi.NotesChecked = e.Checked
		}
	}
	for _, fam := range t.fam {
		if fam.Fid == "" || fam.NotesChecked || len(fam.Notes) > 0 {
			continue
		}
		if e, ok := cache[fam.Fid]; ok {
			fam.Notes = e.Notes
			fam.NotesChecked = e.Checked
		}
	}

	var toFetchIndi []string
	for _, indi := range t.indi {
		if !indi.Fetched || indi.NotesChecked || len(indi.Notes) > 0 {
			continue
		}
		toFetchIndi = append(toFetchIndi, indi.Fid)
	}
	var toFetchFam []*fsFam
	for _, fam := range t.fam {
		if fam.Fid == "" || fam.NotesChecked || len(fam.Notes) > 0 {
			continue
		}
		toFetchFam = append(toFetchFam, fam)
	}

	recordCache := func(fid string, notes []string, checked bool) {
		if cacheFile == "" || !checked {
			return
		}
		cacheMu.Lock()
		cache[fid] = fsNoteCacheEntry{Notes: notes, Checked: checked}
		cacheDirty = true
		cacheMu.Unlock()
	}

	if err = parallelDo(len(toFetchIndi), t.fs.concurrencyVal(), func(i int) error {
		fid := toFetchIndi[i]
		e := t.fetchIndiNotes(fid)
		if e == nil {
			if indi := t.indi[fid]; indi != nil {
				recordCache(fid, indi.Notes, indi.NotesChecked)
			}
		}
		return e
	}); err != nil {
		return
	}
	if err = parallelDo(len(toFetchFam), t.fs.concurrencyVal(), func(i int) error {
		fam := toFetchFam[i]
		e := t.fetchFamNotes(fam)
		if e == nil {
			recordCache(fam.Fid, fam.Notes, fam.NotesChecked)
		}
		return e
	}); err != nil {
		return
	}

	if cacheDirty {
		err = saveNotesCache(cacheFile, cache)
	}
	return
}

// fsNoPortraitFilename is the single sentinel file (inside the portraits
// directory) listing the FamilySearch ids known, from a previous run, to
// have no portrait at all. Without it, every run would re-ask the API
// about the same portrait-less individuals forever, since there's no
// image file on disk to cache-check against. One shared file is used
// (rather than one empty marker file per individual) to avoid littering
// the photos directory with thousands of tiny files.
const fsNoPortraitFilename = ".no_portrait"

// loadFsIDSet reads a sentinel file (one id per line, blank lines/ "#"
// comments ignored) into a set. Returns an empty set if the file doesn't
// exist.
func loadFsIDSet(path string) map[string]bool {
	set := map[string]bool{}
	f, err := os.Open(path)
	if err != nil {
		return set
	}
	defer f.Close()
	scanner := bufio.NewScanner(f)
	for scanner.Scan() {
		line := strings.TrimSpace(scanner.Text())
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		set[line] = true
	}
	return set
}

// saveFsIDSet writes set to path as one sorted id per line.
func saveFsIDSet(path string, set map[string]bool) error {
	ids := make([]string, 0, len(set))
	for id := range set {
		ids = append(ids, id)
	}
	sort.Strings(ids)
	var b strings.Builder
	for _, id := range ids {
		b.WriteString(id)
		b.WriteByte('\n')
	}
	return os.WriteFile(path, []byte(b.String()), 0644)
}

// parallelDo calls fn once per item in [0, n), running up to concurrency
// calls at a time, and returns the first error encountered (if any),
// after waiting for all in-flight calls to finish.
func parallelDo(n, concurrency int, fn func(i int) error) (err error) {
	if concurrency < 1 {
		concurrency = 1
	}
	if concurrency > n {
		concurrency = n
	}
	sem := make(chan struct{}, concurrency)
	var wg sync.WaitGroup
	var mu sync.Mutex
	for i := 0; i < n; i++ {
		wg.Add(1)
		sem <- struct{}{}
		go func(i int) {
			defer wg.Done()
			defer func() { <-sem }()
			if e := fn(i); e != nil {
				mu.Lock()
				if err == nil {
					err = e
				}
				mu.Unlock()
			}
		}(i)
	}
	wg.Wait()
	return
}

// FetchPortraits downloads a portrait image for every fetched individual
// in the tree into dir (creating it if needed), naming each file
// "<fid>.jpg". It caches results two ways: if the file already exists on
// disk it is not re-downloaded, and if a previous run already learned (via
// fsNoPortraitFilename) that an individual has no portrait at all, that
// individual isn't re-queried either. So repeated runs only ever make API
// calls for individuals that are genuinely new. The actual downloads run
// concurrently (see fsFetchConcurrency) to keep wall-clock time down.
// relDir is the path recorded on each fsIndi.PortraitFile (and later
// printed as the GEDCOM OBJE/FILE value); it should normally be dir
// expressed relative to the directory the GEDCOM output file will live
// in, so the GEDCOM can point to the image with a relative path.
// If download is false, no FamilySearch API calls are made at all (the
// fsNoPortraitFilename sentinel is neither consulted nor updated), but
// the on-disk cache pass still runs, so any portrait already present in
// dir from a previous run is still picked up and referenced in the
// GEDCOM output - this is what "nophotos=true" uses, so turning photo
// downloads off doesn't also throw away portraits already fetched.
func (t *FSTree) FetchPortraits(dir, relDir string, download bool) (err error) {
	if dir == "" {
		return
	}
	if download {
		if e := os.MkdirAll(dir, 0755); e != nil {
			err = e
			return
		}
	}

	var noPortrait map[string]bool
	sentinelPath := filepath.Join(dir, fsNoPortraitFilename)
	if download {
		noPortrait = loadFsIDSet(sentinelPath)
	} else {
		noPortrait = map[string]bool{}
	}

	// Batch pass: cheap, sequential, no network - resolve what's already
	// cached on disk or already known to have no portrait, and collect
	// the (hopefully much smaller) remainder that actually needs an API
	// call. This always runs, even if download is false, so portraits
	// already sitting in dir from a previous run are still referenced.
	var toFetch []*fsIndi
	for _, indi := range t.indi {
		if !indi.Fetched || noPortrait[indi.Fid] {
			continue
		}
		filename := indi.Fid + ".jpg"
		fullPath := filepath.Join(dir, filename)
		if _, e := os.Stat(fullPath); e == nil {
			// Already cached on disk.
			indi.PortraitFile = filepath.Join(relDir, filename)
			continue
		}
		toFetch = append(toFetch, indi)
	}

	if !download {
		return
	}

	var mu sync.Mutex
	newNoPortrait := false
	err = parallelDo(len(toFetch), t.fs.concurrencyVal(), func(i int) error {
		indi := toFetch[i]
		data, e := t.fs.GetPortrait(indi.Fid)
		if e != nil {
			return e
		}
		if len(data) == 0 {
			mu.Lock()
			noPortrait[indi.Fid] = true
			newNoPortrait = true
			mu.Unlock()
			return nil
		}
		filename := indi.Fid + ".jpg"
		fullPath := filepath.Join(dir, filename)
		if e := os.WriteFile(fullPath, data, 0644); e != nil {
			return e
		}
		indi.PortraitFile = filepath.Join(relDir, filename)
		return nil
	})
	if newNoPortrait {
		if e := saveFsIDSet(sentinelPath, noPortrait); e != nil && err == nil {
			err = e
		}
	}
	return
}

// AddSources downloads the cited sources for every individual that has
// actually been fetched from FamilySearch this run (see fsIndi.Fetched),
// and for every family whose marriage relationship id (Fid) is known.
// Individuals/families that already carry source references (eg. seeded
// from a previous export via MergeGedcomFile) are skipped, to avoid
// re-downloading the same sources on every run. The remaining downloads
// run concurrently (see fsFetchConcurrency) to keep wall-clock time down.
func (t *FSTree) AddSources() (err error) {
	// Batch pass: cheap, sequential - collect only what actually needs an
	// API call.
	var toFetchIndi []string
	for _, indi := range t.indi {
		if !indi.Fetched || len(indi.SourceRefs) > 0 {
			continue
		}
		toFetchIndi = append(toFetchIndi, indi.Fid)
	}
	var toFetchFam []*fsFam
	for _, fam := range t.fam {
		if fam.Fid == "" || len(fam.SourceRefs) > 0 {
			continue
		}
		toFetchFam = append(toFetchFam, fam)
	}

	if err = parallelDo(len(toFetchIndi), t.fs.concurrencyVal(), func(i int) error {
		return t.fetchIndiSources(toFetchIndi[i])
	}); err != nil {
		return
	}
	err = parallelDo(len(toFetchFam), t.fs.concurrencyVal(), func(i int) error {
		return t.fetchFamSources(toFetchFam[i])
	})
	return
}

// MergeGedcomFile loads an existing GEDCOM file (eg. a previous
// FamilySearch export) and seeds the tree with the individuals and
// families found in it that carry a _FSFTID (FamilySearch id). This lets
// subsequent AddIndis/AddParents/AddChildren/AddSpouses calls skip
// re-downloading data that is already known, while still being able to
// walk the already-known family relationships.
func (t *FSTree) MergeGedcomFile(path string) (err error) {
	var gedcom *Gedcom
	gedcom, err = ParseFilename(path)
	if err != nil {
		return
	}

	// First pass: individuals.
	for _, rec := range gedcom.Individuals {
		fid := fsFtidOf(rec.C)
		if fid == "" || t.indi[fid] != nil {
			continue
		}
		indi := &fsIndi{
			Fid:      fid,
			FamcFid:  map[fsCoupleKey]bool{},
			FamsFid:  map[fsCoupleKey]bool{},
			Parents:  map[fsCoupleKey]bool{},
			Children: map[[3]string]bool{},
			Spouses:  map[[3]string]bool{},
		}
		for _, c := range rec.C {
			switch c.Key {
			case "NAME":
				indi.Name.Given, indi.Name.Surname = NameSplit(c.Val)
			case "SEX":
				indi.Gender = c.Val
			default:
				if uri, ok := fsTagToURI[c.Key]; ok {
					indi.Facts = append(indi.Facts, fsFactFromRecord(uri, c))
				}
			}
		}
		t.indi[fid] = indi
		indi.SourceRefs = fsSourceRefsFromGedcom(t, gedcom, rec.C)
		indi.Notes, indi.NotesChecked = fsNotesFromGedcomRecord(rec.C)
	}

	// Second pass: families, linking individuals already loaded above.
	for _, rec := range gedcom.Families {
		var husb, wife string
		var children []string
		for _, c := range rec.C {
			switch c.Key {
			case "HUSB":
				husb = fsFtidOfXref(gedcom, c.Val)
			case "WIFE":
				wife = fsFtidOfXref(gedcom, c.Val)
			case "CHIL":
				if fid := fsFtidOfXref(gedcom, c.Val); fid != "" {
					children = append(children, fid)
				}
			}
		}
		if husb == "" && wife == "" {
			continue
		}
		key := fsCoupleKey{husb, wife}
		fam := t.addFam(husb, wife)
		if fam.Fid == "" {
			fam.Fid = fsFtidOf(rec.C)
		}
		for _, c := range rec.C {
			if uri, ok := fsTagToURI[c.Key]; ok {
				fam.Facts = append(fam.Facts, fsFactFromRecord(uri, c))
			}
		}
		fam.SourceRefs = fsSourceRefsFromGedcom(t, gedcom, rec.C)
		fam.Notes, fam.NotesChecked = fsNotesFromGedcomRecord(rec.C)
		if husb != "" && t.indi[husb] != nil {
			t.indi[husb].FamsFid[key] = true
		}
		if wife != "" && t.indi[wife] != nil {
			t.indi[wife].FamsFid[key] = true
		}
		for _, child := range children {
			ci := t.indi[child]
			if ci == nil {
				continue
			}
			ci.FamcFid[key] = true
			ci.Parents[key] = true
			fam.ChilFid[child] = true
			if husb != "" && t.indi[husb] != nil {
				t.indi[husb].Children[[3]string{husb, wife, child}] = true
			}
			if wife != "" && t.indi[wife] != nil {
				t.indi[wife].Children[[3]string{husb, wife, child}] = true
			}
		}
	}
	return
}

// fsFtidOf returns the _FSFTID value found among a record's children, or
// "" if none is present.
func fsFtidOf(children []Record) string {
	for _, c := range children {
		if c.Key == "_FSFTID" {
			return c.Val
		}
	}
	return ""
}

// fsFtidOfXref resolves a GEDCOM cross-reference (eg. "@I12@") found in
// xref to the FamilySearch id (_FSFTID) of the individual it points to.
func fsFtidOfXref(gedcom *Gedcom, xref string) string {
	indi, err := gedcom.Indi(xref)
	if err != nil || indi == nil {
		return ""
	}
	return fsFtidOf((*Record)(indi).C)
}

// fsFactFromRecord builds a fsFact of the given GedcomX type from a GEDCOM
// record whose children may include DATE and PLAC.
func fsFactFromRecord(uri string, rec Record) fsFact {
	tag := factTags[uri]
	f := fsFact{Tag: tag, Value: rec.Val}
	for _, c := range rec.C {
		switch c.Key {
		case "DATE":
			f.Date = c.Val
		case "PLAC":
			f.Place = c.Val
		}
	}
	return f
}

// fsSourceRefsFromGedcom parses the "1 SOUR @S..@" (optionally followed by
// "2 PAGE ...") children found among a merged record's children, resolving
// each xref to its source record and registering it in t.sources (keyed
// by the source's own _FSFTID/REFN, falling back to the local xref when
// unavailable) so it is not re-fetched on a later run.
func fsSourceRefsFromGedcom(t *FSTree, gedcom *Gedcom, children []Record) (refs []fsSourceRef) {
	for _, c := range children {
		if c.Key != "SOUR" {
			continue
		}
		srcRec, err := gedcom.Source(c.Val)
		if err != nil || srcRec == nil {
			continue
		}
		src := &fsSource{Fid: c.Val}
		for _, sc := range srcRec.C {
			switch sc.Key {
			case "TITL":
				src.Title = sc.Val
			case "AUTH":
				src.Citation = sc.Val
			case "PUBL":
				src.Url = sc.Val
			case "REFN":
				src.Fid = sc.Val
			}
		}
		if _, ok := t.sources[src.Fid]; !ok {
			t.sources[src.Fid] = src
		}
		quote := ""
		for _, pc := range c.C {
			if pc.Key == "PAGE" {
				quote = pc.Val
				break
			}
		}
		refs = append(refs, fsSourceRef{SrcFid: src.Fid, Quote: quote})
	}
	return
}

// fsNotesFromGedcomRecord scans a previously-exported INDI/FAM record's
// children for plain "NOTE" lines (collected as notes) and the "_NONOTES"
// marker (see fsPrintIndi/fsPrintFam), which records that a past run
// already asked FamilySearch about this record's notes and genuinely
// found none - without it, MergeGedcomFile would have no way to tell
// "never checked" apart from "checked, found nothing", and AddNotes
// would end up re-querying every note-less individual/family on every
// single run.
func fsNotesFromGedcomRecord(children []Record) (notes []string, checked bool) {
	for _, c := range children {
		switch c.Key {
		case "NOTE":
			notes = append(notes, c.Val)
		case "_NONOTES":
			checked = true
		}
	}
	return
}

// --- GEDCOM output ---

// fsOneLine collapses embedded newlines/carriage returns/tabs in free-text
// values (eg. source citations) into single spaces, so they cannot break
// the line-oriented GEDCOM output.
func fsOneLine(s string) string {
	s = strings.ReplaceAll(s, "\r\n", " ")
	s = strings.ReplaceAll(s, "\n", " ")
	s = strings.ReplaceAll(s, "\r", " ")
	s = strings.ReplaceAll(s, "\t", " ")
	return strings.TrimSpace(s)
}

// GedcomPrint writes the tree as a GEDCOM 5.5.1 file.
func GedcomPrint(w io.Writer, t *FSTree, displayName, lang string) {
	fmt.Fprintln(w, "0 HEAD")
	fmt.Fprintln(w, "1 CHAR UTF-8")
	fmt.Fprintln(w, "1 GEDC")
	fmt.Fprintln(w, "2 VERS 5.5.1")
	fmt.Fprintln(w, "2 FORM LINEAGE-LINKED")
	fmt.Fprintln(w, "1 SOUR arbaso-familysearch")
	fmt.Fprintln(w, "2 NAME arbaso-familysearch")
	fmt.Fprintf(w, "1 DATE %s\n", time.Now().Format("02 Jan 2006"))
	fmt.Fprintf(w, "2 TIME %s\n", time.Now().Format("15:04:05"))
	fmt.Fprintln(w, "1 SUBM @SUBM@")
	fmt.Fprintln(w, "0 @SUBM@ SUBM")
	if displayName != "" {
		fmt.Fprintf(w, "1 NAME %s\n", fsOneLine(displayName))
	}
	if lang != "" {
		fmt.Fprintf(w, "1 LANG %s\n", fsOneLine(lang))
	}

	fids := make([]string, 0, len(t.indi))
	for fid := range t.indi {
		fids = append(fids, fid)
	}
	fsSortStrings(fids)
	byNum := map[int]string{}
	for _, fid := range fids {
		byNum[t.indi[fid].Num] = fid
	}
	for n := 1; n <= len(byNum); n++ {
		fsPrintIndi(w, t, t.indi[byNum[n]])
	}

	famByNum := map[int]fsCoupleKey{}
	for k, f := range t.fam {
		famByNum[f.Num] = k
	}
	for n := 1; n <= len(famByNum); n++ {
		fsPrintFam(w, t, t.fam[famByNum[n]])
	}

	srcFids := make([]string, 0, len(t.sources))
	for fid := range t.sources {
		srcFids = append(srcFids, fid)
	}
	fsSortStrings(srcFids)
	bySrcNum := map[int]string{}
	for _, fid := range srcFids {
		bySrcNum[t.sources[fid].Num] = fid
	}
	for n := 1; n <= len(bySrcNum); n++ {
		fsPrintSource(w, t.sources[bySrcNum[n]])
	}

	fmt.Fprintln(w, "0 TRLR")
}

func fsPrintIndi(w io.Writer, t *FSTree, indi *fsIndi) {
	fmt.Fprintf(w, "0 @I%d@ INDI\n", indi.Num)
	fmt.Fprintf(w, "1 NAME %s\n", fsOneLine(indi.Name.String()))
	if indi.Gender != "" {
		fmt.Fprintf(w, "1 SEX %s\n", indi.Gender)
	}
	for _, f := range indi.Facts {
		fmt.Fprintf(w, "1 %s", f.Tag)
		if f.Value != "" {
			fmt.Fprintf(w, " %s", fsOneLine(f.Value))
		}
		fmt.Fprintln(w)
		if f.Date != "" {
			fmt.Fprintf(w, "2 DATE %s\n", fsOneLine(f.Date))
		}
		if f.Place != "" {
			fmt.Fprintf(w, "2 PLAC %s\n", fsOneLine(f.Place))
		}
	}
	for key := range indi.FamsFid {
		fmt.Fprintf(w, "1 FAMS @F%d@\n", t.fam[key].Num)
	}
	for key := range indi.FamcFid {
		fmt.Fprintf(w, "1 FAMC @F%d@\n", t.fam[key].Num)
	}
	fmt.Fprintf(w, "1 _FSFTID %s\n", indi.Fid)
	if indi.PortraitFile != "" {
		fmt.Fprintln(w, "1 OBJE")
		fmt.Fprintf(w, "2 FILE %s\n", filepath.ToSlash(indi.PortraitFile))
		fmt.Fprintln(w, "2 FORM jpg")
		fmt.Fprintln(w, "2 TITL Portrait")
	}
	for _, ref := range indi.SourceRefs {
		if src := t.sources[ref.SrcFid]; src != nil {
			fmt.Fprintf(w, "1 SOUR @S%d@\n", src.Num)
			if ref.Quote != "" {
				fmt.Fprintf(w, "2 PAGE %s\n", fsOneLine(ref.Quote))
			}
		}
	}
	for _, note := range indi.Notes {
		fmt.Fprintf(w, "1 NOTE %s\n", fsOneLine(note))
	}
	if indi.NotesChecked && len(indi.Notes) == 0 {
		fmt.Fprintln(w, "1 _NONOTES Y")
	}
}

func fsPrintFam(w io.Writer, t *FSTree, fam *fsFam) {
	fmt.Fprintf(w, "0 @F%d@ FAM\n", fam.Num)
	if fam.Husb != "" && t.indi[fam.Husb] != nil {
		fmt.Fprintf(w, "1 HUSB @I%d@\n", t.indi[fam.Husb].Num)
	}
	if fam.Wife != "" && t.indi[fam.Wife] != nil {
		fmt.Fprintf(w, "1 WIFE @I%d@\n", t.indi[fam.Wife].Num)
	}
	children := make([]string, 0, len(fam.ChilFid))
	for c := range fam.ChilFid {
		children = append(children, c)
	}
	fsSortStrings(children)
	for _, c := range children {
		if ci := t.indi[c]; ci != nil {
			fmt.Fprintf(w, "1 CHIL @I%d@\n", ci.Num)
		}
	}
	for _, f := range fam.Facts {
		fmt.Fprintf(w, "1 %s", f.Tag)
		if f.Value != "" {
			fmt.Fprintf(w, " %s", fsOneLine(f.Value))
		}
		fmt.Fprintln(w)
		if f.Date != "" {
			fmt.Fprintf(w, "2 DATE %s\n", fsOneLine(f.Date))
		}
		if f.Place != "" {
			fmt.Fprintf(w, "2 PLAC %s\n", fsOneLine(f.Place))
		}
	}
	if fam.Fid != "" {
		fmt.Fprintf(w, "1 _FSFTID %s\n", fam.Fid)
	}
	for _, ref := range fam.SourceRefs {
		if src := t.sources[ref.SrcFid]; src != nil {
			fmt.Fprintf(w, "1 SOUR @S%d@\n", src.Num)
			if ref.Quote != "" {
				fmt.Fprintf(w, "2 PAGE %s\n", fsOneLine(ref.Quote))
			}
		}
	}
	for _, note := range fam.Notes {
		fmt.Fprintf(w, "1 NOTE %s\n", fsOneLine(note))
	}
	if fam.NotesChecked && len(fam.Notes) == 0 {
		fmt.Fprintln(w, "1 _NONOTES Y")
	}
}

func fsPrintSource(w io.Writer, s *fsSource) {
	fmt.Fprintf(w, "0 @S%d@ SOUR\n", s.Num)
	if s.Title != "" {
		fmt.Fprintf(w, "1 TITL %s\n", fsOneLine(s.Title))
	}
	if s.Citation != "" {
		fmt.Fprintf(w, "1 AUTH %s\n", fsOneLine(s.Citation))
	}
	if s.Url != "" {
		fmt.Fprintf(w, "1 PUBL %s\n", fsOneLine(s.Url))
	}
	fmt.Fprintf(w, "1 REFN %s\n", s.Fid)
}
