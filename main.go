// Command theporndb is a Silo metadata plugin for ThePornDB.
package main

import (
	"context"
	_ "embed"
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"net/http"
	"net/url"
	"regexp"
	"strings"
	"sync"
	"time"

	pluginv1 "github.com/Silo-Server/silo-plugin-sdk/pkg/pluginproto/silo/plugin/v1"
	"github.com/Silo-Server/silo-plugin-sdk/pkg/pluginsdk/runtime"

	"github.com/gamingeek999/silo-plugin-metadata-theporndb/internal/names"
	"github.com/gamingeek999/silo-plugin-metadata-theporndb/internal/provider"
	"github.com/gamingeek999/silo-plugin-metadata-theporndb/internal/web"
)

const base = "https://api.theporndb.net"

// pornhubID is a video ID from that site.
var pornhubID = regexp.MustCompile(`^(ph)?[0-9a-f]{13}$`)

var version string // set at build time

//go:embed manifest.json
var manifestJSON []byte

func main() {
	// Faster than this, the site starts to refuse requests.
	b := newBackend(base, 5*time.Second)
	runtime.ServeManifestWithOptions(manifestJSON, version, runtime.CapabilityServers{
		MetadataProvider: &provider.Server{ID: "theporndb", Backend: b},
	}, runtime.WithConfigure(b.configure))
}

type backend struct {
	site  *web.Site
	mu    sync.Mutex
	key   string
	cache map[string]cached
	seen  map[string]*scene // by ID, from searches: they return whole scenes
}

type cached struct {
	body  string
	until time.Time
}

func newBackend(base string, gap time.Duration) *backend {
	s := web.New(base, gap)
	s.DefaultPause = 30 * time.Second // as its refusals ask
	s.UserAgent = "silo-plugin-metadata/0.1"
	return &backend{site: s, cache: map[string]cached{}, seen: map[string]*scene{}}
}

func (b *backend) configure(_ context.Context, entries []*pluginv1.ConfigEntry) error {
	for _, e := range entries {
		if e.GetKey() == "theporndb" {
			b.mu.Lock()
			b.key = strings.TrimSpace(e.GetValue().GetFields()["api_key"].GetStringValue())
			b.mu.Unlock()
		}
	}
	return nil
}

type image struct {
	Full  string `json:"full"`
	Large string `json:"large"`
}

func (i *image) url() string {
	if i == nil {
		return ""
	}
	if i.Large != "" {
		return i.Large
	}
	return i.Full
}

type site struct {
	Name    string `json:"name"`
	Short   string `json:"short_name"`
	Parent  *site  `json:"parent"`
	Network *site  `json:"network"`
}

type performer struct {
	Name   string     `json:"name"`
	Image  string     `json:"image"`
	Face   string     `json:"face"`
	Parent *performer `json:"parent"`
}

type scene struct {
	ID          string  `json:"id"`
	Title       string  `json:"title"`
	ExternalID  string  `json:"external_id"`
	Description string  `json:"description"`
	Date        string  `json:"date"`
	Duration    float64 `json:"duration"` // seconds
	Image       string  `json:"image"`
	Poster      string  `json:"poster"`
	Posters     *image  `json:"posters"`
	Background  *image  `json:"background"`
	Site        *site   `json:"site"`
	Tags        []struct {
		Name string `json:"name"`
	} `json:"tags"`
	Performers []performer `json:"performers"`
	Directors  []struct {
		Name string `json:"name"`
	} `json:"directors"`
}

func (b *backend) get(ctx context.Context, ref string, into any) error {
	b.mu.Lock()
	key, hit := b.key, b.cache[ref]
	b.mu.Unlock()
	if key == "" {
		return errors.New("theporndb: no API key in the plugin's settings")
	}
	if time.Now().After(hit.until) {
		body, err := b.site.Do(ctx, http.MethodGet, ref, nil, map[string]string{"Authorization": "Bearer " + key, "Accept": "application/json"})
		if err != nil {
			return fmt.Errorf("theporndb: %w", err)
		}
		hit = cached{body, time.Now().Add(time.Hour)}
		b.mu.Lock()
		if len(b.cache) >= 500 {
			clear(b.cache)
		}
		b.cache[ref] = hit
		b.mu.Unlock()
	}
	if err := json.Unmarshal([]byte(hit.body), into); err != nil {
		return fmt.Errorf("theporndb sent something unexpected: %w", err)
	}
	return nil
}

func (b *backend) search(ctx context.Context, param, text string) ([]scene, error) {
	var r struct {
		Data []scene `json:"data"`
	}
	if err := b.get(ctx, "/scenes?per_page=10&"+param+"="+url.QueryEscape(text), &r); err != nil {
		return nil, err
	}
	b.mu.Lock()
	defer b.mu.Unlock()
	if len(b.seen) >= 2000 {
		clear(b.seen)
	}
	for i := range r.Data {
		b.seen[r.Data[i].ID] = &r.Data[i]
	}
	return r.Data, nil
}

// A performer's own page is "FansDB: Jane (onlyfans)" or "ManyVids: Jane".
var ownPage = regexp.MustCompile(`(?i)^(?:fansdb|manyvids|onlyfans|fansly):\s*(.+?)(?:\s*\((?:onlyfans|fansly|manyvids)\))?$`)

// from reports whether the scene is by the studio or performer in the file name.
func (s *scene) from(source string) bool {
	want := names.Squash(source)
	if want == "" {
		return false
	}
	for _, p := range s.Performers {
		if names.Squash(p.Name) == want || p.Parent != nil && names.Squash(p.Parent.Name) == want {
			return true
		}
	}
	if s.Site == nil {
		return false
	}
	if m := ownPage.FindStringSubmatch(s.Site.Name); m != nil && names.Squash(m[1]) == want {
		return true
	}
	for _, x := range []*site{s.Site, s.Site.Parent, s.Site.Network} {
		if x != nil && (names.Squash(x.Name) == want || names.Squash(x.Short) == want) {
			return true
		}
	}
	return false
}

// pick returns the scene the name stands for. A studio's own number settles it;
// otherwise the title has to agree, and for a short one the studio as well.
func pick(n names.Name, scenes []scene) *scene {
	if n.ID != "" {
		for i := range scenes {
			if s := &scenes[i]; s.ExternalID == n.ID && s.from(n.Source) {
				return s
			}
		}
	}
	if n.Date != "" {
		var hit *scene
		for i := range scenes {
			if s := &scenes[i]; s.Date == n.Date && s.from(n.Source) && (hit == nil || hit.ID == s.ID) {
				hit = s
			} else if s.Date == n.Date && s.from(n.Source) {
				return nil // two scenes that day
			}
		}
		if hit != nil {
			return hit
		}
	}
	var best *scene
	top, tied := 0.0, false
	for i := range scenes {
		s := &scenes[i]
		sim := n.TitleSimilarity(s.Title)
		if sim < 0.8 || !s.from(n.Source) {
			continue
		}
		if best == nil || sim > top {
			best, top, tied = s, sim, false
		} else if sim == top && s.ID != best.ID && math.Abs(s.Duration-best.Duration) > 5 {
			tied = true // two videos of one name
		}
	}
	if tied {
		return nil
	}
	if best != nil {
		return best
	}
	for i := range scenes {
		if s := &scenes[i]; n.SameTitle(s.Title) {
			return s
		}
	}
	return nil
}

func (b *backend) Find(ctx context.Context, name string) (*provider.Film, []*provider.Film, error) {
	n := names.Parse(name)
	if n.PimpBunny || pornhubID.MatchString(n.ID) || n.Title == "" {
		return nil, nil, nil // the other plugins'; two answers could tie
	}
	var found []scene
	var match *scene
	type query struct{ param, text string }
	tries := []query{{"q", n.Title}}
	wide := n.Source
	if n.Date != "" {
		tries = []query{{"parse", n.Source + "." + strings.ReplaceAll(n.Date[2:], "-", ".") + "." + strings.ReplaceAll(n.Title, " ", ".")}}
	} else if n.Source != "" {
		tries = []query{{"q", n.Source + " " + n.Title}}
	} else {
		w := names.Words(n.Title)
		wide = strings.Join(w[:min(2, len(w))], " ")
	}
	// A name that finds only its own scene gets a search for runners-up. By
	// studio, that is one request for all of a studio's files.
	tries = append(tries, query{"q", wide})
	for _, q := range tries {
		s, err := b.search(ctx, q.param, q.text)
		if err != nil {
			return nil, nil, err
		}
		found = append(found, s...)
		if match == nil {
			match = pick(n, found)
			if match != nil {
				m := *match // found may move
				match = &m
			}
		}
		if (match != nil && others(found, match) > 0) || (match == nil && len(found) > 0) {
			break
		}
	}
	var rest []*provider.Film
	for i := range found {
		rest = append(rest, found[i].film())
	}
	if match == nil {
		return nil, rest, nil
	}
	return match.film(), rest, nil
}

func others(found []scene, match *scene) int {
	n := 0
	for i := range found {
		if found[i].ID != match.ID {
			n++
		}
	}
	return n
}

func (b *backend) Get(ctx context.Context, id, _ string) (*provider.Film, error) {
	b.mu.Lock()
	known := b.seen[id]
	b.mu.Unlock()
	if known != nil {
		return known.film(), nil
	}
	var r struct {
		Data *scene `json:"data"`
	}
	err := b.get(ctx, "/scenes/"+url.PathEscape(id), &r)
	if errors.Is(err, web.ErrNotFound) || err == nil && r.Data == nil {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return r.Data.film(), nil
}

func (s *scene) film() *provider.Film {
	f := &provider.Film{ID: s.ID, Title: s.Title, Overview: s.Description, Date: s.Date, Runtime: int(s.Duration+30) / 60}
	if s.Site != nil {
		f.Studios = []string{s.Site.Name}
		if p := s.Site.Network; p != nil && p.Name != s.Site.Name {
			f.Studios = append(f.Studios, p.Name)
		}
	}
	for _, t := range s.Tags {
		f.Genres = append(f.Genres, t.Name)
	}
	credited := map[string]bool{}
	for _, p := range s.Performers {
		if p.Parent != nil { // the person behind a site's own page
			if p.Parent.Name != "" {
				p.Name = p.Parent.Name
			}
			if p.Parent.Image != "" {
				p.Image = p.Parent.Image
			}
		}
		if credited[p.Name] { // some scenes list a person twice
			continue
		}
		credited[p.Name] = true
		f.People = append(f.People, provider.Person{Name: p.Name, Kind: "Actor", Photo: p.Image})
	}
	for _, d := range s.Directors {
		f.People = append(f.People, provider.Person{Name: d.Name, Kind: "Director"})
	}
	f.Backdrop = s.Background.url()
	if f.Backdrop == "" {
		f.Backdrop = s.Image
	}
	f.Poster = s.Posters.url()
	if f.Poster == "" {
		f.Poster = s.Poster
	}
	if f.Poster == "" {
		f.Poster = f.Backdrop
	}
	return f
}
